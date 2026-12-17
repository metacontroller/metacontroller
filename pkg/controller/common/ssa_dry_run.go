/*
Copyright 2026 Metacontroller authors.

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

package common

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	"metacontroller/pkg/logging"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
)

// ssaDryRunResult is the result of ssaDryRunMatches.
type ssaDryRunResult struct {
	// equal is true if the apply does not change the values of the child.
	// The comparison ignores the managedFields.
	equal bool
	// ownershipChanges is true if the apply changes the managedFields entry
	// of Metacontroller. For example, Metacontroller becomes an owner of a
	// field that another field manager set to the desired value. The field
	// can be true only if equal is true. If equal is false, ownershipChanges
	// is always false.
	ownershipChanges bool
}

// ssaDryRunMatches sends desired as a server-side apply dry-run request. It
// compares the result with observed. The result is the object that the API
// server writes after defaults and normalization. The result also contains
// the managedFields that the API server writes.
//
// The request contains the resourceVersion of observed. The API server uses
// it as a precondition. If the object changed after we read it, the API
// server returns a Conflict error, and the function returns that error.
func ssaDryRunMatches(ctx context.Context, client *dynamicclientset.ResourceClient, fieldManager string, observed, desired *unstructured.Unstructured) (ssaDryRunResult, error) {
	dryRunPatched, err := ssaApplyWithPrecondition(ctx, client, fieldManager, observed, desired, []string{metav1.DryRunAll})
	if err != nil {
		return ssaDryRunResult{}, err
	}
	if observed.GetUID() != dryRunPatched.GetUID() {
		return ssaDryRunResult{}, fmt.Errorf("UID changed during dry run for server-side apply, expected UID %s but got UID %s", observed.GetUID(), dryRunPatched.GetUID())
	}
	equal := DeepEqual(sanitizeForSSACompare(dryRunPatched).UnstructuredContent(), sanitizeForSSACompare(observed).UnstructuredContent())
	// The callers use ownershipChanges only if equal is true. Thus the
	// function calculates the hashes only in this case.
	return ssaDryRunResult{
		equal:            equal,
		ownershipChanges: equal && ownedFieldsHash(dryRunPatched, fieldManager) != ownedFieldsHash(observed, fieldManager),
	}, nil
}

// ssaApplyWithPrecondition sends desired as a forced server-side apply request
// with the resourceVersion and the UID of observed. The API server uses them
// as preconditions. If the object changed after we read it, the API server
// returns a Conflict error. Without the UID, the API server creates a deleted
// object again, because it ignores the resourceVersion for a create. See
// ssaApplyPatchForObserved. Set dryRun to []string{"All"} for a dry-run
// request, or to nil for a real request.
func ssaApplyWithPrecondition(ctx context.Context, client *dynamicclientset.ResourceClient, fieldManager string, observed, desired *unstructured.Unstructured, dryRun []string) (*unstructured.Unstructured, error) {
	withPrecondition := desired.DeepCopy()
	withPrecondition.SetResourceVersion(observed.GetResourceVersion())
	withPrecondition.SetUID(observed.GetUID())
	data, err := json.Marshal(withPrecondition)
	if err != nil {
		return nil, err
	}
	return client.Namespace(observed.GetNamespace()).Patch(ctx, observed.GetName(), types.ApplyPatchType, data, metav1.PatchOptions{
		FieldManager: fieldManager,
		Force:        ptr.To(true),
		DryRun:       dryRun,
	})
}

// ssaApplyUnchanged applies desired to the child after an equal dry run.
// The dry run shows that the apply does not change the values of the child.
// Usually the apply changes only the managedFields. The admission webhooks
// run again for the apply, and they can change the child. The apply can also
// remove a field that only Metacontroller owns and that desired does not
// contain, for example the last-applied annotation. Another field manager can own a
// field that already has the desired value. The apply makes Metacontroller an
// owner of this field. Then the managedFields entry of Metacontroller contains
// all fields of the desired child. Thus cacheEntryMatches finds a later change
// of such a field by another client. See issue 1393.
//
// The request has the resourceVersion of observed as a precondition. Thus the
// apply has the same input as the dry run. If another client changed the
// child after the dry run, the API server returns a Conflict error.
//
// If the apply fails, the function returns the error. The caller keeps the
// child after a Forbidden, BadRequest, or Invalid error. For each other error,
// Metacontroller stores no cache entry. The work queue then tries the sync
// again after a delay.
func ssaApplyUnchanged(ctx context.Context, client *dynamicclientset.ResourceClient, fieldManager string, observed, desired *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	patched, err := ssaApplyWithPrecondition(ctx, client, fieldManager, observed, desired, nil)
	if err != nil {
		return nil, fmt.Errorf("server-side apply of the unchanged child failed: %w", err)
	}
	return patched, nil
}

// ssaRecreateDecision tells ServerSideApply what to do with an existing child
// for the Recreate and RollingRecreate update methods.
type ssaRecreateDecision int

const (
	// ssaRecreateKeep keeps the child and stores a cache entry. Metacontroller
	// does not examine the child again until the cache entry is not valid.
	// For example, the desired child or the generation of the child changes.
	// See cacheEntryMatches.
	ssaRecreateKeep ssaRecreateDecision = iota
	// ssaRecreateApply keeps the child and applies the desired child in
	// place. The update dry run shows that the apply does not change the
	// values of the child. Usually the apply changes only the managedFields
	// of Metacontroller. Then Metacontroller stores a cache entry from the
	// result. See ssaApplyUnchanged.
	ssaRecreateApply
	// ssaRecreateKeepNotApplied keeps the child, which does not have the
	// desired child. The cache entry records this, so that a later Invalid
	// dry run does not keep the child without the create dry run.
	ssaRecreateKeepNotApplied
	// ssaRecreateDelete deletes the child. The next sync creates it from the
	// desired child.
	ssaRecreateDelete
)

// recreateDecision examines an existing child for a server-side apply
// recreate. It sends two dry-run requests to the API server. A dry-run
// request does not change the object.
//
// The first request is an update of the child. If the result is equal to the
// child, Metacontroller keeps the child. If the result also changes the
// managedFields entry of Metacontroller, Metacontroller applies the desired
// child in place. This apply changes only the managedFields. If the entry
// does not change, Metacontroller sends no apply.
//
// The second request is a create of the desired child. It is necessary
// because the update dry run can pass when a create fails. The update merges
// the fields of other field managers. Also, an Invalid error from the update
// can mean that the update changes an immutable field, or that the desired
// child is not valid.
//
// An Invalid error from the update does not always mean that the hook changed
// an immutable field. A mutating admission webhook can change a field of the
// child on CREATE, and the field manager of Metacontroller can own this field.
// The API server sets the managed fields before the admission webhooks run.
// Then a forced update dry run sets the field back. If the field is immutable,
// the API server returns Invalid. A recreate does not help, because the webhook
// changes the new child again. If desiredUnchanged is true, the desired child
// did not change since the last apply. Then the function keeps the child. See
// issue 1376.
//
// If the function returns an error, Metacontroller must keep the child and
// must not store a cache entry. The work queue then tries the sync again
// after a delay.
func (h *ServerSideApply) recreateDecision(ctx context.Context, op *ApplyOperation, desiredUnchanged bool) (ssaRecreateDecision, error) {
	result, err := ssaDryRunMatches(ctx, h.client, h.ssaOptions.FieldManager, op.observed, op.desired)
	switch {
	case err == nil && result.equal && result.ownershipChanges:
		logging.Logger.Info("Skipping delete and recreate, no changes detected in dry run, applying in place to take ownership", "parent", describeObject(op.parent), "child", describeObject(op.desired))
		return ssaRecreateApply, nil
	case err == nil && result.equal:
		// Metacontroller already owns the fields of the desired child. An
		// apply does not change the child.
		logging.Logger.Info("Skipping delete and recreate, no changes detected in dry run", "parent", describeObject(op.parent), "child", describeObject(op.desired))
		return ssaRecreateKeep, nil
	case err == nil:
		// The update changes the child. Examine the create below.
	case apierrors.IsInvalid(err) && desiredUnchanged:
		// An immutable field cannot change after the create. The desired
		// child did not change since the last apply. Thus the hook did not
		// request this change. Limit: another client can cause the Invalid
		// error, for example if it lowers activeDeadlineSeconds of a Pod.
		// Then the child keeps the value of that client. See issue 1376.
		logging.Logger.Info("Dry run rejected the update for server-side apply, but the desired child did not change since the last apply, keeping the child", "parent", describeObject(op.parent), "child", describeObject(op.desired), "reason", err.Error())
		return ssaRecreateKeep, nil
	case apierrors.IsInvalid(err):
		// The API server rejects an update that changes an immutable field,
		// for example the spec of a Pod. A new child can have this change. The
		// create dry run below examines if the desired child is valid.
		logging.Logger.Info("Dry run rejected the update for server-side apply, examining the create of a new child", "parent", describeObject(op.parent), "child", describeObject(op.desired), "reason", err.Error())
	case apierrors.IsConflict(err) || apierrors.IsNotFound(err):
		// The child changed or is not available after we read it. The
		// informer can filter the event, for example for a status change. A
		// NotFound error can also occur when the API server does not serve
		// the API version of the child for a short time. Then the child does
		// not change, and no event comes. If the child is deleted, the next
		// sync creates it.
		return ssaRecreateKeep, fmt.Errorf("child changed or not found during dry run for server-side apply: %w", err)
	case apierrors.IsBadRequest(err) || apierrors.IsForbidden(err):
		logging.Logger.Error(err, "Dry run failed due to bad request or forbidden error, this likely means the desired object is invalid or would be rejected by admission controllers, skipping update to avoid potential delete of existing child", "parent", describeObject(op.parent), "child", describeObject(op.desired))
		return ssaRecreateKeepNotApplied, nil
	default:
		logging.Logger.Error(err, "Dry run failed for server-side apply, retrying on next reconciliation loop to avoid potential delete of existing child if the error is transient", "parent", describeObject(op.parent), "child", describeObject(op.desired))
		return ssaRecreateKeep, fmt.Errorf("dry run failed for server-side apply: %w", err)
	}

	if err := ssaCreateDryRun(ctx, h.client, h.ssaOptions.FieldManager, op.desired); err != nil {
		logging.Logger.Error(err, "Create dry run failed for server-side apply, keeping the existing child", "parent", describeObject(op.parent), "child", describeObject(op.desired))
		return ssaRecreateKeep, err
	}
	return ssaRecreateDelete, nil
}

// desiredUnchangedSinceLastApply returns true if the cache entry of the child
// has the UID of observed and the hash of the desired child. The applied
// field of the entry must also be true. storeState in ServerSideApply.Apply
// stores such an entry. It does this after a create or an apply of the child. It also does this after
// a recreate decision that keeps the child (ssaRecreateKeep), and after an
// in-place apply (ssaRecreateApply) that admission rejects. In these cases,
// the values of the child match the desired child, or the Invalid dry run of
// issue 1376 kept the child. An entry after a rejected dry run
// (ssaRecreateKeepNotApplied) or for the OnDelete method does not count,
// because the child does not have the desired child.
// The cache is in memory.
// After a restart of Metacontroller, the function returns false until
// Metacontroller stores a new entry.
func desiredUnchangedSinceLastApply(cache *LastUpdateCache, key string, observed *unstructured.Unstructured, desiredHash uint64) bool {
	entry, ok := cache.Load(key)
	return ok && entry != nil && entry.applied && entry.uid == observed.GetUID() && entry.hash == desiredHash
}

// ssaCreateDryRun sends desired as a create dry-run request. Desired is the
// object that the next sync creates after the delete. It must not have a
// resourceVersion or a UID.
//
// The API server validates the object and runs the validating admission
// before it examines if the object exists. Thus a valid object gets an
// AlreadyExists error while the old child exists. The function returns nil
// for AlreadyExists. It also returns nil if the create passes, because then
// the old child does not exist. It returns an error for all other results.
//
// The request uses the same field manager as the create request of ssaCreate
// (see ssaCreateFieldManager). Admission can examine the field manager. Then
// the dry run gets the same result as the real create.
func ssaCreateDryRun(ctx context.Context, client *dynamicclientset.ResourceClient, fieldManager string, desired *unstructured.Unstructured) error {
	_, err := client.Namespace(desired.GetNamespace()).Create(ctx, desired, metav1.CreateOptions{
		FieldManager: ssaCreateFieldManager(fieldManager),
		DryRun:       []string{metav1.DryRunAll},
	})
	switch {
	case err == nil, apierrors.IsAlreadyExists(err):
		return nil
	case isQuotaExceeded(err):
		// The old child uses the quota while it exists. The delete gives the
		// quota back, so the create after the delete can pass.
		logging.Logger.Info("Create dry run exceeds a quota for server-side apply, the delete gives the quota back", "child", describeObject(desired), "reason", err.Error())
		return nil
	case apierrors.IsInvalid(err), apierrors.IsBadRequest(err), apierrors.IsForbidden(err):
		return fmt.Errorf("the API server rejects the desired child as a new object: %w", err)
	default:
		return fmt.Errorf("create dry run failed for server-side apply: %w", err)
	}
}

// quotaExceededMessage matches the start of the message of the Forbidden
// error that the ResourceQuota admission plugin returns for a full quota, for
// example `pods "child" is forbidden: exceeded quota: ...`. The denial of an
// admission webhook or of a ValidatingAdmissionPolicy has a colon before
// "forbidden: exceeded quota: ". Thus it does not match, also if its own text
// contains "exceeded quota". Usually a resource name and an object name do not
// contain a colon. Some names do, for example RBAC names. Then the expression
// does not match, and Metacontroller keeps the child. That result is safe.
var quotaExceededMessage = regexp.MustCompile(`^[^:]*forbidden: exceeded quota: `)

// isQuotaExceeded returns true if err is the Forbidden error that the
// ResourceQuota admission plugin returns for a full quota. The API server
// does not give a reason for this case, so the function examines the
// message.
func isQuotaExceeded(err error) bool {
	var status apierrors.APIStatus
	if !apierrors.IsForbidden(err) || !errors.As(err, &status) {
		return false
	}
	return quotaExceededMessage.MatchString(status.Status().Message)
}

// deleteForSSARecreate deletes the child for a server-side apply recreate. The
// UID and resourceVersion preconditions stop the delete if another client
// changed the child after the dry runs. The next sync creates the child.
//
// The function returns each error, also NotFound. A NotFound error can occur
// when the API server does not serve the API version of the child for a
// short time. Then the child still exists, and no informer event comes. The
// work queue tries the sync again after a delay. If the child is deleted, that
// sync creates it.
func deleteForSSARecreate(ctx context.Context, client *dynamicclientset.ResourceClient, op *ApplyOperation) error {
	logging.Logger.Info("Deleting for update", "parent", describeObject(op.parent), "child", describeObject(op.desired), "reason", "Recreate update strategy selected")
	if err := client.Namespace(op.desired.GetNamespace()).Delete(ctx, op.desired.GetName(), ssaRecreateDeleteOptions(op.observed)); err != nil {
		return fmt.Errorf("delete for server-side apply recreate failed: %w", err)
	}
	return nil
}
