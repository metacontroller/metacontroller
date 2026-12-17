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
	"strings"
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	. "metacontroller/pkg/internal/testutils/common"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
)

// createdFields are the managed fields of a child from newDesiredChild.
const createdFields = `{"f:spec":{"f:key":{}}}`

// newCreatedChild returns obj as the API server stores it after a create
// request with the create field manager "metacontroller-create". If obj has no
// owner references, the result has the controller reference of
// newTestParent.
func newCreatedChild(obj *unstructured.Unstructured, resourceVersion string) *unstructured.Unstructured {
	created := obj.DeepCopy()
	created.SetUID(types.UID(obj.GetName() + "-uid"))
	created.SetGeneration(1)
	created.SetResourceVersion(resourceVersion)
	if len(created.GetOwnerReferences()) == 0 {
		created.SetOwnerReferences([]metav1.OwnerReference{*MakeControllerRef(newTestParent())})
	}
	created.SetManagedFields([]metav1.ManagedFieldsEntry{{
		Manager:    ssaCreateFieldManager(ssaTestOptions.FieldManager),
		Operation:  metav1.ManagedFieldsOperationUpdate,
		APIVersion: TestAPIVersion,
		FieldsType: "FieldsV1",
		FieldsV1:   metav1.NewFieldsV1(createdFields),
	}})
	return created
}

// withAppliedFields returns created with the managed fields of an Apply
// operation, as the API server returns it after the JSON patch.
func withAppliedFields(created *unstructured.Unstructured, resourceVersion string) *unstructured.Unstructured {
	patched := created.DeepCopy()
	managedFields := patched.GetManagedFields()
	managedFields[0].Manager = ssaTestOptions.FieldManager
	managedFields[0].Operation = metav1.ManagedFieldsOperationApply
	patched.SetManagedFields(managedFields)
	patched.SetResourceVersion(resourceVersion)
	return patched
}

func applyCreate(t *testing.T, f *ssaTestFixture, parent, desired *unstructured.Unstructured) error {
	t.Helper()
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	return applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		desired:        desired,
	})
}

// patchedManagedFields returns the managed fields of the JSON patch from
// csaupgrade.
func patchedManagedFields(t *testing.T, patch []byte) []metav1.ManagedFieldsEntry {
	t.Helper()
	var ops []struct {
		Path  string          `json:"path"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(patch, &ops); err != nil {
		t.Fatalf("the patch is not a JSON patch: %v", err)
	}
	for _, op := range ops {
		if op.Path == "/metadata/managedFields" {
			var entries []metav1.ManagedFieldsEntry
			if err := json.Unmarshal(op.Value, &entries); err != nil {
				t.Fatal(err)
			}
			return entries
		}
	}
	t.Fatalf("the patch does not change the managed fields: %s", patch)
	return nil
}

func TestServerSideApply_whenChildIsNotObserved_createsChildAndTakesAppliedOwnership(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	var created *unstructured.Unstructured
	f.createResult = func(obj *unstructured.Unstructured) *unstructured.Unstructured {
		created = newCreatedChild(obj, "10")
		return created
	}
	f.patchResult = func() (*unstructured.Unstructured, error) { return withAppliedFields(created, "11"), nil }

	if err := applyCreate(t, f, parent, desired); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if f.createCount != 1 {
		t.Fatalf("expected 1 create request, got %d", f.createCount)
	}
	if got := f.lastCreate.CreateOptions; got.FieldManager != "metacontroller-create" || len(got.DryRun) != 0 {
		t.Errorf("expected a create request with the field manager %q and no dry run, got %+v", "metacontroller-create", got)
	}
	if refs := f.lastCreate.GetObject().(*unstructured.Unstructured).GetOwnerReferences(); len(refs) != 1 || refs[0].UID != parent.GetUID() {
		t.Errorf("expected the controller reference of the parent on the created child, got %v", refs)
	}
	if len(f.patchTypes) != 1 || f.patchTypes[0] != types.JSONPatchType {
		t.Fatalf("expected only 1 JSON patch and no server-side apply patch, got %v", f.patchTypes)
	}
	entries := patchedManagedFields(t, f.lastPatch)
	if len(entries) != 1 || entries[0].Manager != ssaTestOptions.FieldManager || entries[0].Operation != metav1.ManagedFieldsOperationApply {
		t.Fatalf("expected 1 managedFields entry of %q with the Apply operation, got %+v", ssaTestOptions.FieldManager, entries)
	}
	if entries[0].FieldsV1 == nil || entries[0].FieldsV1.GetRawString() != createdFields {
		t.Errorf("expected the fields %s in the Apply entry, got %+v", createdFields, entries[0].FieldsV1)
	}

	entry, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired))
	if !ok {
		t.Fatal("expected a cache entry after the create")
	}
	if entry.uid != created.GetUID() || entry.resourceversion != "11" || !entry.applied || !entry.liveMatch {
		t.Errorf("expected an applied cache entry for UID %s at resourceVersion 11, got %+v", created.GetUID(), entry)
	}
	if want := ownedFieldsHash(withAppliedFields(created, "11"), ssaTestOptions.FieldManager); want == 0 || entry.ownedFieldsHash != want {
		t.Errorf("expected the owned fields hash %d of the moved child, got %d", want, entry.ownedFieldsHash)
	}
}

// The create dry run of a Recreate method must use the same field manager as
// the real create. Admission can examine the field manager.
func TestSSACreateDryRun_usesFieldManagerOfCreate(t *testing.T) {
	f := newSSATestFixture(t)
	desired := newDesiredChild("child", "new")
	f.createResult = func(obj *unstructured.Unstructured) *unstructured.Unstructured {
		return withAppliedFields(newCreatedChild(obj, "10"), "10")
	}
	f.patchResult = func() (*unstructured.Unstructured, error) { return nil, nil }

	if err := ssaCreateDryRun(context.Background(), f.client, ssaTestOptions.FieldManager, desired); err != nil {
		t.Fatal(err)
	}
	dryRunManager := f.lastCreate.CreateOptions.FieldManager
	if _, _, err := ssaCreate(context.Background(), f.client.Namespace(TestNamespace), ssaTestOptions.FieldManager, desired); err != nil {
		t.Fatal(err)
	}
	createManager := f.lastCreate.CreateOptions.FieldManager

	if dryRunManager != createManager || createManager != ssaCreateFieldManager(ssaTestOptions.FieldManager) {
		t.Errorf("expected the field manager %q in the create dry run and in the create, got %q and %q", ssaCreateFieldManager(ssaTestOptions.FieldManager), dryRunManager, createManager)
	}
}

func TestServerSideApply_whenCreateAlreadyExists_doesNotChangeObject(t *testing.T) {
	f := newSSATestFixture(t)
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	f.createErr = newAlreadyExists(desired.GetName())
	f.patchResult = func() (*unstructured.Unstructured, error) {
		t.Error("expected no patch request")
		return nil, nil
	}

	if err := applyCreate(t, f, newTestParent(), desired); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if f.createCount != 1 {
		t.Errorf("expected 1 create request, got %d", f.createCount)
	}
	if f.patchCount != 0 {
		t.Errorf("expected no patch request, got %d", f.patchCount)
	}
	if _, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired)); ok {
		t.Error("expected no cache entry")
	}
}

func TestServerSideApply_whenCreateFails_returnsError(t *testing.T) {
	f := newSSATestFixture(t)
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	f.createErr = newInvalid(desired.GetName(), "rejected")
	f.patchResult = func() (*unstructured.Unstructured, error) { return nil, nil }

	err := applyCreate(t, f, newTestParent(), desired)

	if !apierrors.IsInvalid(err) {
		t.Fatalf("expected an Invalid error, got %v", err)
	}
	if f.patchCount != 0 {
		t.Errorf("expected no patch request, got %d", f.patchCount)
	}
	if _, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired)); ok {
		t.Error("expected no cache entry")
	}
}

// The create succeeds, but the ownership patch fails. Apply must return the
// error. It must also keep the applied state of the created child. Then the
// rule of issue 1376 can keep the child after the next sync moves the fields.
// The entry must not match a child.
func TestServerSideApply_whenOwnershipPatchFails_returnsErrorAndStoresAppliedEntryThatDoesNotMatch(t *testing.T) {
	f := newSSATestFixture(t)
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	created := newCreatedChild(desired, "10")
	f.createResult = func(*unstructured.Unstructured) *unstructured.Unstructured { return created.DeepCopy() }
	f.patchResult = func() (*unstructured.Unstructured, error) { return nil, errors.New("connection refused") }

	if err := applyCreate(t, f, newTestParent(), desired); err == nil {
		t.Fatal("expected an error")
	}

	key := lastUpdateCacheKey(f.client, desired)
	entry, ok := lastUpdatedCache.Load(key)
	if !ok {
		t.Fatal("expected a cache entry after the create")
	}
	if !entry.applied || entry.liveMatch || entry.uid != created.GetUID() {
		t.Errorf("expected an applied entry without liveMatch for UID %s, got %+v", created.GetUID(), entry)
	}
	moved := withAppliedFields(created, "11")
	for name, obj := range map[string]*unstructured.Unstructured{
		"created child": created,
		"moved child":   moved,
	} {
		if cacheEntryMatches(entry, obj, entry.hash, ssaTestOptions.FieldManager) {
			t.Errorf("expected that the entry does not match the %s", name)
		}
	}
	if !desiredUnchangedSinceLastApply(lastUpdatedCache, key, moved, entry.hash) {
		t.Error("expected that the desired child is unchanged since the create")
	}
}

func TestSSATakeAppliedOwnership_whenConflict_readsObjectAndTriesAgain(t *testing.T) {
	f := newSSATestFixture(t)
	created := newCreatedChild(newDesiredChild("child", "new"), "10")
	current := newCreatedChild(newDesiredChild("child", "new"), "12")
	f.getResult = func() (*unstructured.Unstructured, error) { return current.DeepCopy(), nil }
	f.patchResult = func() (*unstructured.Unstructured, error) {
		if f.patchCount == 1 {
			return nil, apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "child", errors.New("changed"))
		}
		return withAppliedFields(current, "13"), nil
	}

	got, err := ssaTakeAppliedOwnership(context.Background(), f.client.Namespace(TestNamespace), ssaTestOptions.FieldManager, created)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if f.patchCount != 2 {
		t.Errorf("expected 2 patch requests, got %d", f.patchCount)
	}
	if !strings.Contains(string(f.lastPatch), `"value":"12"`) {
		t.Errorf("expected the resourceVersion 12 of the object that the function read again, got %s", f.lastPatch)
	}
	if got.GetResourceVersion() != "13" {
		t.Errorf("expected the patched object, got resourceVersion %s", got.GetResourceVersion())
	}
}

func TestSSATakeAppliedOwnership_whenObjectHasOtherUID_returnsErrorAndDoesNotPatchIt(t *testing.T) {
	f := newSSATestFixture(t)
	created := newCreatedChild(newDesiredChild("child", "new"), "10")
	other := newCreatedChild(newDesiredChild("child", "new"), "12")
	other.SetUID("other-uid")
	f.getResult = func() (*unstructured.Unstructured, error) { return other, nil }
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "child", errors.New("changed"))
	}

	_, err := ssaTakeAppliedOwnership(context.Background(), f.client.Namespace(TestNamespace), ssaTestOptions.FieldManager, created)

	if err == nil {
		t.Fatal("expected an error")
	}
	if f.patchCount != 1 {
		t.Errorf("expected only the first patch request, got %d", f.patchCount)
	}
}

func TestSSATakeAppliedOwnership_whenNoUpdateEntry_sendsNoPatch(t *testing.T) {
	f := newSSATestFixture(t)
	created := withAppliedFields(newCreatedChild(newDesiredChild("child", "new"), "10"), "10")
	f.patchResult = func() (*unstructured.Unstructured, error) { return nil, nil }

	got, err := ssaTakeAppliedOwnership(context.Background(), f.client.Namespace(TestNamespace), ssaTestOptions.FieldManager, created)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if f.patchCount != 0 {
		t.Errorf("expected no patch request, got %d", f.patchCount)
	}
	if got.GetResourceVersion() != "10" {
		t.Errorf("expected the same object, got resourceVersion %s", got.GetResourceVersion())
	}
}

// createChangedChild creates desired. Another client changes the child after
// the create, so the first JSON patch gets a Conflict error. The function
// returns the live child after the second JSON patch.
func createChangedChild(t *testing.T, f *ssaTestFixture, parent, desired *unstructured.Unstructured) *unstructured.Unstructured {
	t.Helper()
	var changed *unstructured.Unstructured
	f.createResult = func(obj *unstructured.Unstructured) *unstructured.Unstructured {
		changed = newCreatedChild(obj, "12")
		changed.Object["spec"] = map[string]interface{}{"key": "other-client"}
		changed.SetGeneration(2)
		return newCreatedChild(obj, "10")
	}
	f.getResult = func() (*unstructured.Unstructured, error) { return changed.DeepCopy(), nil }
	f.patchResult = func() (*unstructured.Unstructured, error) {
		if f.patchCount == 1 {
			return nil, apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "child", errors.New("changed"))
		}
		return withAppliedFields(changed, "13"), nil
	}

	if err := applyCreate(t, f, parent, desired); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if f.patchCount != 2 {
		t.Errorf("expected 2 patch requests, got %d", f.patchCount)
	}
	return withAppliedFields(changed, "13")
}

// Another client changed the child after the create. The cache entry must
// keep applied, so that the rule of issue 1376 can keep the child. The entry
// must not match a child, so that the next sync examines the child.
func TestServerSideApply_whenChildChangesBeforeOwnershipPatch_storesAppliedEntryThatDoesNotMatch(t *testing.T) {
	f := newSSATestFixture(t)
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)

	live := createChangedChild(t, f, newTestParent(), desired)

	entry, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired))
	if !ok {
		t.Fatal("expected a cache entry after the create")
	}
	if !entry.applied || entry.liveMatch || entry.uid != live.GetUID() {
		t.Errorf("expected an applied entry without liveMatch for UID %s, got %+v", live.GetUID(), entry)
	}
	noOwnedFields := live.DeepCopy()
	noOwnedFields.SetManagedFields(nil)
	noGeneration := live.DeepCopy()
	noGeneration.SetGeneration(0)
	for name, obj := range map[string]*unstructured.Unstructured{
		"live child":                   live,
		"child without an Apply entry": noOwnedFields,
		"child without a generation":   noGeneration,
		"create response":              newCreatedChild(desired, "10"),
	} {
		if cacheEntryMatches(entry, obj, entry.hash, ssaTestOptions.FieldManager) {
			t.Errorf("expected that the entry does not match the %s", name)
		}
	}
}

// The scheduler can change a Pod after the create. A create-only mutating
// webhook makes each update dry run Invalid (issue 1376). The hook returns
// the same desired child. Apply must keep the child.
func TestServerSideApply_whenRecreateAfterChildChangedBeforeOwnershipPatch_keepsChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	live := createChangedChild(t, f, parent, desired.DeepCopy())
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "field is immutable")
	}
	f.createErr = newAlreadyExists(desired.GetName())

	if err := applyRecreate(t, f, parent, live, desired.DeepCopy()); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if f.deleted {
		t.Error("expected no delete, because the desired child did not change since the create")
	}
}

func TestServerSideApply_whenConflictAndContentIsSame_storesCacheEntry(t *testing.T) {
	f := newSSATestFixture(t)
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	var current *unstructured.Unstructured
	f.createResult = func(obj *unstructured.Unstructured) *unstructured.Unstructured {
		current = newCreatedChild(obj, "12")
		current.Object["status"] = map[string]interface{}{"ready": true}
		return newCreatedChild(obj, "10")
	}
	f.getResult = func() (*unstructured.Unstructured, error) { return current.DeepCopy(), nil }
	f.patchResult = func() (*unstructured.Unstructured, error) {
		if f.patchCount == 1 {
			return nil, apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "child", errors.New("changed"))
		}
		return withAppliedFields(current, "13"), nil
	}

	if err := applyCreate(t, f, newTestParent(), desired); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	entry, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired))
	if !ok || entry.resourceversion != "13" {
		t.Errorf("expected a cache entry at resourceVersion 13 after a status change, got %+v", entry)
	}
}

func TestServerSideApply_whenDesiredChildHasNoName_returnsErrorAndDoesNotCreate(t *testing.T) {
	f := newSSATestFixture(t)
	desired := newDesiredChild("", "new")
	desired.SetGenerateName("child-")
	f.patchResult = func() (*unstructured.Unstructured, error) { return nil, nil }

	err := applyCreate(t, f, newTestParent(), desired)

	if err == nil || !strings.Contains(err.Error(), "metadata.name") {
		t.Fatalf("expected an error about metadata.name, got %v", err)
	}
	if f.createCount != 0 || f.patchCount != 0 {
		t.Errorf("expected no create and no patch request, got %d creates and %d patches", f.createCount, f.patchCount)
	}
}

// The create passed, but the ownership patch failed. The child keeps the
// Update entry of the create field manager. The next sync observes the child.
// It must move the fields to the Apply entry before the server-side apply.
// Then the apply can remove a field that the hook no longer returns.
func TestServerSideApply_whenOwnershipPatchFailedBefore_movesFieldsOnObservedSync(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	var created *unstructured.Unstructured
	f.createResult = func(obj *unstructured.Unstructured) *unstructured.Unstructured {
		created = newCreatedChild(obj, "10")
		return created
	}
	f.patchResult = func() (*unstructured.Unstructured, error) { return nil, errors.New("connection refused") }
	if err := applyCreate(t, f, parent, desired); err == nil {
		t.Fatal("expected an error from the first sync")
	}

	// The hook no longer returns spec.key.
	reduced := NewUnstructured(TestAPIVersion, TestKind, TestNamespace, "child")
	f.patchTypes = nil
	f.patchResult = func() (*unstructured.Unstructured, error) {
		if len(f.patchTypes) == 1 {
			return withAppliedFields(created, "11"), nil
		}
		applied := withAppliedFields(created, "12")
		delete(applied.Object, "spec")
		return applied, nil
	}
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		observed:       created.DeepCopy(),
		desired:        reduced,
	}); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(f.patchTypes) != 2 || f.patchTypes[0] != types.JSONPatchType || f.patchTypes[1] != types.ApplyPatchType {
		t.Fatalf("expected a JSON patch and then a server-side apply patch, got %v", f.patchTypes)
	}
	var applied map[string]interface{}
	if err := json.Unmarshal(f.lastPatch, &applied); err != nil {
		t.Fatal(err)
	}
	if _, ok := applied["spec"]; ok {
		t.Errorf("expected an apply patch without spec, got %s", f.lastPatch)
	}
	entry, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, reduced))
	if !ok || entry.resourceversion != "12" {
		t.Errorf("expected a cache entry from the apply at resourceVersion 12, got %+v", entry)
	}
}

// The move of the managed fields failed after the create, and it fails again
// on the next sync. Apply must not return the error. It must update the child
// with the server-side apply patch.
func TestServerSideApply_whenRecoveryMoveFails_updatesChildWithoutMove(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	observed := newCreatedChild(desired, "10")
	f.patchResult = func() (*unstructured.Unstructured, error) {
		if len(f.patchTypes) == 1 {
			return nil, errors.New("connection refused")
		}
		return withAppliedFields(observed, "11"), nil
	}
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}

	err = applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		observed:       observed.DeepCopy(),
		desired:        desired,
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(f.patchTypes) != 2 || f.patchTypes[0] != types.JSONPatchType || f.patchTypes[1] != types.ApplyPatchType {
		t.Fatalf("expected a JSON patch and then a server-side apply patch, got %v", f.patchTypes)
	}
	entry, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired))
	if !ok || entry.resourceversion != "11" {
		t.Errorf("expected a cache entry from the apply at resourceVersion 11, got %+v", entry)
	}
}

// The move of the managed fields gets a Conflict error. The function reads the
// child again. Another client released, deleted, or replaced the child. Apply
// must not patch or delete this child. The read gives a new resourceVersion,
// so the preconditions of the recreate delete do not protect the child.
func TestServerSideApply_whenChildIsLostDuringRecoveryMove_doesNotChangeIt(t *testing.T) {
	otherParent := newTestParent()
	otherParent.SetUID("other-parent-uid")
	deletionTime := metav1.Now()
	changes := map[string]func(*unstructured.Unstructured){
		"released": func(obj *unstructured.Unstructured) { obj.SetOwnerReferences(nil) },
		"released without the create entry": func(obj *unstructured.Unstructured) {
			obj.SetOwnerReferences(nil)
			obj.SetManagedFields(nil)
		},
		"other controller": func(obj *unstructured.Unstructured) {
			obj.SetOwnerReferences([]metav1.OwnerReference{*MakeControllerRef(otherParent)})
		},
		"terminating": func(obj *unstructured.Unstructured) { obj.SetDeletionTimestamp(&deletionTime) },
		"replaced":    func(obj *unstructured.Unstructured) { obj.SetUID("other-uid") },
	}
	strategies := map[string]ChildUpdateStrategy{
		"InPlace":  childUpdateInPlaceStrategy{},
		"Recreate": childUpdateRecreateStrategy{},
	}
	for changeName, change := range changes {
		for strategyName, strategy := range strategies {
			t.Run(changeName+"/"+strategyName, func(t *testing.T) {
				f := newSSATestFixture(t)
				desired := newDesiredChild("child", "new")
				cleanupCacheEntry(t, f.client, desired)
				observed := newCreatedChild(newDesiredChild("child", "old"), "10")
				current := newCreatedChild(newDesiredChild("child", "old"), "12")
				change(current)
				f.getResult = func() (*unstructured.Unstructured, error) { return current.DeepCopy(), nil }
				f.createErr = newAlreadyExists(desired.GetName())
				f.patchResult = func() (*unstructured.Unstructured, error) {
					if f.patchCount == 1 {
						return nil, apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "child", errors.New("changed"))
					}
					changed := withAppliedFields(newCreatedChild(desired, "13"), "13")
					changed.SetUID(current.GetUID())
					changed.SetOwnerReferences(current.GetOwnerReferences())
					return changed, nil
				}
				applier, err := NewApplier(f.client, ssaTestOptions)
				if err != nil {
					t.Fatal(err)
				}

				err = applier.Apply(context.Background(), &ApplyOperation{
					updateStrategy: strategy,
					parent:         newTestParent(),
					observed:       observed,
					desired:        desired,
				})

				if err != nil {
					t.Errorf("expected no error, got %v", err)
				}
				if f.patchCount != 1 {
					t.Errorf("expected only the first JSON patch, got %v", f.patchTypes)
				}
				if f.deleted {
					t.Errorf("expected no delete, got a delete with the options %+v", f.deleteOptions)
				}
				if entry, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired)); ok {
					t.Errorf("expected no cache entry, got %+v", entry)
				}
			})
		}
	}
}

// A mutating admission can change the controller reference during the JSON
// patch. Then Apply must not change the child after the patch.
func TestServerSideApply_whenRecoveryMoveReturnsReleasedChild_doesNotChangeItAgain(t *testing.T) {
	f := newSSATestFixture(t)
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	observed := newCreatedChild(newDesiredChild("child", "old"), "10")
	f.createErr = newAlreadyExists(desired.GetName())
	f.patchResult = func() (*unstructured.Unstructured, error) {
		released := withAppliedFields(observed, "11")
		released.SetOwnerReferences(nil)
		return released, nil
	}

	if err := applyRecreate(t, f, newTestParent(), observed.DeepCopy(), desired); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if f.patchCount != 1 || f.deleted {
		t.Errorf("expected only the JSON patch, got the patches %v and deleted=%t", f.patchTypes, f.deleted)
	}
}

// A child that dynamic apply created has an Update entry of the field manager
// "metacontroller". Metacontroller must not move these fields.
func TestServerSideApply_whenObservedChildHasDynamicApplyEntry_doesNotMoveFields(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	observed := newCreatedChild(desired, "10")
	managedFields := observed.GetManagedFields()
	managedFields[0].Manager = ssaTestOptions.FieldManager
	observed.SetManagedFields(managedFields)
	observed.SetOwnerReferences([]metav1.OwnerReference{*MakeControllerRef(parent)})
	f.patchResult = func() (*unstructured.Unstructured, error) { return withAppliedFields(observed, "11"), nil }
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}

	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired,
	}); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(f.patchTypes) != 1 || f.patchTypes[0] != types.ApplyPatchType {
		t.Errorf("expected only a server-side apply patch, got %v", f.patchTypes)
	}
}

func TestApplyOptionsValidate(t *testing.T) {
	tests := []struct {
		name    string
		options ApplyOptions
		wantErr bool
	}{
		{name: "dynamic apply ignores the field manager", options: ApplyOptions{Strategy: ApplyStrategyDynamicApply}},
		{name: "default field manager", options: ApplyOptions{Strategy: ApplyStrategyServerSideApply, FieldManager: "metacontroller"}},
		{name: "field manager of 121 bytes", options: ApplyOptions{Strategy: ApplyStrategyServerSideApply, FieldManager: strings.Repeat("a", 121)}},
		{name: "field manager of 122 bytes is too long for the create field manager", options: ApplyOptions{Strategy: ApplyStrategyServerSideApply, FieldManager: strings.Repeat("a", 122)}, wantErr: true},
		{name: "empty field manager", options: ApplyOptions{Strategy: ApplyStrategyServerSideApply}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.options.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// The move of the managed fields failed after the create. The OnDelete
// method does not change an observed child. Apply must not send the JSON
// patch of the move.
func TestServerSideApply_whenOnDeleteAndMoveIsPending_doesNotPatchChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child", "new")
	cleanupCacheEntry(t, f.client, desired)
	observed := newCreatedChild(desired, "10")
	f.patchResult = func() (*unstructured.Unstructured, error) { return withAppliedFields(observed, "11"), nil }
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}

	err = applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateOnDeleteStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	})

	if err != nil {
		t.Fatal(err)
	}
	if f.patchCount != 0 {
		t.Errorf("expected no patch request, got %v", f.patchTypes)
	}
}

// Only the update methods that change an observed child move the managed
// fields of a failed move. A new update method must be in this table.
func TestRecoversManagedFieldsMove(t *testing.T) {
	tests := map[v1alpha1.ChildUpdateMethod]bool{
		"":                                  false,
		v1alpha1.ChildUpdateOnDelete:        false,
		v1alpha1.ChildUpdateInPlace:         true,
		v1alpha1.ChildUpdateRecreate:        true,
		v1alpha1.ChildUpdateRollingInPlace:  true,
		v1alpha1.ChildUpdateRollingRecreate: true,
	}
	for method, want := range tests {
		if got := recoversManagedFieldsMove(method); got != want {
			t.Errorf("recoversManagedFieldsMove(%q) = %v, want %v", method, got, want)
		}
	}
}
