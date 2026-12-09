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
	commonv1 "metacontroller/pkg/controller/common/api/v1"
	commonv2 "metacontroller/pkg/controller/common/api/v2"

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
