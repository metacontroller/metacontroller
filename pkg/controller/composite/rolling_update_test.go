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
	"reflect"
	"strings"
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
	"metacontroller/pkg/controller/common/api"
	commonv1 "metacontroller/pkg/controller/common/api/v1"
	commonv2 "metacontroller/pkg/controller/common/api/v2"
	v1 "metacontroller/pkg/controller/composite/api/v1"
	dynamicobject "metacontroller/pkg/dynamic/object"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var testChildGroupKind = schema.GroupKind{Group: "example.com", Kind: "Child"}

func newRollingTestObject(apiVersion, kind, namespace, name string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion(apiVersion)
	obj.SetKind(kind)
	obj.SetNamespace(namespace)
	obj.SetName(name)
	return obj
}

// relativeChildName returns the name that a ControllerRevision stores for
// the child.
func relativeChildName(t *testing.T, parent, child *unstructured.Unstructured) string {
	t.Helper()
	desired := commonv1.MakeRelativeObjectMap(parent, []*unstructured.Unstructured{child})
	for _, objects := range desired {
		for name := range objects {
			return name
		}
	}
	t.Fatal("no child in the relative object map")
	return ""
}

func TestFindObservedChild_whenParentAndChildAreNamespaced_findsChild(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	child := newRollingTestObject("example.com/v1", "Child", "ns", "child")
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{child})
	name := relativeChildName(t, parent, child)

	got := findObservedChild(observed, parent, testChildGroupKind, name)

	if got == nil || got.GetName() != "child" {
		t.Fatalf("expected to find the child with relative name %q, got %v", name, got)
	}
}

func TestFindObservedChild_whenParentIsClusterScopedAndChildIsNamespaced_findsChild(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "", "parent")
	child := newRollingTestObject("example.com/v1", "Child", "ns", "child")
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{child})
	name := relativeChildName(t, parent, child)

	got := findObservedChild(observed, parent, testChildGroupKind, name)

	if got == nil || got.GetName() != "child" {
		t.Fatalf("expected to find the child with relative name %q, got %v", name, got)
	}
}

func TestFindObservedChild_whenChildIsClusterScoped_findsChild(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "", "parent")
	child := newRollingTestObject("example.com/v1", "Child", "", "child")
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{child})
	name := relativeChildName(t, parent, child)

	got := findObservedChild(observed, parent, testChildGroupKind, name)

	if got == nil || got.GetName() != "child" {
		t.Fatalf("expected to find the child with relative name %q, got %v", name, got)
	}
}

func TestFindObservedChild_whenChildIsNotObserved_returnsNil(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	observed := commonv2.MakeUniformObjectMap(parent, nil)

	got := findObservedChild(observed, parent, testChildGroupKind, "child")

	if got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
}

// The latest revision claims children a and b, but the hook now returns only
// a. An older revision claims a and c. Before the fix, the revisions kept all
// old claims, and shouldContinueRolling called ApplyUpdate for child b with a
// nil desired object.
func TestSyncRevisionClaims_whenLatestRevisionDropsChild_removesClaim(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	childA := newRollingTestObject("example.com/v1", "Child", "ns", "a")
	childB := newRollingTestObject("example.com/v1", "Child", "ns", "b")
	childC := newRollingTestObject("example.com/v1", "Child", "ns", "c")
	pc := &parentController{updateStrategy: updateStrategyMap{
		claimMapKey("example.com", "Child"): {Method: v1alpha1.ChildUpdateRollingInPlace},
	}}
	latest := &parentRevision{
		parent: parent,
		revision: &v1alpha1.ControllerRevision{Children: []v1alpha1.ControllerRevisionChildren{
			{APIGroup: "example.com", Kind: "Child", Names: []string{"a", "b"}},
		}},
		desiredChildMap: commonv1.MakeRelativeObjectMap(parent, []*unstructured.Unstructured{childA, childC}),
	}
	older := &parentRevision{
		parent: parent,
		revision: &v1alpha1.ControllerRevision{Children: []v1alpha1.ControllerRevisionChildren{
			{APIGroup: "example.com", Kind: "Child", Names: []string{"a", "c"}},
		}},
	}
	// Child a already matches the latest revision.
	observedA, err := common.ApplyUpdate(childA, childA)
	if err != nil {
		t.Fatal(err)
	}
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{observedA, childB, childC})

	pc.syncRevisionClaims([]*parentRevision{latest, older})
	err = pc.shouldContinueRolling(context.Background(), latest, observed)

	if got := latest.revision.Children[0].Names; !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("expected latest revision claims [a], got %v", got)
	}
	if got := older.revision.Children[0].Names; !reflect.DeepEqual(got, []string{"c"}) {
		t.Errorf("expected older revision claims [c], got %v", got)
	}
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

// A terminating child can match the latest desired state, because ApplyUpdate
// keeps the deletionTimestamp. The rollout must wait until the child is
// created again.
func TestShouldContinueRolling_whenChildIsTerminating_returnsError(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	child := newRollingTestObject("example.com/v1", "Child", "ns", "child")
	pc := &parentController{updateStrategy: updateStrategyMap{
		claimMapKey("example.com", "Child"): {Method: v1alpha1.ChildUpdateRollingRecreate},
	}}
	latest := &parentRevision{
		parent: parent,
		revision: &v1alpha1.ControllerRevision{Children: []v1alpha1.ControllerRevisionChildren{
			{APIGroup: "example.com", Kind: "Child", Names: []string{relativeChildName(t, parent, child)}},
		}},
		desiredChildMap: commonv1.MakeRelativeObjectMap(parent, []*unstructured.Unstructured{child}),
	}
	terminating, err := common.ApplyUpdate(child, child)
	if err != nil {
		t.Fatal(err)
	}
	now := metav1.Now()
	terminating.SetDeletionTimestamp(&now)
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{terminating})

	err = pc.shouldContinueRolling(context.Background(), latest, observed)

	if err == nil || !strings.Contains(err.Error(), "is being deleted") {
		t.Fatalf("expected a 'being deleted' error, got %v", err)
	}
}

func TestAddControllerUIDLabel_whenChildHasNoLabel_addsParentUID(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	parent.SetUID("parent-uid")
	child := newRollingTestObject("example.com/v1", "Child", "ns", "child")
	child.SetLabels(map[string]string{"app": "test"})

	addControllerUIDLabel(parent, []*unstructured.Unstructured{child})

	want := map[string]string{"app": "test", "controller-uid": "parent-uid"}
	if got := child.GetLabels(); !reflect.DeepEqual(got, want) {
		t.Errorf("expected labels %v, got %v", want, got)
	}
}

func TestAddControllerUIDLabel_whenChildHasLabel_keepsValue(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	parent.SetUID("parent-uid")
	child := newRollingTestObject("example.com/v1", "Child", "ns", "child")
	child.SetLabels(map[string]string{"controller-uid": "other"})

	addControllerUIDLabel(parent, []*unstructured.Unstructured{child})

	if got := child.GetLabels()["controller-uid"]; got != "other" {
		t.Errorf("expected controller-uid %q, got %q", "other", got)
	}
}

// newLastChildRollout returns a parent controller and revisions in which the
// latest revision already claims the only child. The child type uses the
// strategy. observed changes the observed state of the child. If observed
// returns nil, the child is not observed.
func newLastChildRollout(
	t *testing.T,
	strategy *v1alpha1.CompositeControllerChildUpdateStrategy,
	observed func(*unstructured.Unstructured) *unstructured.Unstructured,
) (*parentController, []*parentRevision, api.ObjectMap) {
	t.Helper()
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	return newLastChildRolloutForParent(t, parent, strategy, observed)
}

// newLastChildRolloutForParent is newLastChildRollout for the given parent.
// The child is in the namespace "ns".
func newLastChildRolloutForParent(
	t *testing.T,
	parent *unstructured.Unstructured,
	strategy *v1alpha1.CompositeControllerChildUpdateStrategy,
	observed func(*unstructured.Unstructured) *unstructured.Unstructured,
) (*parentController, []*parentRevision, api.ObjectMap) {
	t.Helper()
	child := newRollingTestObject("example.com/v1", "Child", "ns", "child")
	pc := &parentController{updateStrategy: updateStrategyMap{
		claimMapKey("example.com", "Child"): strategy,
	}}
	latest := &parentRevision{
		parent: parent,
		revision: &v1alpha1.ControllerRevision{
			ObjectMeta: metav1.ObjectMeta{Name: "latest"},
			Children: []v1alpha1.ControllerRevisionChildren{
				{APIGroup: "example.com", Kind: "Child", Names: []string{relativeChildName(t, parent, child)}},
			},
		},
		desiredChildMap: commonv1.MakeRelativeObjectMap(parent, []*unstructured.Unstructured{child}),
		syncResult: &v1.CompositeHookResponse{
			Status:   map[string]interface{}{},
			Children: []*unstructured.Unstructured{child},
		},
	}
	observedChild, err := common.ApplyUpdate(child, child)
	if err != nil {
		t.Fatal(err)
	}
	var observedChildren []*unstructured.Unstructured
	if observedChild = observed(observedChild); observedChild != nil {
		observedChildren = append(observedChildren, observedChild)
	}
	return pc, []*parentRevision{latest}, commonv2.MakeUniformObjectMap(parent, observedChildren)
}

// getUpdatedCondition returns the Updated condition from the status.
func getUpdatedCondition(t *testing.T, status map[string]interface{}) *dynamicobject.StatusCondition {
	t.Helper()
	condition, err := dynamicobject.GetStatusCondition(map[string]interface{}{"status": status}, updatedConditionType)
	if err != nil {
		t.Fatal(err)
	}
	if condition == nil {
		t.Fatal("no Updated condition")
	}
	return condition
}

func setChildCondition(t *testing.T, child *unstructured.Unstructured, conditionType, status string) {
	t.Helper()
	condition := &dynamicobject.StatusCondition{Type: conditionType, Status: status}
	if err := dynamicobject.SetStatusCondition(child.UnstructuredContent(), condition); err != nil {
		t.Fatal(err)
	}
}

func setChildObservedGeneration(t *testing.T, child *unstructured.Unstructured, generation, observedGeneration int64) {
	t.Helper()
	child.SetGeneration(generation)
	if err := unstructured.SetNestedField(child.Object, observedGeneration, "status", "observedGeneration"); err != nil {
		t.Fatal(err)
	}
}

// The latest revision claims all children. syncRollingUpdate sets Updated=True
// only when the last child is also updated and passes the checks.
func TestSyncRollingUpdate_whenLatestRevisionClaimsAllChildren_setsUpdatedFromLastChild(t *testing.T) {
	trueStatus := "True"
	recreate := &v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRollingRecreate}
	inPlace := &v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRollingInPlace}
	readyCheck := &v1alpha1.CompositeControllerChildUpdateStrategy{
		Method: v1alpha1.ChildUpdateRollingRecreate,
		StatusChecks: v1alpha1.ChildUpdateStatusChecks{
			Conditions: []v1alpha1.StatusConditionCheck{{Type: "Ready", Status: &trueStatus}},
		},
	}
	tests := []struct {
		name          string
		strategy      *v1alpha1.CompositeControllerChildUpdateStrategy
		observed      func(*unstructured.Unstructured) *unstructured.Unstructured
		wantStatus    string
		wantReason    string
		wantInMessage string
	}{
		{
			name:     "child is updated",
			strategy: recreate,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				return child
			},
			wantStatus:    "True",
			wantReason:    "OnLatestRevision",
			wantInMessage: "latest ControllerRevision",
		},
		{
			// RollingRecreate deleted the last child and a finalizer holds it.
			name:     "child is terminating",
			strategy: recreate,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				now := metav1.Now()
				child.SetDeletionTimestamp(&now)
				return child
			},
			wantStatus:    "False",
			wantReason:    "RolloutWaiting",
			wantInMessage: "is being deleted",
		},
		{
			name:     "child is not observed",
			strategy: recreate,
			observed: func(*unstructured.Unstructured) *unstructured.Unstructured {
				return nil
			},
			wantStatus:    "False",
			wantReason:    "RolloutWaiting",
			wantInMessage: "missing child",
		},
		{
			name:     "child fails status check",
			strategy: readyCheck,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				setChildCondition(t, child, "Ready", "False")
				return child
			},
			wantStatus:    "False",
			wantReason:    "RolloutWaiting",
			wantInMessage: "failed status check",
		},
		{
			name:     "child passes status check",
			strategy: readyCheck,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				setChildCondition(t, child, "Ready", "True")
				return child
			},
			wantStatus:    "True",
			wantReason:    "OnLatestRevision",
			wantInMessage: "latest ControllerRevision",
		},
		{
			name:     "RollingInPlace child has not observed latest generation",
			strategy: inPlace,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				setChildObservedGeneration(t, child, 2, 1)
				return child
			},
			wantStatus:    "False",
			wantReason:    "RolloutWaiting",
			wantInMessage: "hasn't observed latest spec",
		},
		{
			// observedGeneration 0 is present. The controller of the child
			// did not observe a spec yet.
			name:     "RollingInPlace child has observed generation 0",
			strategy: inPlace,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				setChildObservedGeneration(t, child, 1, 0)
				return child
			},
			wantStatus:    "False",
			wantReason:    "RolloutWaiting",
			wantInMessage: "hasn't observed latest spec",
		},
		{
			// The status of a custom resource can have another shape. The
			// rollout must not wait because of it.
			name:     "RollingInPlace child has a string observedGeneration",
			strategy: inPlace,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				child.SetGeneration(2)
				if err := unstructured.SetNestedField(child.Object, "2", "status", "observedGeneration"); err != nil {
					t.Fatal(err)
				}
				return child
			},
			wantStatus:    "True",
			wantReason:    "OnLatestRevision",
			wantInMessage: "latest ControllerRevision",
		},
		{
			name:     "RollingInPlace child has a status that is not an object",
			strategy: inPlace,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				child.SetGeneration(2)
				child.Object["status"] = "ready"
				return child
			},
			wantStatus:    "True",
			wantReason:    "OnLatestRevision",
			wantInMessage: "latest ControllerRevision",
		},
		{
			name:     "RollingInPlace child has no observedGeneration",
			strategy: inPlace,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				child.SetGeneration(2)
				return child
			},
			wantStatus:    "True",
			wantReason:    "OnLatestRevision",
			wantInMessage: "latest ControllerRevision",
		},
		{
			name:     "RollingInPlace child has observed latest generation",
			strategy: inPlace,
			observed: func(child *unstructured.Unstructured) *unstructured.Unstructured {
				setChildObservedGeneration(t, child, 2, 2)
				return child
			},
			wantStatus:    "True",
			wantReason:    "OnLatestRevision",
			wantInMessage: "latest ControllerRevision",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pc, revisions, observed := newLastChildRollout(t, tt.strategy, tt.observed)

			err := pc.syncRollingUpdate(context.Background(), revisions, observed)

			if err != nil {
				t.Fatal(err)
			}
			condition := getUpdatedCondition(t, revisions[0].syncResult.Status)
			if condition.Status != tt.wantStatus || condition.Reason != tt.wantReason {
				t.Errorf("expected Updated=%v with reason %v, got Updated=%v with reason %v", tt.wantStatus, tt.wantReason, condition.Status, condition.Reason)
			}
			if !strings.Contains(condition.Message, tt.wantInMessage) {
				t.Errorf("expected message with %q, got %q", tt.wantInMessage, condition.Message)
			}
		})
	}
}

// A sync hook can copy the parent status into its response. Then the status
// already has the condition Updated=True from an earlier sync.
func TestSyncRollingUpdate_whenStatusHasUpdatedTrueAndLastChildIsTerminating_setsUpdatedFalseAndKeepsOtherConditions(t *testing.T) {
	strategy := &v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRollingRecreate}
	pc, revisions, observed := newLastChildRollout(t, strategy, func(child *unstructured.Unstructured) *unstructured.Unstructured {
		now := metav1.Now()
		child.SetDeletionTimestamp(&now)
		return child
	})
	revisions[0].syncResult.Status = map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": updatedConditionType, "status": "True"},
			map[string]interface{}{"type": "Other", "status": "True"},
		},
	}

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	condition := getUpdatedCondition(t, revisions[0].syncResult.Status)
	if condition.Status != "False" || condition.Reason != "RolloutWaiting" {
		t.Errorf("expected Updated=False with reason RolloutWaiting, got Updated=%v with reason %v", condition.Status, condition.Reason)
	}
	other, err := dynamicobject.GetStatusCondition(map[string]interface{}{"status": revisions[0].syncResult.Status}, "Other")
	if err != nil || other == nil || other.Status != "True" {
		t.Errorf("expected condition Other=True, got %+v (error: %v)", other, err)
	}
}

// The claims of a cluster-scoped parent use "<namespace>/<name>" for a
// namespaced child. The rollout loop must use the same name. Otherwise, it
// does not find the claim of the latest revision, and the rollout never
// completes.
func TestSyncRollingUpdate_whenParentIsClusterScopedAndChildIsNamespaced_setsUpdatedTrue(t *testing.T) {
	strategy := &v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRollingRecreate}
	parent := newRollingTestObject("example.com/v1", "Parent", "", "parent")
	pc, revisions, observed := newLastChildRolloutForParent(t, parent, strategy, func(child *unstructured.Unstructured) *unstructured.Unstructured {
		return child
	})

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	condition := getUpdatedCondition(t, revisions[0].syncResult.Status)
	if condition.Status != "True" || condition.Reason != "OnLatestRevision" {
		t.Errorf("expected Updated=True with reason OnLatestRevision, got Updated=%v with reason %v: %v", condition.Status, condition.Reason, condition.Message)
	}
	if names := revisions[0].revision.Children[0].Names; len(names) != 1 || names[0] != "ns/child" {
		t.Errorf("expected the claim [ns/child], got %v", names)
	}
}

// The hook returns a fixed condition Updated=True with lastTransitionTime.
// The stored parent has Updated=False, and the rollout still waits. The
// condition must keep the stored lastTransitionTime. Otherwise, each sync
// gives a new time and a new status update.
func TestSyncRollingUpdate_whenHookReturnsOtherUpdatedStatus_keepsStoredLastTransitionTime(t *testing.T) {
	strategy := &v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRollingRecreate}
	pc, revisions, observed := newLastChildRollout(t, strategy, func(child *unstructured.Unstructured) *unstructured.Unstructured {
		now := metav1.Now()
		child.SetDeletionTimestamp(&now)
		return child
	})
	revisions[0].syncResult.Status = map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": updatedConditionType, "status": "True", "lastTransitionTime": "2026-01-01T00:00:00Z"},
		},
	}
	revisions[0].parent.Object["status"] = map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": updatedConditionType, "status": "False", "lastTransitionTime": "2026-01-02T00:00:00Z"},
		},
	}

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	conditions := revisions[0].syncResult.Status["conditions"].([]interface{})
	got := conditions[0].(map[string]interface{})
	if got["status"] != "False" || got["lastTransitionTime"] != "2026-01-02T00:00:00Z" {
		t.Errorf("expected Updated=False with the stored lastTransitionTime 2026-01-02T00:00:00Z, got %v", got)
	}
}

// The sync hook can return "status": null. Then the status of the response is
// nil. The rollout must set the condition Updated in a new empty status. It
// must not panic.
func TestSyncRollingUpdate_whenHookStatusIsNull_setsUpdatedCondition(t *testing.T) {
	strategy := &v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRollingRecreate}
	pc, revisions, observed := newLastChildRollout(t, strategy, func(child *unstructured.Unstructured) *unstructured.Unstructured {
		return child
	})
	revisions[0].syncResult.Status = nil

	err := pc.syncRollingUpdate(context.Background(), revisions, observed)

	if err != nil {
		t.Fatal(err)
	}
	condition := getUpdatedCondition(t, revisions[0].syncResult.Status)
	if condition.Status != "True" || condition.Reason != "OnLatestRevision" {
		t.Errorf("expected Updated=True with reason OnLatestRevision, got Updated=%v with reason %v: %v", condition.Status, condition.Reason, condition.Message)
	}
}
