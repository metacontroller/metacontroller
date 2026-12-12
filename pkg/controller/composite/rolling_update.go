/*
Copyright 2018 Google Inc.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    https://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package composite

import (
	"context"
	"errors"
	"fmt"
	"metacontroller/pkg/controller/common"
	"metacontroller/pkg/controller/common/api"
	commonv1 "metacontroller/pkg/controller/common/api/v1"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/util/workqueue"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	dynamicdiscovery "metacontroller/pkg/dynamic/discovery"
	dynamicobject "metacontroller/pkg/dynamic/object"
)

const updatedConditionType = "Updated"

// rolloutRequeueDelay is the delay before Metacontroller syncs the parent
// again when the rollout needs a sync and maybe no informer event comes.
const rolloutRequeueDelay = 5 * time.Second

// rolloutCheckErrorRequeueDelay is the delay before Metacontroller syncs the
// parent again after a check error that is not temporary. A later try can get
// the same error. But the live apply can succeed, for example if a webhook
// rejects only dry-run requests. Then the next sync finds the child in the
// cache. The long delay prevents many requests that get the same error. It is
// also the maximum delay after a temporary error.
const rolloutCheckErrorRequeueDelay = time.Minute

// newRolloutBackoff returns the backoff for temporary errors of the rollout
// check. The first delay is rolloutRequeueDelay. Each error of the same parent
// doubles the delay, to a maximum of rolloutCheckErrorRequeueDelay. A
// temporary error can stay for a long time, for example if an admission
// webhook is not available.
func newRolloutBackoff() workqueue.TypedRateLimiter[string] {
	return workqueue.NewTypedItemExponentialFailureRateLimiter[string](rolloutRequeueDelay, rolloutCheckErrorRequeueDelay)
}

// rolloutCheckErrorDelay returns the delay of the requeue after the check
// error err for the parent with key.
func (pc *parentController) rolloutCheckErrorDelay(key string, err error) time.Duration {
	if !isTemporaryCheckError(err) || pc.rolloutBackoff == nil {
		return rolloutCheckErrorRequeueDelay
	}
	return pc.rolloutBackoff.When(key)
}

// childCheckError is an error from the check that examines if a child on
// the latest revision is updated. It is an error from the API server or from
// the transport. The error does not mean that the child is not updated. The
// rollout syncs the parent again after a delay. The delay is short if the
// error is temporary. See isTemporaryCheckError.
type childCheckError struct {
	kind string
	name string
	err  error
}

func (e *childCheckError) Error() string { return e.err.Error() }

func (e *childCheckError) Unwrap() error { return e.err }

// cause returns the error of the check without the text that names the
// child.
func (e *childCheckError) cause() error {
	if cause := errors.Unwrap(e.err); cause != nil {
		return cause
	}
	return e.err
}

// isTemporaryCheckError returns true if a later try of the check can pass
// soon without a change of the child or of the desired child. Examples are a
// timeout, too many requests, a server error, a Conflict after a status change
// of the child, and an error from the transport. The function returns false
// for other errors from the API server, for example BadRequest, Forbidden, or
// Invalid. A later try can get the same error.
func isTemporaryCheckError(err error) bool {
	var status apierrors.APIStatus
	if !errors.As(err, &status) {
		return true
	}
	switch {
	case apierrors.IsTimeout(err), apierrors.IsServerTimeout(err), apierrors.IsTooManyRequests(err):
		return true
	case apierrors.IsConflict(err), apierrors.IsNotFound(err):
		return true
	}
	return status.Status().Code >= 500
}

func (pc *parentController) syncRollingUpdate(ctx context.Context, parentRevisions []*parentRevision, observedChildren api.ObjectMap) error {
	// Reset the backoff of the rollout check if the check has no error in
	// this sync.
	checkFailed := false
	parentKey, keyErr := common.KeyFunc(parentRevisions[0].parent)
	defer func() {
		if !checkFailed && keyErr == nil && pc.rolloutBackoff != nil {
			pc.rolloutBackoff.Forget(parentKey)
		}
	}()

	// Reconcile the set of existing child claims in ControllerRevisions.
	claimed := pc.syncRevisionClaims(parentRevisions)

	// Give the latest revision any children it desires that aren't claimed yet,
	// or that don't need any changes to match the desired state.
	latest := parentRevisions[0]
	// rolloutWaiting sets Updated to False with reason RolloutWaiting. A
	// child that is not updated or not happy changes later, and the informer
	// event starts the next sync. An error of the check can be temporary, and
	// maybe no event comes. Do not return the error, because then
	// ManageChildren does not run. For an error that a later try can also
	// get, for example Forbidden from an admission webhook, use a long delay.
	// For a temporary error, the delay increases after each error.
	//
	// The text of a check error can change at each request, for example the
	// message of an admission webhook. A new message changes the parent
	// status, and the status update starts a sync with no delay. Thus the
	// condition gets a fixed message, and the log gets the error.
	rolloutWaiting := func(reason error) error {
		message := reason.Error()
		var checkErr *childCheckError
		isCheckErr := errors.As(reason, &checkErr)
		if isCheckErr {
			message = fmt.Sprintf("can't check if child %v %v is updated, will try again after a delay", checkErr.kind, checkErr.name)
			pc.logger.Info("Can't check if child is updated",
				"parent", parentKey, "kind", checkErr.kind, "name", checkErr.name, "error", checkErr.cause().Error())
		}
		if err := setRolloutWaiting(latest, message); err != nil {
			return err
		}
		if isCheckErr {
			checkFailed = true
			pc.enqueueParentObjectAfter(latest.parent, pc.rolloutCheckErrorDelay(parentKey, checkErr.err))
		}
		return nil
	}
	for gvk, objects := range latest.desiredChildMap {
		// Ignore the API version, because the 'claimed' map is version-agnostic.
		apiGroup := gvk.Group

		// Skip if rolling update isn't enabled for this child type.
		if !pc.updateStrategy.isRolling(apiGroup, gvk.Kind) {
			continue
		}

		claimMap := claimed.getKind(apiGroup, gvk.Kind)
		for name, desiredChild := range objects {
			pr, found := claimMap[name]
			if !found {
				// No revision claims this child, so give it to the latest revision.
				latest.addChild(apiGroup, gvk.Kind, name)
				claimed.setParentRevision(apiGroup, gvk.Kind, name, latest)
				continue
			}
			if pr == latest {
				// It's already owned by the latest revision. Nothing to do.
				continue
			}
			// This child is claimed by another revision, but if it already matches
			// the desired state in the latest revision, we can move it immediately.
			child := findObservedChild(observedChildren, latest.parent, gvk.GroupKind(), name)
			if child == nil {
				// The child wasn't observed, so we don't know if it'll match latest.
				continue
			}
			// Do not send a dry-run request here. This check is only an
			// optimization, and it can run for many children on each sync.
			upToDate, err := pc.childIsUpToDate(ctx, latest.parent, child, desiredChild, false)
			if err != nil {
				// We can't prove it'll be a no-op, so don't move it to latest.
				continue
			}
			if upToDate {
				// This will be a no-op update, so move it immediately instead of
				// waiting until the next sync. In addition to reducing unnecessary
				// ControllerRevision updates, this helps ensure that the overall sync
				// won't be a no-op, which would mean there's nothing changing that
				// would trigger a resync to continue the rollout.
				latest.addChild(apiGroup, gvk.Kind, name)
				pr.removeChild(apiGroup, gvk.Kind, name)
				claimed.setParentRevision(apiGroup, gvk.Kind, name, latest)
			}
		}
	}

	// Look for the next child to update, if any.
	// We go one by one, in the order in which the controller returned them
	// in the latest sync hook result.
	for _, child := range latest.syncResult.Children {
		apiGroup, _ := common.ParseAPIVersion(child.GetAPIVersion())
		kind := child.GetKind()
		// The claims use the name relative to the parent. For a namespaced
		// child of a cluster-scoped parent, this name is "<namespace>/<name>".
		name := commonv1.RelativeName(latest.parent, child)

		// Skip if rolling update isn't enabled for this child type.
		if !pc.updateStrategy.isRolling(apiGroup, kind) {
			continue
		}

		// Look up which revision claims this child, if any.
		var pr *parentRevision
		if claimMap := claimed.getKind(apiGroup, kind); claimMap != nil {
			pr = claimMap[name]
		}

		// Move the first child that isn't in the latest revision to the latest.
		if pr != latest {
			// We only continue to push more children into the latest revision if all
			// the children already in the latest revision are happy, where "happy" is
			// defined by the statusChecks in each child type's updateStrategy.
			if err := pc.shouldContinueRolling(ctx, latest, observedChildren); err != nil {
				return rolloutWaiting(err)
			}

			latest.addChild(apiGroup, kind, name)
			// Remove it from all other revisions.
			for _, pr := range parentRevisions[1:] {
				pr.removeChild(apiGroup, kind, name)
			}

			// With server-side apply, the moved child can already match the
			// latest desired child. This occurs after a restart of
			// Metacontroller, because the cache is empty and the loop above
			// sends no dry-run. Then Apply does not change the child, and the
			// ControllerRevision update does not start a sync. A status change
			// of the parent also does not start a sync if the controller sets
			// ignoreStatusChanges. Thus sync the parent again after a delay.
			// A dry-run for each candidate child
			// can find such a child before the move. But it sends more
			// requests on each sync while the rollout waits, and a requeue
			// also covers other cases where Apply changes nothing.
			if pc.ssaOptions != nil && pc.ssaOptions.Strategy == common.ApplyStrategyServerSideApply {
				pc.enqueueParentObjectAfter(latest.parent, rolloutRequeueDelay)
			}

			// We've done our one move for this sync pass.
			// Add status condition to explain what we're doing next.
			updatedCondition := &dynamicobject.StatusCondition{
				Type:    updatedConditionType,
				Status:  "False",
				Reason:  "RolloutProgressing",
				Message: fmt.Sprintf("updating %v %v", kind, name),
			}
			return setUpdatedCondition(latest, updatedCondition)
		}
	}

	// The latest revision claims all children. The rollout is complete only
	// when the children that were updated last are also updated and happy.
	// For example, RollingRecreate can delete the last child, and the child
	// stays terminating while a finalizer holds it.
	if err := pc.shouldContinueRolling(ctx, latest, observedChildren); err != nil {
		return rolloutWaiting(err)
	}

	// Everything is already on the latest revision.
	updatedCondition := &dynamicobject.StatusCondition{
		Type:    updatedConditionType,
		Status:  "True",
		Reason:  "OnLatestRevision",
		Message: fmt.Sprintf("latest ControllerRevision: %v", latest.revision.Name),
	}
	return setUpdatedCondition(latest, updatedCondition)
}

// setRolloutWaiting sets the condition Updated to False in the status of the
// latest revision. The message tells what the rollout waits for.
func setRolloutWaiting(latest *parentRevision, message string) error {
	updatedCondition := &dynamicobject.StatusCondition{
		Type:    updatedConditionType,
		Status:  "False",
		Reason:  "RolloutWaiting",
		Message: message,
	}
	return setUpdatedCondition(latest, updatedCondition)
}

// setUpdatedCondition sets the condition in the status of the latest
// revision. It compares the condition with the condition in the stored
// parent, so that lastTransitionTime changes only when the status changes.
func setUpdatedCondition(latest *parentRevision, condition *dynamicobject.StatusCondition) error {
	stored, _ := latest.parent.Object["status"].(map[string]interface{})
	return dynamicobject.SetConditionSince(latest.syncResult.Status, stored, condition)
}

func (pc *parentController) shouldContinueRolling(ctx context.Context, latest *parentRevision, observedChildren api.ObjectMap) error {
	// We continue rolling only if all children claimed by the latest revision
	// are updated and were observed in a "happy" state, according to the
	// user-supplied, resource-specific status checks.
	for _, ck := range latest.revision.Children {
		strategy := pc.updateStrategy.get(ck.APIGroup, ck.Kind)
		if !isRollingStrategy(strategy) {
			// We don't need to check children that don't use rolling update.
			continue
		}

		for _, name := range ck.Names {
			groupKind := schema.GroupKind{
				Group: ck.APIGroup,
				Kind:  ck.Kind}
			child := findObservedChild(observedChildren, latest.parent, groupKind, name)
			if child == nil {
				// We didn't observe this child at all, so it's not happy.
				return fmt.Errorf("missing child %v %v", ck.Kind, name)
			}
			if child.GetDeletionTimestamp() != nil {
				// ApplyUpdate keeps the deletionTimestamp, so a terminating child
				// can match the desired state. It is not happy until it is
				// created again.
				return fmt.Errorf("child %v %v is being deleted", ck.Kind, name)
			}
			// Is this child up-to-date with what the latest revision wants?
			update := latest.desiredChildMap.FindGroupKindName(groupKind, name)
			upToDate, err := pc.childIsUpToDate(ctx, latest.parent, child, update, true)
			if err != nil {
				err = fmt.Errorf("can't check if child %v %v is updated: %w", ck.Kind, name, err)
				// With dynamic apply, the check sends no request. Its error
				// is local, for example a bad last-applied annotation.
				// ManageChildren returns the same error, and the work queue
				// tries again with a backoff.
				if pc.ssaOptions == nil || pc.ssaOptions.Strategy != common.ApplyStrategyServerSideApply {
					return err
				}
				return &childCheckError{kind: ck.Kind, name: name, err: err}
			}
			if !upToDate {
				return fmt.Errorf("child %v %v is not updated yet", ck.Kind, name)
			}
			// For RollingInPlace, we should check ObservedGeneration (if possible)
			// before checking status, to make sure status reflects the latest spec.
			if strategy.Method == v1alpha1.ChildUpdateRollingInPlace {
				// Ideally every controller would support ObservedGeneration, but not
				// all do, so we have to ignore it if it's not present. A value of 0
				// is present: the controller of the child did not observe a spec yet.
				// Ignore a status that has no integer observedGeneration, for
				// example a string value or a status that is not an object. The
				// status checks below still apply.
				observedGeneration, found, err := dynamicobject.GetObservedGeneration(child.UnstructuredContent())
				if err == nil && found {
					// Ideally we would remember the Generation from our own last Update,
					// but we don't have a good place to persist that.
					// Instead, we compare with the latest Generation, which should be
					// fine as long as the object spec is not updated frequently.
					if observedGeneration < child.GetGeneration() {
						return fmt.Errorf("child %v %v with RollingInPlace update strategy hasn't observed latest spec", ck.Kind, name)
					}
				}
			}
			// Check the child status according to the updateStrategy.
			if err := childStatusCheck(&strategy.StatusChecks, child); err != nil {
				// If any child already on the latest revision fails the status check,
				// pause the rollout.
				return fmt.Errorf("child %v %v failed status check: %w", ck.Kind, name, err)
			}
		}
	}
	return nil
}

// findObservedChild returns the observed child with the given name. A
// ControllerRevision and the desired children use names relative to the
// parent: a child in the namespace of a namespaced parent has no namespace
// prefix. The observed children map uses "<namespace>/<name>" for each
// namespaced child. The function first tries the name without a namespace.
// Then it tries the name with the namespace of the parent.
func findObservedChild(observedChildren api.ObjectMap, parent *unstructured.Unstructured, groupKind schema.GroupKind, name string) *unstructured.Unstructured {
	if child := observedChildren.FindGroupKindName(groupKind, name); child != nil {
		return child
	}
	if namespace := parent.GetNamespace(); namespace != "" {
		return observedChildren.FindGroupKindName(groupKind, namespace+"/"+name)
	}
	return nil
}

// childIsUpToDate returns true if the observed child matches the desired
// child. It uses the apply strategy of Metacontroller. If dryRun is true, it
// can send a dry-run request to the API server.
func (pc *parentController) childIsUpToDate(ctx context.Context, parent, observed, desired *unstructured.Unstructured, dryRun bool) (bool, error) {
	// Only server-side apply sends requests, so only it needs a client.
	var client *dynamicclientset.ResourceClient
	if pc.ssaOptions != nil && pc.ssaOptions.Strategy == common.ApplyStrategyServerSideApply {
		var err error
		client, err = pc.dynClient.Kind(desired.GetAPIVersion(), desired.GetKind())
		if err != nil {
			return false, err
		}
	}
	apiGroup, _ := common.ParseAPIVersion(desired.GetAPIVersion())
	method := pc.updateStrategy.GetMethod(apiGroup, desired.GetKind())
	return common.ChildIsUpToDate(ctx, client, pc.ssaOptions, method, parent, observed, desired, dryRun)
}

func (pc *parentController) syncRevisionClaims(parentRevisions []*parentRevision) childClaimMap {
	// The latest revision is always the first item.
	latest := parentRevisions[0]

	// Build a map for lookup from a child to the parentRevision that claims it.
	claimed := make(map[string]map[string]*parentRevision)

	for _, pr := range parentRevisions {
		children := make([]v1alpha1.ControllerRevisionChildren, 0, len(pr.revision.Children))

		for _, ck := range pr.revision.Children {
			if !pc.updateStrategy.isRolling(ck.APIGroup, ck.Kind) {
				// Remove claims for any child kinds that no longer use rolling update.
				continue
			}

			key := claimMapKey(ck.APIGroup, ck.Kind)
			names := make([]string, 0, len(ck.Names))

			for _, name := range ck.Names {
				// Remove claims for any children that the latest revision no longer desires.
				// Such children will be deleted immediately, so we can forget the claim.
				if latest.desiredChildMap.FindGroupKindName(
					schema.GroupKind{
						Group: ck.APIGroup,
						Kind:  ck.Kind},
					name,
				) == nil {
					continue
				}

				// Get the sub-map for this child kind.
				claimMap := claimed[key]
				if _, exists := claimMap[name]; exists {
					// Another revision already claimed this child, so drop it from here.
					// The only precedence rule we care about is that the latest revision
					// wins over any other, which is ensured by the fact that the latest
					// revision is always first in the list.
					continue
				}
				// Create a new sub-map if necessary.
				if claimMap == nil {
					claimMap = make(map[string]*parentRevision)
					claimed[key] = claimMap
				}
				claimMap[name] = pr
				names = append(names, name)
			}

			if len(names) == 0 {
				// Remove the whole child kind if there are no names left.
				continue
			}

			// Keep only the claims that are still valid. Without this, the
			// revision keeps a claim for a child that the latest revision does
			// not desire, and shouldContinueRolling finds no desired object
			// for it.
			ck.Names = names
			children = append(children, ck)
		}

		pr.revision.Children = children
	}
	return claimed
}

func childStatusCheck(checks *v1alpha1.ChildUpdateStatusChecks, child *unstructured.Unstructured) error {
	if checks == nil {
		// Nothing to check.
		return nil
	}

	for _, condCheck := range checks.Conditions {
		cond, err := dynamicobject.GetStatusCondition(child.UnstructuredContent(), condCheck.Type)
		if err != nil || cond == nil {
			return fmt.Errorf("required condition type missing: %q", condCheck.Type)
		}
		if condCheck.Status != nil {
			if cond.Status != *condCheck.Status {
				return fmt.Errorf("%q condition status is %q (want %q)", condCheck.Type, cond.Status, *condCheck.Status)
			}
		}
		if condCheck.Reason != nil {
			if cond.Reason != *condCheck.Reason {
				return fmt.Errorf("%q condition reason is %q (want %q)", condCheck.Type, cond.Reason, *condCheck.Reason)
			}
		}
	}
	return nil
}

type updateStrategyMap map[string]*v1alpha1.CompositeControllerChildUpdateStrategy

func (m updateStrategyMap) GetMethod(apiGroup, kind string) v1alpha1.ChildUpdateMethod {
	strategy := m.get(apiGroup, kind)
	if strategy == nil || strategy.Method == "" {
		return v1alpha1.ChildUpdateOnDelete
	}
	return strategy.Method
}

func (m updateStrategyMap) get(apiGroup, kind string) *v1alpha1.CompositeControllerChildUpdateStrategy {
	return m[claimMapKey(apiGroup, kind)]
}

func (m updateStrategyMap) isRolling(apiGroup, kind string) bool {
	return isRollingStrategy(m.get(apiGroup, kind))
}

func (m updateStrategyMap) anyRolling() bool {
	for _, strategy := range m {
		if isRollingStrategy(strategy) {
			return true
		}
	}
	return false
}

func isRollingStrategy(strategy *v1alpha1.CompositeControllerChildUpdateStrategy) bool {
	if strategy == nil {
		// This child kind uses OnDelete (don't update at all).
		return false
	}
	switch strategy.Method {
	case v1alpha1.ChildUpdateRollingInPlace, v1alpha1.ChildUpdateRollingRecreate:
		return true
	default:
		return false
	}
}

func makeUpdateStrategyMap(resources *dynamicdiscovery.ResourceMap, cc *v1alpha1.CompositeController) (updateStrategyMap, error) {
	m := make(updateStrategyMap)
	for _, child := range cc.Spec.ChildResources {
		if child.UpdateStrategy != nil && child.UpdateStrategy.Method != v1alpha1.ChildUpdateOnDelete {
			// Map resource name to kind name.
			resource := resources.Get(child.APIVersion, child.Resource)
			if resource == nil {
				return nil, fmt.Errorf("can't find child resource %q in %v", child.Resource, child.APIVersion)
			}
			// Ignore API version.
			apiGroup, _ := common.ParseAPIVersion(child.APIVersion)
			key := claimMapKey(apiGroup, resource.Kind)
			m[key] = child.UpdateStrategy
		}
	}
	return m, nil
}
