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

package composite

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
	"metacontroller/pkg/controller/common/api"
	commonv1 "metacontroller/pkg/controller/common/api/v1"
	commonv2 "metacontroller/pkg/controller/common/api/v2"
	v1 "metacontroller/pkg/controller/composite/api/v1"
	dynamicapply "metacontroller/pkg/dynamic/apply"
	dynamicobject "metacontroller/pkg/dynamic/object"
	. "metacontroller/pkg/internal/testutils/common"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/workqueue"
)

// recordingQueue records the items that AddAfter receives.
type recordingQueue struct {
	workqueue.TypedRateLimitingInterface[string]
	addedAfter map[string]time.Duration
}

func (q *recordingQueue) AddAfter(item string, duration time.Duration) {
	q.addedAfter[item] = duration
}

// newSSARollingTestController returns a parentController with the
// server-side-apply strategy. Each patch request gets the result of
// patchResult.
func newSSARollingTestController(t *testing.T, patchResult func() (runtime.Object, error)) (*parentController, *recordingQueue) {
	t.Helper()
	_, _, dynClient, parentClient, parentInformer := newDefaultControllerClientsAndInformers(func(client *fake.FakeDynamicClient) {
		client.PrependReactor("patch", "*", func(clientgotesting.Action) (bool, runtime.Object, error) {
			result, err := patchResult()
			return true, result, err
		})
	}, false)
	queue := &recordingQueue{TypedRateLimitingInterface: NewDefaultWorkQueue(), addedAfter: map[string]time.Duration{}}
	t.Cleanup(queue.ShutDown)
	pc := &parentController{
		dynClient:      dynClient,
		parentClient:   parentClient,
		parentInformer: parentInformer,
		queue:          queue,
		rolloutBackoff: newRolloutBackoff(),
		ssaOptions: &common.ApplyOptions{
			Strategy:     common.ApplyStrategyServerSideApply,
			FieldManager: "metacontroller",
		},
		updateStrategy: updateStrategyMap{
			claimMapKey(TestGroup, TestKind): {Method: v1alpha1.ChildUpdateRollingInPlace},
		},
	}
	return pc, queue
}

// newSSARollingTestRevisions returns a latest revision that claims
// latestClaims and an older revision that claims olderClaims. The latest
// revision wants all children in desired.
func newSSARollingTestRevisions(parent *unstructured.Unstructured, desired []*unstructured.Unstructured, latestClaims, olderClaims []string) []*parentRevision {
	claims := func(names []string) *v1alpha1.ControllerRevision {
		revision := &v1alpha1.ControllerRevision{}
		if len(names) > 0 {
			revision.Children = []v1alpha1.ControllerRevisionChildren{{APIGroup: TestGroup, Kind: TestKind, Names: names}}
		}
		return revision
	}
	latest := &parentRevision{
		parent:          parent,
		revision:        claims(latestClaims),
		syncResult:      &v1.CompositeHookResponse{Status: map[string]interface{}{}, Children: desired},
		desiredChildMap: commonv1.MakeRelativeObjectMap(parent, desired),
	}
	older := &parentRevision{
		parent:   parent,
		revision: claims(olderClaims),
	}
	return []*parentRevision{latest, older}
}

func newSSARollingTestChild(parent *unstructured.Unstructured, name, value string) *unstructured.Unstructured {
	child := NewUnstructured(TestAPIVersion, TestKind, parent.GetNamespace(), name)
	child.Object["spec"] = map[string]interface{}{"key": value}
	return child
}

// newSSARollingTestObserved returns the child as the API server stores it.
func newSSARollingTestObserved(parent, desired *unstructured.Unstructured) *unstructured.Unstructured {
	observed := desired.DeepCopy()
	observed.SetOwnerReferences([]metav1.OwnerReference{*common.MakeControllerRef(parent)})
	observed.SetUID(types.UID("uid-" + desired.GetName()))
	observed.SetGeneration(1)
	observed.SetResourceVersion("1")
	return observed
}

func requireUpdatedCondition(t *testing.T, status map[string]interface{}, reason string) {
	t.Helper()
	condition, err := dynamicobject.GetStatusCondition(map[string]interface{}{"status": status}, updatedConditionType)
	if err != nil || condition == nil {
		t.Fatalf("expected the condition %s, got %v, %v", updatedConditionType, condition, err)
	}
	if condition.Reason != reason {
		t.Fatalf("expected the reason %s, got %s (%s)", reason, condition.Reason, condition.Message)
	}
}

func newSSARollingTestParent(name string) *unstructured.Unstructured {
	parent := NewUnstructured("example.com/v1", "Parent", "rolling-ns", name)
	parent.SetUID(types.UID("uid-" + name))
	return parent
}

// The dry-run of a child on the latest revision fails with a timeout. No
// informer event comes for this error. The rollout must sync the parent
// again after a delay.
func TestSyncRollingUpdate_whenSSADryRunFails_requeuesParentAfterDelay(t *testing.T) {
	pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) {
		return nil, apierrors.NewServerTimeout(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "patch", 1)
	})
	parent := newSSARollingTestParent("parent-dry-run-fails")
	childA := newSSARollingTestChild(parent, "rolling-dry-run-fails-a", "new")
	childB := newSSARollingTestChild(parent, "rolling-dry-run-fails-b", "new")
	revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{childA, childB}, []string{childA.GetName()}, []string{childB.GetName()})
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{
		newSSARollingTestObserved(parent, childA),
		newSSARollingTestObserved(parent, newSSARollingTestChild(parent, childB.GetName(), "old")),
	})

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	requireUpdatedCondition(t, revisions[0].syncResult.Status, "RolloutWaiting")
	if got, ok := queue.addedAfter["rolling-ns/parent-dry-run-fails"]; !ok || got != rolloutRequeueDelay {
		t.Errorf("expected a requeue of the parent after %v, got %v", rolloutRequeueDelay, queue.addedAfter)
	}
}

// The child on the latest revision is not updated yet. The update of the
// child starts an informer event, so the rollout does not requeue the parent.
func TestSyncRollingUpdate_whenSSAChildIsNotUpdated_doesNotRequeueParent(t *testing.T) {
	parent := newSSARollingTestParent("parent-not-updated")
	childA := newSSARollingTestChild(parent, "rolling-not-updated-a", "new")
	childB := newSSARollingTestChild(parent, "rolling-not-updated-b", "new")
	dryRunResult := newSSARollingTestObserved(parent, childA)
	dryRunResult.SetGeneration(2)
	pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) { return dryRunResult.DeepCopy(), nil })
	revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{childA, childB}, []string{childA.GetName()}, []string{childB.GetName()})
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{
		newSSARollingTestObserved(parent, newSSARollingTestChild(parent, childA.GetName(), "old")),
		newSSARollingTestObserved(parent, newSSARollingTestChild(parent, childB.GetName(), "old")),
	})

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	requireUpdatedCondition(t, revisions[0].syncResult.Status, "RolloutWaiting")
	if len(queue.addedAfter) != 0 {
		t.Errorf("expected no requeue, got %v", queue.addedAfter)
	}
}

// After a restart, the cache is empty. The rollout moves a child that
// already matches the latest desired child. Apply does not change the child,
// so no informer event comes. The rollout must sync the parent again after a
// delay.
func TestSyncRollingUpdate_whenSSAMovesChild_requeuesParentAfterDelay(t *testing.T) {
	pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) {
		t.Error("expected no patch request")
		return nil, nil
	})
	parent := newSSARollingTestParent("parent-moves-child")
	childA := newSSARollingTestChild(parent, "rolling-moves-child-a", "value")
	revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{childA}, nil, []string{childA.GetName()})
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{newSSARollingTestObserved(parent, childA)})

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	requireUpdatedCondition(t, revisions[0].syncResult.Status, "RolloutProgressing")
	if got, ok := queue.addedAfter["rolling-ns/parent-moves-child"]; !ok || got != rolloutRequeueDelay {
		t.Errorf("expected a requeue of the parent after %v, got %v", rolloutRequeueDelay, queue.addedAfter)
	}
}

// Admission rejects the dry-run of the check with Forbidden. A later try can
// get the same error, so the rollout syncs the parent again after a long delay.
func TestSyncRollingUpdate_whenSSADryRunIsForbidden_requeuesParentAfterLongDelay(t *testing.T) {
	pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "rolling-dry-run-forbidden-a", errors.New("denied"))
	})
	parent := newSSARollingTestParent("parent-dry-run-forbidden")
	childA := newSSARollingTestChild(parent, "rolling-dry-run-forbidden-a", "new")
	childB := newSSARollingTestChild(parent, "rolling-dry-run-forbidden-b", "new")
	revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{childA, childB}, []string{childA.GetName()}, []string{childB.GetName()})
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{
		newSSARollingTestObserved(parent, childA),
		newSSARollingTestObserved(parent, newSSARollingTestChild(parent, childB.GetName(), "old")),
	})

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	requireUpdatedCondition(t, revisions[0].syncResult.Status, "RolloutWaiting")
	if got, ok := queue.addedAfter["rolling-ns/parent-dry-run-forbidden"]; !ok || got != rolloutCheckErrorRequeueDelay {
		t.Errorf("expected a requeue of the parent after %v, got %v", rolloutCheckErrorRequeueDelay, queue.addedAfter)
	}
}

// With dynamic apply, the check sends no request. A bad last-applied
// annotation gives a local error. ManageChildren returns the same error, and
// the work queue tries again with a backoff. Thus the rollout does not requeue
// the parent.
func TestSyncRollingUpdate_whenDynamicApplyCheckFails_doesNotRequeueParent(t *testing.T) {
	pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) {
		t.Fatal("expected no request")
		return nil, nil
	})
	pc.ssaOptions = nil
	parent := newSSARollingTestParent("parent-dynamic-check-fails")
	childA := newSSARollingTestChild(parent, "rolling-dynamic-check-fails-a", "new")
	childB := newSSARollingTestChild(parent, "rolling-dynamic-check-fails-b", "new")
	revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{childA, childB}, []string{childA.GetName()}, []string{childB.GetName()})
	observedA := newSSARollingTestObserved(parent, childA)
	observedA.SetAnnotations(map[string]string{dynamicapply.LastAppliedAnnotation: "{not json"})
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{
		observedA,
		newSSARollingTestObserved(parent, newSSARollingTestChild(parent, childB.GetName(), "old")),
	})

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	requireUpdatedCondition(t, revisions[0].syncResult.Status, "RolloutWaiting")
	if len(queue.addedAfter) != 0 {
		t.Errorf("expected no requeue of the parent for a local error, got %v", queue.addedAfter)
	}
}

func TestIsTemporaryCheckError(t *testing.T) {
	gr := schema.GroupResource{Group: TestGroup, Resource: TestResource}
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "transport error", err: errors.New("connection refused"), want: true},
		{name: "server timeout", err: apierrors.NewServerTimeout(gr, "patch", 1), want: true},
		{name: "timeout", err: apierrors.NewTimeoutError("timeout", 1), want: true},
		{name: "too many requests", err: apierrors.NewTooManyRequests("busy", 1), want: true},
		{name: "internal error", err: apierrors.NewInternalError(errors.New("boom")), want: true},
		{name: "service unavailable", err: apierrors.NewServiceUnavailable("down"), want: true},
		{name: "conflict", err: apierrors.NewConflict(gr, "child", errors.New("changed")), want: true},
		{name: "not found", err: apierrors.NewNotFound(gr, "child"), want: true},
		{name: "forbidden", err: apierrors.NewForbidden(gr, "child", errors.New("denied")), want: false},
		{name: "bad request", err: apierrors.NewBadRequest("bad"), want: false},
		{name: "invalid", err: apierrors.NewInvalid(schema.GroupKind{Group: TestGroup, Kind: "Test"}, "child", nil), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isTemporaryCheckError(fmt.Errorf("wrapped: %w", tt.err)); got != tt.want {
				t.Errorf("expected %v, got %v", tt.want, got)
			}
		})
	}
}

// A temporary error of the check can stay for a long time, for example if an
// admission webhook is not available. The delay of the requeue doubles after
// each error. A sync with no check error resets the delay.
func TestSyncRollingUpdate_whenSSADryRunFailsAgain_increasesRequeueDelay(t *testing.T) {
	failing := true
	parent := newSSARollingTestParent("parent-dry-run-fails-again")
	childA := newSSARollingTestChild(parent, "rolling-dry-run-fails-again-a", "new")
	childB := newSSARollingTestChild(parent, "rolling-dry-run-fails-again-b", "new")
	pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) {
		if failing {
			return nil, apierrors.NewInternalError(errors.New("failed calling webhook"))
		}
		return newSSARollingTestObserved(parent, childA), nil
	})
	newState := func() ([]*parentRevision, api.ObjectMap) {
		revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{childA, childB}, []string{childA.GetName()}, []string{childB.GetName()})
		observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{
			newSSARollingTestObserved(parent, childA),
			newSSARollingTestObserved(parent, newSSARollingTestChild(parent, childB.GetName(), "old")),
		})
		return revisions, observed
	}
	key := "rolling-ns/parent-dry-run-fails-again"

	for _, want := range []time.Duration{rolloutRequeueDelay, 2 * rolloutRequeueDelay, 4 * rolloutRequeueDelay} {
		revisions, observed := newState()
		if err := pc.syncRollingUpdate(context.Background(), revisions, observed); err != nil {
			t.Fatal(err)
		}
		if got := queue.addedAfter[key]; got != want {
			t.Errorf("expected a requeue of the parent after %v, got %v", want, got)
		}
	}

	failing = false
	revisions, observed := newState()
	if err := pc.syncRollingUpdate(context.Background(), revisions, observed); err != nil {
		t.Fatal(err)
	}
	if got := pc.rolloutBackoff.NumRequeues(key); got != 0 {
		t.Errorf("expected the backoff to reset after a sync with no check error, got %d errors", got)
	}
}

// The informer reports the delete of a parent after a temporary check error.
// The controller removes the backoff state of the parent, so that the state
// does not stay in memory.
func TestDeleteParentObject_whenRolloutBackoffHasParent_forgetsParent(t *testing.T) {
	pc, _ := newSSARollingTestController(t, func() (runtime.Object, error) { return nil, nil })
	pc.parentSelector = labels.Everything()
	parent := newSSARollingTestParent("parent-deleted-with-backoff")
	key := "rolling-ns/parent-deleted-with-backoff"
	pc.rolloutBackoff.When(key)

	pc.deleteParentObject(cache.DeletedFinalStateUnknown{Key: key, Obj: parent})

	if got := pc.rolloutBackoff.NumRequeues(key); got != 0 {
		t.Errorf("expected no backoff state for the deleted parent, got %d errors", got)
	}
}

// The latest revision claims all children, so the move loop does nothing.
// The final check sends a dry-run. The dry-run result is equal to the child,
// so the rollout is complete.
func TestSyncRollingUpdate_whenSSAAllChildrenOnLatestAndDryRunIsEqual_setsUpdatedTrue(t *testing.T) {
	parent := newSSARollingTestParent("parent-final-equal")
	child := newSSARollingTestChild(parent, "rolling-final-equal", "new")
	observedChild := newSSARollingTestObserved(parent, child)
	pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) { return observedChild.DeepCopy(), nil })
	revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{child}, []string{child.GetName()}, nil)
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{observedChild})

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	requireUpdatedCondition(t, revisions[0].syncResult.Status, "OnLatestRevision")
	if len(queue.addedAfter) != 0 {
		t.Errorf("expected no requeue, got %v", queue.addedAfter)
	}
}

// The latest revision claims all children. The dry-run of the final check
// shows that the last child is not updated yet. The update of the child
// starts an informer event, so the rollout does not requeue the parent.
func TestSyncRollingUpdate_whenSSAAllChildrenOnLatestAndLastChildIsNotUpdated_setsRolloutWaiting(t *testing.T) {
	parent := newSSARollingTestParent("parent-final-not-updated")
	child := newSSARollingTestChild(parent, "rolling-final-not-updated", "new")
	dryRunResult := newSSARollingTestObserved(parent, child)
	dryRunResult.SetGeneration(2)
	pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) { return dryRunResult.DeepCopy(), nil })
	revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{child}, []string{child.GetName()}, nil)
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{
		newSSARollingTestObserved(parent, newSSARollingTestChild(parent, child.GetName(), "old")),
	})

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	requireUpdatedCondition(t, revisions[0].syncResult.Status, "RolloutWaiting")
	if len(queue.addedAfter) != 0 {
		t.Errorf("expected no requeue, got %v", queue.addedAfter)
	}
}

// The latest revision claims all children. The dry-run of the final check
// fails with a timeout. No informer event comes for this error. The rollout
// must set RolloutWaiting, return no error, and sync the parent again after
// a delay.
func TestSyncRollingUpdate_whenSSAAllChildrenOnLatestAndDryRunFails_requeuesParentAfterDelay(t *testing.T) {
	pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) {
		return nil, apierrors.NewServerTimeout(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "patch", 1)
	})
	parent := newSSARollingTestParent("parent-final-dry-run-fails")
	child := newSSARollingTestChild(parent, "rolling-final-dry-run-fails", "new")
	revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{child}, []string{child.GetName()}, nil)
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{newSSARollingTestObserved(parent, child)})

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	requireUpdatedCondition(t, revisions[0].syncResult.Status, "RolloutWaiting")
	if got, ok := queue.addedAfter["rolling-ns/parent-final-dry-run-fails"]; !ok || got != rolloutRequeueDelay {
		t.Errorf("expected a requeue of the parent after %v, got %v", rolloutRequeueDelay, queue.addedAfter)
	}
}

// The text of a dry-run error can change at each request, for example the
// message of an admission webhook. The Updated condition must have a fixed
// message. Otherwise, each sync changes the parent status, and the status
// update starts the next sync with no delay.
func TestSyncRollingUpdate_whenSSADryRunErrorTextChanges_setsSameMessage(t *testing.T) {
	var messages []string
	for i, text := range []string{"denied by request 1", "denied by request 2"} {
		pc, queue := newSSARollingTestController(t, func() (runtime.Object, error) {
			return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "child", errors.New(text))
		})
		parent := newSSARollingTestParent("parent-dry-run-error-text")
		child := newSSARollingTestChild(parent, "rolling-dry-run-error-text", "new")
		revisions := newSSARollingTestRevisions(parent, []*unstructured.Unstructured{child}, []string{child.GetName()}, nil)
		observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{newSSARollingTestObserved(parent, child)})

		err := pc.syncRollingUpdate(context.Background(), revisions, observed)

		if err != nil {
			t.Fatal(err)
		}
		requireUpdatedCondition(t, revisions[0].syncResult.Status, "RolloutWaiting")
		condition := getUpdatedCondition(t, revisions[0].syncResult.Status)
		if strings.Contains(condition.Message, text) {
			t.Errorf("sync %d: expected a message without the error text %q, got %q", i, text, condition.Message)
		}
		if _, ok := queue.addedAfter["rolling-ns/parent-dry-run-error-text"]; !ok {
			t.Errorf("sync %d: expected a requeue of the parent after a delay, got %v", i, queue.addedAfter)
		}
		messages = append(messages, condition.Message)
	}
	if messages[0] != messages[1] {
		t.Errorf("expected the same message for both errors, got %q and %q", messages[0], messages[1])
	}
}
