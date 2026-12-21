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
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicapply "metacontroller/pkg/dynamic/apply"
	. "metacontroller/pkg/internal/testutils/common"
	. "metacontroller/pkg/internal/testutils/dynamic/clientset"
	. "metacontroller/pkg/internal/testutils/dynamic/discovery"
	"metacontroller/pkg/logging"

	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
)

// The tests in this file are for issue 1412. A hook can return a child with
// an owner reference to the parent without controller set to true.
// Metacontroller must still give the child a controller reference to the
// parent. Else the informer does not show the child.

// parentRefWithController returns an owner reference to parent with the
// controller field set to controller. A nil controller leaves the field unset.
func parentRefWithController(parent *unstructured.Unstructured, controller *bool) metav1.OwnerReference {
	return metav1.OwnerReference{
		APIVersion: parent.GetAPIVersion(),
		Kind:       parent.GetKind(),
		Name:       parent.GetName(),
		UID:        parent.GetUID(),
		Controller: controller,
	}
}

// otherOwnerRef returns an owner reference to an object that is not the
// parent.
func otherOwnerRef(name string) metav1.OwnerReference {
	return metav1.OwnerReference{
		APIVersion: "othergroup/v1",
		Kind:       "Other",
		Name:       name,
		UID:        types.UID(name + "-uid"),
	}
}

func TestAddControllerRef_whenNoOwnerReference_addsControllerReference(t *testing.T) {
	parent := newTestParent()
	obj := newDesiredChild("child", "value")

	addControllerRef(parent, obj)

	want := []metav1.OwnerReference{*MakeControllerRef(parent)}
	if diff := cmp.Diff(want, obj.GetOwnerReferences()); diff != "" {
		t.Errorf("unexpected owner references (-want +got):\n%s", diff)
	}
}

func TestAddControllerRef_whenParentIsController_keepsOwnerReferences(t *testing.T) {
	parent := newTestParent()
	obj := newDesiredChild("child", "value")
	// The reference has no blockOwnerDeletion. The function must not add it.
	refs := []metav1.OwnerReference{otherOwnerRef("first"), parentRefWithController(parent, ptr.To(true))}
	obj.SetOwnerReferences(refs)

	addControllerRef(parent, obj)

	if diff := cmp.Diff(refs, obj.GetOwnerReferences()); diff != "" {
		t.Errorf("unexpected owner references (-want +got):\n%s", diff)
	}
}

func TestAddControllerRef_whenParentReferenceHasNoControllerTrue_replacesItWithControllerReference(t *testing.T) {
	tests := map[string]*bool{
		"controller is false": ptr.To(false),
		"controller is unset": nil,
	}
	for name, controller := range tests {
		t.Run(name, func(t *testing.T) {
			parent := newTestParent()
			obj := newDesiredChild("child", "value")
			obj.SetOwnerReferences([]metav1.OwnerReference{
				otherOwnerRef("first"),
				parentRefWithController(parent, controller),
				otherOwnerRef("last"),
			})

			addControllerRef(parent, obj)

			want := []metav1.OwnerReference{otherOwnerRef("first"), *MakeControllerRef(parent), otherOwnerRef("last")}
			if diff := cmp.Diff(want, obj.GetOwnerReferences()); diff != "" {
				t.Errorf("unexpected owner references (-want +got):\n%s", diff)
			}
		})
	}
}

func TestAddControllerRef_whenOnlyOtherOwnerReferences_keepsThemAndAddsControllerReference(t *testing.T) {
	parent := newTestParent()
	obj := newDesiredChild("child", "value")
	obj.SetOwnerReferences([]metav1.OwnerReference{otherOwnerRef("first"), otherOwnerRef("last")})

	addControllerRef(parent, obj)

	want := []metav1.OwnerReference{otherOwnerRef("first"), otherOwnerRef("last"), *MakeControllerRef(parent)}
	if diff := cmp.Diff(want, obj.GetOwnerReferences()); diff != "" {
		t.Errorf("unexpected owner references (-want +got):\n%s", diff)
	}
}

func TestAddControllerRef_whenTwoParentReferencesWithoutController_keepsOneControllerReference(t *testing.T) {
	parent := newTestParent()
	obj := newDesiredChild("child", "value")
	obj.SetOwnerReferences([]metav1.OwnerReference{
		parentRefWithController(parent, nil),
		otherOwnerRef("other"),
		parentRefWithController(parent, ptr.To(false)),
	})

	addControllerRef(parent, obj)

	want := []metav1.OwnerReference{*MakeControllerRef(parent), otherOwnerRef("other")}
	if diff := cmp.Diff(want, obj.GetOwnerReferences()); diff != "" {
		t.Errorf("unexpected owner references (-want +got):\n%s", diff)
	}
}

func TestAddControllerRef_whenParentReferenceIsReplaced_doesNotChangeCopyOfObject(t *testing.T) {
	parent := newTestParent()
	original := newDesiredChild("child", "value")
	original.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))})
	obj := original.DeepCopy()

	addControllerRef(parent, obj)

	want := []metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))}
	if diff := cmp.Diff(want, original.GetOwnerReferences()); diff != "" {
		t.Errorf("the function changed the original object (-want +got):\n%s", diff)
	}
}

func TestServerSideApply_whenDesiredParentReferenceHasControllerFalse_createsChildWithControllerReference(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-1412-ssa-create", "value")
	desired.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))})
	cleanupCacheEntry(t, f.client, desired)
	f.patchResult = func() (*unstructured.Unstructured, error) { return nil, nil }

	err := applyCreate(t, f, parent, desired)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if f.createCount != 1 {
		t.Fatalf("expected 1 create request, got %d", f.createCount)
	}
	want := []metav1.OwnerReference{*MakeControllerRef(parent)}
	if diff := cmp.Diff(want, f.lastCreate.GetObject().(*unstructured.Unstructured).GetOwnerReferences()); diff != "" {
		t.Errorf("unexpected owner references of the created child (-want +got):\n%s", diff)
	}
}

func TestServerSideApply_whenDesiredParentReferenceHasNoController_sendsPatchWithControllerReference(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-1412-ssa-update", "new")
	desired.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, nil)})
	observed := newObservedChild(parent, newDesiredChild(desired.GetName(), "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return newObservedChild(parent, newDesiredChild(desired.GetName(), "new"), 2), nil
	}
	cleanupCacheEntry(t, f.client, desired)

	err := applyInPlace(t, f, parent, observed, desired)

	if err != nil {
		t.Fatal(err)
	}
	if len(f.patches) != 1 {
		t.Fatalf("expected 1 server-side apply patch, got %d", len(f.patches))
	}
	var patched unstructured.Unstructured
	if err := json.Unmarshal(f.patches[0], &patched.Object); err != nil {
		t.Fatal(err)
	}
	want := []metav1.OwnerReference{*MakeControllerRef(parent)}
	if diff := cmp.Diff(want, patched.GetOwnerReferences()); diff != "" {
		t.Errorf("unexpected owner references in the patch (-want +got):\n%s", diff)
	}
}

// The cache entry of an apply must match the hash that ChildIsUpToDate
// computes for the same desired child. Else a rollout waits for a child that
// is up to date.
func TestChildIsUpToDate_whenSSAAndDesiredParentReferenceHasNoController_usesCacheEntryOfApply(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-1412-ssa-up-to-date", "new")
	desired.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))})
	observed := newObservedChild(parent, newDesiredChild(desired.GetName(), "old"), 1)
	applied := newObservedChild(parent, newDesiredChild(desired.GetName(), "new"), 2)
	f.patchResult = func() (*unstructured.Unstructured, error) { return applied, nil }
	cleanupCacheEntry(t, f.client, desired)
	if err := applyInPlace(t, f, parent, observed, desired.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	patchesBefore := f.patchCount

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateInPlace, parent, applied, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if !upToDate {
		t.Error("expected the child to be up to date")
	}
	if got := f.patchCount - patchesBefore; got != 0 {
		t.Errorf("expected no dry-run request, got %d requests", got)
	}
}

// dynamicApplyFixture has a fake client for dynamic apply. It keeps the
// object of each create request and of each update request.
type dynamicApplyFixture struct {
	applier Applier
	creates []*unstructured.Unstructured
	updates []*unstructured.Unstructured
}

func newDynamicApplyFixture(t *testing.T) *dynamicApplyFixture {
	t.Helper()
	logging.InitLogging(&zap.Options{})
	f := &dynamicApplyFixture{}
	simpleDynClient := fake.NewSimpleDynamicClient(scheme)
	simpleDynClient.PrependReactor("create", "*", func(action clientgotesting.Action) (bool, runtime.Object, error) {
		obj := action.(clientgotesting.CreateAction).GetObject().(*unstructured.Unstructured)
		f.creates = append(f.creates, obj.DeepCopy())
		return true, obj, nil
	})
	simpleDynClient.PrependReactor("update", "*", func(action clientgotesting.Action) (bool, runtime.Object, error) {
		obj := action.(clientgotesting.UpdateAction).GetObject().(*unstructured.Unstructured)
		f.updates = append(f.updates, obj.DeepCopy())
		return true, obj, nil
	})
	resourceMap := NewFakeResourceMap(NewFakeClientsetWithResources(NewDefaultAPIResourceList()))
	clientset := NewClientset(NewDefaultRestConfig(), resourceMap, simpleDynClient)
	client, err := clientset.Kind(TestAPIVersion, TestKind)
	if err != nil {
		t.Fatal(err)
	}
	f.applier, err = NewApplier(client, &ApplyOptions{Strategy: ApplyStrategyDynamicApply})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// newDynamicApplyObservedChild creates desired with DynamicApply and returns
// the object of the create request, as the API server stores it. The
// function does not change desired.
func newDynamicApplyObservedChild(t *testing.T, parent, desired *unstructured.Unstructured) *unstructured.Unstructured {
	t.Helper()
	f := newDynamicApplyFixture(t)
	err := f.applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		desired:        desired.DeepCopy(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.creates) != 1 {
		t.Fatalf("expected 1 create request, got %d", len(f.creates))
	}
	observed := f.creates[0]
	observed.SetUID(types.UID(desired.GetName() + "-uid"))
	observed.SetResourceVersion("10")
	return observed
}

func TestDynamicApply_whenDesiredParentReferenceHasControllerFalse_createsChildWithControllerReference(t *testing.T) {
	f := newDynamicApplyFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-1412-dynamic-create", "value")
	desired.SetOwnerReferences([]metav1.OwnerReference{otherOwnerRef("other"), parentRefWithController(parent, ptr.To(false))})

	err := f.applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		desired:        desired,
	})

	if err != nil {
		t.Fatal(err)
	}
	if len(f.creates) != 1 {
		t.Fatalf("expected 1 create request, got %d", len(f.creates))
	}
	want := []metav1.OwnerReference{otherOwnerRef("other"), *MakeControllerRef(parent)}
	if diff := cmp.Diff(want, f.creates[0].GetOwnerReferences()); diff != "" {
		t.Errorf("unexpected owner references of the created child (-want +got):\n%s", diff)
	}
}

// The 3-way merge takes the controller field from the desired child. The
// update must not remove the controller reference that the create added.
func TestDynamicApply_whenDesiredParentReferenceHasControllerFalse_keepsControllerReferenceOnUpdate(t *testing.T) {
	f := newDynamicApplyFixture(t)
	parent := newTestParent()
	old := newDesiredChild("child-1412-dynamic-update", "old")
	old.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))})
	observed := newDynamicApplyObservedChild(t, parent, old)
	desired := newDesiredChild(old.GetName(), "new")
	desired.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))})

	err := f.applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired,
	})

	if err != nil {
		t.Fatal(err)
	}
	if len(f.updates) != 1 {
		t.Fatalf("expected 1 update request, got %d", len(f.updates))
	}
	want := []metav1.OwnerReference{*MakeControllerRef(parent)}
	if diff := cmp.Diff(want, f.updates[0].GetOwnerReferences()); diff != "" {
		t.Errorf("unexpected owner references of the updated child (-want +got):\n%s", diff)
	}
	if got, _, _ := unstructured.NestedString(f.updates[0].Object, "spec", "key"); got != "new" {
		t.Errorf("expected the spec key %q, got %q", "new", got)
	}
}

func TestDynamicApply_whenDesiredParentReferenceHasControllerFalseAndChildIsSame_sendsNoUpdate(t *testing.T) {
	f := newDynamicApplyFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-1412-dynamic-same", "value")
	desired.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))})
	observed := newDynamicApplyObservedChild(t, parent, desired)

	err := f.applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	})

	if err != nil {
		t.Fatal(err)
	}
	if len(f.updates) != 0 {
		t.Errorf("expected no update request, got %d", len(f.updates))
	}
}

func TestChildIsUpToDate_whenDynamicApplyAndDesiredParentReferenceHasControllerFalse_returnsTrue(t *testing.T) {
	parent := newTestParent()
	desired := newDesiredChild("child-1412-dynamic-up-to-date", "value")
	desired.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))})
	observed := newDynamicApplyObservedChild(t, parent, desired)
	original := desired.DeepCopy()
	options := &ApplyOptions{Strategy: ApplyStrategyDynamicApply}

	upToDate, err := ChildIsUpToDate(context.Background(), nil, options, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if !upToDate {
		t.Error("expected the child to be up to date")
	}
	if diff := cmp.Diff(original, desired); diff != "" {
		t.Errorf("the function changed the desired child (-want +got):\n%s", diff)
	}
}

// A later sync of the hook can return the child without the owner reference
// to the parent. The 3-way merge then removes the owner references that the
// last-applied annotation has and the desired child does not have. The
// controller reference must stay.
func TestDynamicApply_whenHookNoLongerReturnsParentReference_keepsControllerReference(t *testing.T) {
	sameName := otherOwnerRef("other")
	sameName.Name = newTestParent().GetName()
	tests := map[string][]metav1.OwnerReference{
		"no owner references":                          nil,
		"only other owner references":                  {otherOwnerRef("other")},
		"other owner with the same name as the parent": {sameName},
	}
	for name, refs := range tests {
		t.Run(name, func(t *testing.T) {
			f := newDynamicApplyFixture(t)
			parent := newTestParent()
			old := newDesiredChild("child-1412-dynamic-removed", "old")
			old.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))})
			observed := newDynamicApplyObservedChild(t, parent, old)
			desired := newDesiredChild(old.GetName(), "new")
			desired.SetOwnerReferences(refs)
			original := desired.DeepCopy()

			upToDate, upToDateErr := ChildIsUpToDate(context.Background(), nil, &ApplyOptions{Strategy: ApplyStrategyDynamicApply}, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)
			err := f.applier.Apply(context.Background(), &ApplyOperation{
				updateStrategy: childUpdateInPlaceStrategy{},
				parent:         parent,
				observed:       observed,
				desired:        desired,
			})

			if upToDateErr != nil {
				t.Fatal(upToDateErr)
			}
			if upToDate {
				t.Error("expected the child to be not up to date")
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(f.updates) != 1 {
				t.Fatalf("expected 1 update request, got %d", len(f.updates))
			}
			if controller := metav1.GetControllerOf(f.updates[0]); controller == nil || controller.UID != parent.GetUID() {
				t.Errorf("expected the controller reference to the parent, got %+v", f.updates[0].GetOwnerReferences())
			}
			for _, ref := range refs {
				if !containsOwnerRef(f.updates[0].GetOwnerReferences(), ref) {
					t.Errorf("expected the owner reference %+v, got %+v", ref, f.updates[0].GetOwnerReferences())
				}
			}
			if diff := cmp.Diff(original, desired); diff != "" {
				t.Errorf("ChildIsUpToDate changed the desired child (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDynamicApply_whenHookNoLongerReturnsParentReferenceAndChildIsSame_sendsNoUpdate(t *testing.T) {
	f := newDynamicApplyFixture(t)
	parent := newTestParent()
	old := newDesiredChild("child-1412-dynamic-removed-same", "value")
	old.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, ptr.To(false))})
	observed := newDynamicApplyObservedChild(t, parent, old)
	desired := newDesiredChild(old.GetName(), "value")

	upToDate, upToDateErr := ChildIsUpToDate(context.Background(), nil, &ApplyOptions{Strategy: ApplyStrategyDynamicApply}, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)
	err := f.applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired,
	})

	if upToDateErr != nil {
		t.Fatal(upToDateErr)
	}
	if !upToDate {
		t.Error("expected the child to be up to date")
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(f.updates) != 0 {
		t.Errorf("expected no update request, got %d", len(f.updates))
	}
}

// A child from an earlier version has a last-applied annotation with the
// owner reference to the parent without the controller field. The
// CompositeController adopted the child, so the live child has the
// controller reference. After the upgrade, the first sync updates the
// annotation one time. Then the child is stable.
func TestDynamicApply_whenChildHasLastAppliedFromEarlierVersion_updatesItOneTime(t *testing.T) {
	f := newDynamicApplyFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-1412-dynamic-upgrade", "value")
	desired.SetOwnerReferences([]metav1.OwnerReference{parentRefWithController(parent, nil)})
	observed := desired.DeepCopy()
	if err := dynamicapply.SetLastApplied(observed, sanitizeLastApplied(desired.UnstructuredContent())); err != nil {
		t.Fatal(err)
	}
	observed.SetOwnerReferences([]metav1.OwnerReference{*MakeControllerRef(parent)})
	observed.SetUID(types.UID(desired.GetName() + "-uid"))
	observed.SetResourceVersion("10")
	apply := func(observed *unstructured.Unstructured) {
		t.Helper()
		err := f.applier.Apply(context.Background(), &ApplyOperation{
			updateStrategy: childUpdateInPlaceStrategy{},
			parent:         parent,
			observed:       observed,
			desired:        desired.DeepCopy(),
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	apply(observed)
	if len(f.updates) != 1 {
		t.Fatalf("expected 1 update request after the upgrade, got %d", len(f.updates))
	}
	apply(f.updates[0])

	if len(f.updates) != 1 {
		t.Errorf("expected no more update requests, got %d", len(f.updates)-1)
	}
	if diff := cmp.Diff([]metav1.OwnerReference{*MakeControllerRef(parent)}, f.updates[0].GetOwnerReferences()); diff != "" {
		t.Errorf("unexpected owner references of the updated child (-want +got):\n%s", diff)
	}
}

// containsOwnerRef returns true if refs contains ref.
func containsOwnerRef(refs []metav1.OwnerReference, ref metav1.OwnerReference) bool {
	for _, r := range refs {
		if cmp.Equal(r, ref) {
			return true
		}
	}
	return false
}
