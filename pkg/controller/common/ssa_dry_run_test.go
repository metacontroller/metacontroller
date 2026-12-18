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
	"errors"
	"net/http"
	"testing"

	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	. "metacontroller/pkg/internal/testutils/common"
	. "metacontroller/pkg/internal/testutils/dynamic/clientset"
	. "metacontroller/pkg/internal/testutils/dynamic/discovery"
	"metacontroller/pkg/logging"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
)

var ssaTestOptions = &ApplyOptions{
	Strategy:     ApplyStrategyServerSideApply,
	FieldManager: "metacontroller",
}

// ssaTestFixture has a fake client. The fake client answers each patch
// request with the result of patchResult, and counts the requests. It answers
// each create request with createErr, and keeps the request. If createErr is
// nil and the request is not a dry run, the answer is the result of
// createResult. If createResult is not set, the answer is the result of
// newCreatedByApply. It answers each get request with the result of
// getResult, if it is set. It answers each delete request with deleteErr, and
// keeps the delete options.
type ssaTestFixture struct {
	client        *dynamicclientset.ResourceClient
	patchCount    int
	dryRunCount   int
	lastPatch     []byte
	patches       [][]byte
	patchTypes    []types.PatchType
	createCount   int
	lastCreate    clientgotesting.CreateActionImpl
	createErr     error
	createResult  func(*unstructured.Unstructured) *unstructured.Unstructured
	getResult     func() (*unstructured.Unstructured, error)
	deleted       bool
	deleteOptions metav1.DeleteOptions
	deleteErr     error
	patchResult   func() (*unstructured.Unstructured, error)
}

func newSSATestFixture(t *testing.T) *ssaTestFixture {
	t.Helper()
	logging.InitLogging(&zap.Options{})
	f := &ssaTestFixture{}
	simpleDynClient := fake.NewSimpleDynamicClient(scheme)
	simpleDynClient.PrependReactor("patch", "*", func(action clientgotesting.Action) (bool, runtime.Object, error) {
		f.patchCount++
		if patch, ok := action.(clientgotesting.PatchActionImpl); ok {
			f.lastPatch = patch.GetPatch()
			f.patches = append(f.patches, patch.GetPatch())
			f.patchTypes = append(f.patchTypes, patch.GetPatchType())
			if len(patch.PatchOptions.DryRun) > 0 {
				f.dryRunCount++
			}
		}
		result, err := f.patchResult()
		return true, result, err
	})
	simpleDynClient.PrependReactor("create", "*", func(action clientgotesting.Action) (bool, runtime.Object, error) {
		f.createCount++
		if createAction, ok := action.(clientgotesting.CreateActionImpl); ok {
			f.lastCreate = createAction
			if f.createErr == nil && len(createAction.CreateOptions.DryRun) == 0 {
				obj := createAction.GetObject().(*unstructured.Unstructured)
				if f.createResult != nil {
					return true, f.createResult(obj), nil
				}
				return true, newCreatedByApply(obj), nil
			}
		}
		return true, nil, f.createErr
	})
	simpleDynClient.PrependReactor("get", "*", func(action clientgotesting.Action) (bool, runtime.Object, error) {
		if f.getResult == nil {
			return false, nil, nil
		}
		result, err := f.getResult()
		return true, result, err
	})
	simpleDynClient.PrependReactor("delete", "*", func(action clientgotesting.Action) (bool, runtime.Object, error) {
		f.deleted = true
		if deleteAction, ok := action.(clientgotesting.DeleteActionImpl); ok {
			f.deleteOptions = deleteAction.DeleteOptions
		}
		return true, nil, f.deleteErr
	})
	resourceMap := NewFakeResourceMap(NewFakeClientsetWithResources(NewDefaultAPIResourceList()))
	clientset := NewClientset(NewDefaultRestConfig(), resourceMap, simpleDynClient)
	client, err := clientset.Kind(TestAPIVersion, TestKind)
	if err != nil {
		t.Fatal(err)
	}
	f.client = client
	return f
}

func newTestParent() *unstructured.Unstructured {
	parent := NewUnstructured("parentgroup/v1", "Parent", TestNamespace, "parent")
	parent.SetUID("parent-uid")
	return parent
}

// newDesiredChild returns a child as a hook sends it.
func newDesiredChild(name, value string) *unstructured.Unstructured {
	child := NewUnstructured(TestAPIVersion, TestKind, TestNamespace, name)
	child.Object["spec"] = map[string]interface{}{"key": value}
	return child
}

// newObservedChild returns the child as the API server stores it after a
// server-side apply of desired.
func newObservedChild(parent, desired *unstructured.Unstructured, generation int64) *unstructured.Unstructured {
	observed := desired.DeepCopy()
	observed.SetOwnerReferences([]metav1.OwnerReference{*MakeControllerRef(parent)})
	observed.SetUID(types.UID(desired.GetName() + "-uid"))
	observed.SetGeneration(generation)
	observed.SetResourceVersion("10")
	observed.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "metacontroller", Operation: metav1.ManagedFieldsOperationApply}})
	return observed
}

// withOwnedFields sets one managedFields entry of the field manager of
// Metacontroller with fieldsV1 in obj, and returns obj.
func withOwnedFields(obj *unstructured.Unstructured, fieldsV1 string) *unstructured.Unstructured {
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{{
		Manager:   ssaTestOptions.FieldManager,
		Operation: metav1.ManagedFieldsOperationApply,
		FieldsV1:  metav1.NewFieldsV1(fieldsV1),
	}})
	return obj
}

// newCreatedByApply returns obj with generation 1 and an Apply entry in the
// managed fields. ssaTakeAppliedOwnership sends no patch for such an object.
func newCreatedByApply(obj *unstructured.Unstructured) *unstructured.Unstructured {
	created := obj.DeepCopy()
	created.SetUID(types.UID(obj.GetName() + "-uid"))
	created.SetGeneration(1)
	created.SetResourceVersion("10")
	created.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "metacontroller", Operation: metav1.ManagedFieldsOperationApply}})
	return created
}

func newAlreadyExists(name string) error {
	return apierrors.NewAlreadyExists(schema.GroupResource{Group: TestGroup, Resource: TestResource}, name)
}

func newInvalid(name, detail string) error {
	return apierrors.NewInvalid(schema.GroupKind{Group: TestGroup, Kind: TestKind}, name, field.ErrorList{
		field.Invalid(field.NewPath("spec"), "new", detail),
	})
}

func applyRecreate(t *testing.T, f *ssaTestFixture, parent, observed, desired *unstructured.Unstructured) error {
	t.Helper()
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	return applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRecreateStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired,
	})
}

func cleanupCacheEntry(t *testing.T, client *dynamicclientset.ResourceClient, obj *unstructured.Unstructured) {
	t.Helper()
	t.Cleanup(func() {
		lastUpdatedCache.Delete(lastUpdateCacheKey(client, obj))
	})
}

func TestSSADryRunMatches_whenResultIsEqual_returnsTrue(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-equal", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }

	result, err := ssaDryRunMatches(context.Background(), f.client, "metacontroller", observed, desired)

	if err != nil {
		t.Fatal(err)
	}
	if !result.equal {
		t.Error("expected equal")
	}
	if result.ownershipChanges {
		t.Error("expected no ownership change for the same managedFields")
	}
	if f.dryRunCount != 1 {
		t.Errorf("expected 1 dry-run request, got %d", f.dryRunCount)
	}
}

// A dry-run that changes the spec returns a new generation. This is not an
// error: it shows that the child changes.
func TestSSADryRunMatches_whenDryRunChangesChild_returnsFalse(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-diff", "new")
	observed := newObservedChild(parent, newDesiredChild("child-diff", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }

	result, err := ssaDryRunMatches(context.Background(), f.client, "metacontroller", observed, desired)

	if err != nil {
		t.Fatal(err)
	}
	if result.equal {
		t.Error("expected not equal")
	}
}

// The dry run does not change the values of the child, but Metacontroller
// becomes an owner of a label that another field manager set. The result
// must show the ownership change.
func TestSSADryRunMatches_whenOnlyOwnershipChanges_returnsEqualAndOwnershipChanges(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-equal-ownership", "value")
	desired.SetLabels(map[string]string{"app": "desired"})
	observed := withOwnedFields(newObservedChild(parent, desired, 1), `{"f:spec":{"f:key":{}}}`)
	dryRunResult := withOwnedFields(observed.DeepCopy(), `{"f:metadata":{"f:labels":{"f:app":{}}},"f:spec":{"f:key":{}}}`)
	f.patchResult = func() (*unstructured.Unstructured, error) { return dryRunResult.DeepCopy(), nil }

	result, err := ssaDryRunMatches(context.Background(), f.client, "metacontroller", observed, desired)

	if err != nil {
		t.Fatal(err)
	}
	if !result.equal || !result.ownershipChanges {
		t.Errorf("expected equal and an ownership change, got %+v", result)
	}
}

// The dry run changes the values of the child and the managedFields. The
// callers do not use ownershipChanges in this case. Thus the result must not
// show an ownership change.
func TestSSADryRunMatches_whenNotEqual_returnsNoOwnershipChange(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-diff-ownership", "new")
	observed := withOwnedFields(newObservedChild(parent, newDesiredChild("child-diff-ownership", "old"), 1), `{"f:spec":{"f:key":{}}}`)
	dryRunResult := withOwnedFields(newObservedChild(parent, desired, 2), `{"f:metadata":{"f:labels":{"f:app":{}}},"f:spec":{"f:key":{}}}`)
	f.patchResult = func() (*unstructured.Unstructured, error) { return dryRunResult.DeepCopy(), nil }

	result, err := ssaDryRunMatches(context.Background(), f.client, "metacontroller", observed, desired)

	if err != nil {
		t.Fatal(err)
	}
	if result.equal || result.ownershipChanges {
		t.Errorf("expected not equal and no ownership change, got %+v", result)
	}
}

func TestSSADryRunMatches_whenCalled_sendsResourceVersionAndUIDAsPrecondition(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-precondition", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }

	if _, err := ssaDryRunMatches(context.Background(), f.client, "metacontroller", observed, desired); err != nil {
		t.Fatal(err)
	}

	sent := &unstructured.Unstructured{}
	if err := sent.UnmarshalJSON(f.lastPatch); err != nil {
		t.Fatal(err)
	}
	if sent.GetResourceVersion() != observed.GetResourceVersion() {
		t.Errorf("expected resourceVersion %q in the dry-run request, got %q", observed.GetResourceVersion(), sent.GetResourceVersion())
	}
	if sent.GetUID() != observed.GetUID() {
		t.Errorf("expected UID %q in the dry-run request, got %q", observed.GetUID(), sent.GetUID())
	}
	if desired.GetResourceVersion() != "" || desired.GetUID() != "" {
		t.Error("expected no change to the desired object")
	}
}

func TestSSADryRunMatches_whenConflict_returnsConflictError(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-conflict", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), nil)
	}

	_, err := ssaDryRunMatches(context.Background(), f.client, "metacontroller", observed, desired)

	if !apierrors.IsConflict(err) {
		t.Errorf("expected a Conflict error, got %v", err)
	}
}

func TestSSADryRunMatches_whenUIDChanges_returnsError(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-uid", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		other := observed.DeepCopy()
		other.SetUID("other-uid")
		return other, nil
	}

	if _, err := ssaDryRunMatches(context.Background(), f.client, "metacontroller", observed, desired); err == nil {
		t.Error("expected an error when the UID changes")
	}
}

// Before the fix, the dry-run result had a new generation, and Metacontroller
// returned an error instead of the recreate. The create dry run returns
// AlreadyExists, so the desired child is valid as a new object.
func TestServerSideApply_whenRecreateAndDryRunChangesChild_deletesChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	f.createErr = newAlreadyExists(desired.GetName())
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired)

	if err != nil {
		t.Fatal(err)
	}
	if f.createCount != 1 {
		t.Errorf("expected 1 create dry-run request before the delete, got %d", f.createCount)
	}
	if !f.deleted {
		t.Error("expected a delete of the child for the recreate")
	}
}

// The update dry run changes the child, but the API server rejects the
// desired child as a new object. Apply must keep the child and return an
// error. The work queue then tries the sync again.
func TestServerSideApply_whenRecreateAndDryRunChangesChildAndCreateDryRunIsInvalid_returnsErrorAndKeepsChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-create-invalid", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-create-invalid", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	f.createErr = newInvalid(desired.GetName(), "required field missing")
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired)

	if !apierrors.IsInvalid(errors.Unwrap(err)) {
		t.Errorf("expected a wrapped Invalid error, got %v", err)
	}
	if f.deleted {
		t.Error("expected no delete when the create dry-run is invalid")
	}
	if lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired)) != nil {
		t.Error("expected no cache entry when the create dry-run is invalid")
	}
}

// The create dry run must examine the object that the next sync creates. The
// request must be a dry run, and the object must not have a resourceVersion
// or a UID.
func TestServerSideApply_whenRecreate_sendsCreateDryRunWithoutResourceVersion(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-create-request", "new")
	desired.SetResourceVersion("99")
	desired.SetUID("desired-uid")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-create-request", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	f.createErr = newAlreadyExists(desired.GetName())
	cleanupCacheEntry(t, f.client, desired)

	if err := applyRecreate(t, f, parent, observed, desired); err != nil {
		t.Fatal(err)
	}

	if len(f.lastCreate.CreateOptions.DryRun) != 1 || f.lastCreate.CreateOptions.DryRun[0] != metav1.DryRunAll {
		t.Errorf("expected DryRun=[%s] in the create request, got %v", metav1.DryRunAll, f.lastCreate.CreateOptions.DryRun)
	}
	if want := ssaCreateFieldManager(ssaTestOptions.FieldManager); f.lastCreate.CreateOptions.FieldManager != want {
		t.Errorf("expected the create field manager %q in the create dry-run request, got %q", want, f.lastCreate.CreateOptions.FieldManager)
	}
	sent, ok := f.lastCreate.GetObject().(*unstructured.Unstructured)
	if !ok {
		t.Fatalf("expected an unstructured object in the create request, got %T", f.lastCreate.GetObject())
	}
	if sent.GetResourceVersion() != "" || sent.GetUID() != "" {
		t.Errorf("expected no resourceVersion and no UID in the create request, got %q and %q", sent.GetResourceVersion(), sent.GetUID())
	}
	if sent.GetName() != desired.GetName() || sent.GetNamespace() != desired.GetNamespace() {
		t.Errorf("expected %s/%s in the create request, got %s/%s", desired.GetNamespace(), desired.GetName(), sent.GetNamespace(), sent.GetName())
	}
	if len(sent.GetOwnerReferences()) != 1 || sent.GetOwnerReferences()[0].UID != parent.GetUID() {
		t.Errorf("expected the controller reference of the parent in the create request, got %v", sent.GetOwnerReferences())
	}
}

// The update dry run returns BadRequest. Apply keeps the child and stores a
// cache entry. Metacontroller does not examine the child again until the
// child or the desired child changes.
func TestServerSideApply_whenRecreateAndDryRunIsBadRequest_keepsChildAndStoresCacheEntry(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-bad-request", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-bad-request", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return nil, apierrors.NewBadRequest("bad request") }
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired)

	if err != nil {
		t.Fatal(err)
	}
	if f.deleted {
		t.Error("expected no delete when the dry-run is a bad request")
	}
	if f.createCount != 0 {
		t.Errorf("expected no create dry-run request, got %d", f.createCount)
	}
	if lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired)) == nil {
		t.Error("expected a cache entry when the dry-run is a bad request")
	}
}

// A Conflict error goes back to the work queue. The work queue then tries the
// sync again after a delay. The informer can filter the event of the change,
// so Metacontroller must not wait for it.
func TestServerSideApply_whenRecreateAndDryRunConflicts_returnsErrorAndDoesNotDeleteChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-conflict", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-conflict", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), nil)
	}
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}

	err = applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRecreateStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired,
	})

	if !apierrors.IsConflict(errors.Unwrap(err)) {
		t.Errorf("expected a wrapped Conflict error, got %v", err)
	}
	if f.deleted {
		t.Error("expected no delete when the child changed during the dry-run")
	}
	if lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired)) != nil {
		t.Error("expected no cache entry when the child changed during the dry-run")
	}
}

// Another client changes the child after the dry run and before the delete.
// The resourceVersion precondition makes the API server return a Conflict
// error. Metacontroller must not delete the new version of the child.
func TestServerSideApply_whenRecreateAndChildChangesBeforeDelete_returnsConflictError(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-delete-conflict", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-delete-conflict", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	f.deleteErr = apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), nil)
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}

	err = applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRecreateStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired,
	})

	if !apierrors.IsConflict(err) {
		t.Errorf("expected a Conflict error, got %v", err)
	}
	preconditions := f.deleteOptions.Preconditions
	if preconditions == nil || preconditions.ResourceVersion == nil || *preconditions.ResourceVersion != observed.GetResourceVersion() {
		t.Errorf("expected resourceVersion precondition %q in the delete request, got %+v", observed.GetResourceVersion(), preconditions)
	}
	if preconditions == nil || preconditions.UID == nil || *preconditions.UID != observed.GetUID() {
		t.Errorf("expected UID precondition %q in the delete request, got %+v", observed.GetUID(), preconditions)
	}
}

// The dry run returns NotFound. The child can be deleted, or the API server
// does not serve the API version of the child for a short time. Apply must
// return the error, so that the work queue tries the sync again.
func TestServerSideApply_whenRecreateAndDryRunNotFound_returnsErrorAndDoesNotDeleteChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-not-found", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-not-found", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewNotFound(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName())
	}
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}

	err = applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRecreateStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired,
	})

	if !apierrors.IsNotFound(errors.Unwrap(err)) {
		t.Errorf("expected a wrapped NotFound error, got %v", err)
	}
	if f.deleted {
		t.Error("expected no delete when the dry-run returns NotFound")
	}
	if lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired)) != nil {
		t.Error("expected no cache entry when the dry-run returns NotFound")
	}
}

// The desired child changes an immutable field, for example the spec of a Pod.
// The update dry run returns Invalid. The create dry run returns
// AlreadyExists, so a new child can have this change. Apply must delete the
// child with the UID and resourceVersion preconditions.
func TestServerSideApply_whenRecreateAndDryRunIsInvalidAndCreateDryRunAlreadyExists_deletesChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-invalid", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-invalid", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "field is immutable")
	}
	f.createErr = newAlreadyExists(desired.GetName())
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired)

	if err != nil {
		t.Fatal(err)
	}
	if f.createCount != 1 {
		t.Errorf("expected 1 create dry-run request before the delete, got %d", f.createCount)
	}
	if !f.deleted {
		t.Fatal("expected a delete of the child for the recreate")
	}
	preconditions := f.deleteOptions.Preconditions
	if preconditions == nil || preconditions.UID == nil || *preconditions.UID != observed.GetUID() {
		t.Errorf("expected the UID precondition %v in the delete request, got %v", observed.GetUID(), preconditions)
	}
	if preconditions == nil || preconditions.ResourceVersion == nil || *preconditions.ResourceVersion != observed.GetResourceVersion() {
		t.Errorf("expected the resourceVersion precondition %q in the delete request, got %v", observed.GetResourceVersion(), preconditions)
	}
	if lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired)) != nil {
		t.Error("expected no cache entry after the delete")
	}
}

// A mutating admission webhook changed an immutable field of the child on
// CREATE. The field manager of Metacontroller owns this field. Thus each
// update dry run returns Invalid, also when the desired child does not change.
// A recreate cannot help, because the webhook changes the new child again
// (issue 1376). The cache entry shows that the desired child did not change
// since the last apply. Apply must keep the child and update the cache entry.
func TestServerSideApply_whenRecreateAndDryRunIsInvalidAndDesiredChildIsUnchanged_keepsChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-invalid-unchanged", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }
	cleanupCacheEntry(t, f.client, desired)
	if err := applyRecreate(t, f, parent, observed, desired.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	changed := observed.DeepCopy()
	changed.SetGeneration(2)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "field is immutable")
	}
	f.createErr = newAlreadyExists(desired.GetName())
	patchesBefore := f.patchCount
	dryRunsBefore := f.dryRunCount

	err := applyRecreate(t, f, parent, changed, desired.DeepCopy())

	if err != nil {
		t.Fatal(err)
	}
	if f.deleted {
		t.Error("expected no delete when the desired child did not change")
	}
	if f.createCount != 0 {
		t.Errorf("expected no create dry-run request, got %d", f.createCount)
	}
	if f.patchCount-patchesBefore != 1 || f.dryRunCount-dryRunsBefore != 1 {
		t.Errorf("expected only 1 dry-run patch and no apply, got %d patches and %d dry runs", f.patchCount-patchesBefore, f.dryRunCount-dryRunsBefore)
	}
	entry := lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired))
	if entry == nil || entry.resourcegeneration != 2 {
		t.Errorf("expected a cache entry with generation 2, got %+v", entry)
	}
}

// The hook changes an immutable field of the child. The cache entry has the
// old desired child. Apply must delete the child, so that the next sync
// creates it with the change.
func TestServerSideApply_whenRecreateAndDryRunIsInvalidAndDesiredChildChanged_deletesChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	old := newDesiredChild("child-recreate-invalid-changed", "old")
	observed := newObservedChild(parent, old, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }
	cleanupCacheEntry(t, f.client, old)
	if err := applyRecreate(t, f, parent, observed, old.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(old.GetName(), "field is immutable")
	}
	f.createErr = newAlreadyExists(old.GetName())

	err := applyRecreate(t, f, parent, observed, newDesiredChild("child-recreate-invalid-changed", "new"))

	if err != nil {
		t.Fatal(err)
	}
	if f.createCount != 1 {
		t.Errorf("expected 1 create dry-run request before the delete, got %d", f.createCount)
	}
	if !f.deleted {
		t.Error("expected a delete of the child for the recreate")
	}
}

// The update dry run returns Invalid because the desired child is not valid,
// for example a value is not in an enum. The create dry run also returns
// Invalid. Apply must keep the working child and return an error.
func TestServerSideApply_whenRecreateAndDryRunIsInvalidAndCreateDryRunIsInvalid_returnsErrorAndKeepsChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-both-invalid", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-both-invalid", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "unsupported value")
	}
	f.createErr = newInvalid(desired.GetName(), "unsupported value")
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired)

	if !apierrors.IsInvalid(errors.Unwrap(err)) {
		t.Errorf("expected a wrapped Invalid error, got %v", err)
	}
	if f.deleted {
		t.Error("expected no delete when the create dry-run is invalid")
	}
	if lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired)) != nil {
		t.Error("expected no cache entry when the create dry-run is invalid")
	}
}

// The old child uses the quota while it exists, so the create dry run exceeds
// a full ResourceQuota. The delete gives the quota back, so Apply must delete
// the child.
func TestServerSideApply_whenRecreateAndCreateDryRunExceedsQuota_deletesChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-quota", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-quota", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	f.createErr = apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(),
		errors.New("exceeded quota: test-quota, requested: count/test=1, used: count/test=1, limited: count/test=1"))
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired)

	if err != nil {
		t.Fatal(err)
	}
	if !f.deleted {
		t.Error("expected a delete of the child when the create dry-run exceeds a quota")
	}
}

// A Forbidden error that is not about a quota, for example from an admission
// webhook, must keep the child.
func TestServerSideApply_whenRecreateAndCreateDryRunIsForbidden_returnsErrorAndKeepsChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-forbidden", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-forbidden", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	f.createErr = apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(),
		errors.New("admission webhook denied the request"))
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired)

	if !apierrors.IsForbidden(errors.Unwrap(err)) {
		t.Errorf("expected a wrapped Forbidden error, got %v", err)
	}
	if f.deleted {
		t.Error("expected no delete when an admission webhook forbids the create")
	}
}

// A NotFound error from the delete can occur when the API server does not
// serve the API version of the child for a short time. Then the child still
// exists, so Apply must return the error. The work queue then tries again.
func TestServerSideApply_whenRecreateAndDeleteIsNotFound_returnsError(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-delete-not-found", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-delete-not-found", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	f.createErr = newAlreadyExists(desired.GetName())
	f.deleteErr = apierrors.NewNotFound(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName())
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired)

	if !apierrors.IsNotFound(errors.Unwrap(err)) {
		t.Errorf("expected a wrapped NotFound error, got %v", err)
	}
}

// An admission webhook can use the words "exceeded quota" in its own denial.
// This is not a ResourceQuota error, so Apply must keep the child.
func TestServerSideApply_whenRecreateAndWebhookDenialMentionsQuota_returnsErrorAndKeepsChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-webhook-quota", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-webhook-quota", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	f.createErr = &apierrors.StatusError{ErrStatus: metav1.Status{
		Status:  metav1.StatusFailure,
		Code:    http.StatusForbidden,
		Reason:  metav1.StatusReasonForbidden,
		Message: `admission webhook "policy.example.com" denied the request: pods "child" is forbidden: exceeded quota: team-quota`,
	}}
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired)

	if !apierrors.IsForbidden(errors.Unwrap(err)) {
		t.Errorf("expected a wrapped Forbidden error, got %v", err)
	}
	if f.deleted {
		t.Error("expected no delete when a webhook denial mentions a quota")
	}
}

// The API server rejects the update dry-run with Forbidden. Metacontroller
// keeps the child, but the child does not have the desired child. Later the
// dry-run returns Invalid. The hook requested this change, so Apply must send
// the create dry-run and delete the child.
func TestServerSideApply_whenRecreateAndInvalidAfterForbidden_deletesChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-invalid-after-forbidden", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-invalid-after-forbidden", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), errors.New("denied"))
	}
	cleanupCacheEntry(t, f.client, desired)
	if err := applyRecreate(t, f, parent, observed, desired.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	if f.deleted {
		t.Fatal("expected no delete after a Forbidden dry-run")
	}
	changed := observed.DeepCopy()
	changed.SetGeneration(2)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "field is immutable")
	}
	f.createErr = newAlreadyExists(desired.GetName())

	err := applyRecreate(t, f, parent, changed, desired.DeepCopy())

	if err != nil {
		t.Fatal(err)
	}
	if f.createCount != 1 {
		t.Errorf("expected 1 create dry-run request, got %d", f.createCount)
	}
	if !f.deleted {
		t.Error("expected a delete, because the child never had the desired child")
	}
}

// The OnDelete method stores a cache entry without an apply. Later the method
// changes to Recreate, and the dry-run returns Invalid. Apply must send the
// create dry-run and delete the child.
func TestServerSideApply_whenRecreateAndInvalidAfterOnDelete_deletesChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-invalid-after-on-delete", "new")
	observed := newObservedChild(parent, newDesiredChild("child-recreate-invalid-after-on-delete", "old"), 1)
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateOnDeleteStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	changed := observed.DeepCopy()
	changed.SetGeneration(2)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "field is immutable")
	}
	f.createErr = newAlreadyExists(desired.GetName())

	err = applyRecreate(t, f, parent, changed, desired.DeepCopy())

	if err != nil {
		t.Fatal(err)
	}
	if !f.deleted {
		t.Error("expected a delete, because the OnDelete method did not apply the desired child")
	}
}

// Metacontroller applied the desired child. Then a temporary Forbidden
// dry-run keeps the child. The child still has the desired child. A later
// Invalid dry-run, for example from a mutating webhook, must keep the child.
func TestServerSideApply_whenRecreateAndInvalidAfterAppliedAndForbidden_keepsChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-applied-forbidden-invalid", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }
	cleanupCacheEntry(t, f.client, desired)
	if err := applyRecreate(t, f, parent, observed, desired.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	forbidden := observed.DeepCopy()
	forbidden.SetGeneration(2)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), errors.New("denied"))
	}
	if err := applyRecreate(t, f, parent, forbidden, desired.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	changed := observed.DeepCopy()
	changed.SetGeneration(3)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "field is immutable")
	}
	f.createErr = newAlreadyExists(desired.GetName())

	err := applyRecreate(t, f, parent, changed, desired.DeepCopy())

	if err != nil {
		t.Fatal(err)
	}
	if f.deleted {
		t.Error("expected no delete, because the child still has the desired child")
	}
	if f.createCount != 0 {
		t.Errorf("expected no create dry-run request, got %d", f.createCount)
	}
}

// Another client changes a label that the hook sets. The generation of the
// child does not change, but the API server moves the field to the
// managedFields entry of the other client. The second Apply must apply the
// desired child again. See issue 1393.
func TestServerSideApply_whenOwnedFieldTakenOver_appliesAgain(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-owned-fields", "value")
	desired.SetLabels(map[string]string{"app": "desired"})
	ownedFields := `{"f:metadata":{"f:labels":{"f:app":{}}},"f:spec":{"f:key":{}}}`
	applied := newObservedChild(parent, desired, 1)
	applied.SetManagedFields([]metav1.ManagedFieldsEntry{{
		Manager:   ssaTestOptions.FieldManager,
		Operation: metav1.ManagedFieldsOperationApply,
		FieldsV1:  metav1.NewFieldsV1(ownedFields),
	}})
	f.patchResult = func() (*unstructured.Unstructured, error) { return applied.DeepCopy(), nil }
	f.createResult = func(*unstructured.Unstructured) *unstructured.Unstructured { return applied.DeepCopy() }
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	apply := func(observed *unstructured.Unstructured) {
		t.Helper()
		if err := applier.Apply(context.Background(), &ApplyOperation{
			updateStrategy: childUpdateInPlaceStrategy{},
			parent:         parent,
			observed:       observed,
			desired:        desired.DeepCopy(),
		}); err != nil {
			t.Fatal(err)
		}
	}

	apply(nil)
	if f.createCount != 1 || f.patchCount != 0 {
		t.Fatalf("expected 1 create request and no patch for the create, got %d creates and %d patches", f.createCount, f.patchCount)
	}
	apply(applied.DeepCopy())
	if f.patchCount != 0 {
		t.Fatalf("expected no apply patch for an unchanged child, got %d patches", f.patchCount)
	}

	changed := applied.DeepCopy()
	changed.SetLabels(map[string]string{"app": "other"})
	changed.SetResourceVersion("11")
	changed.SetManagedFields([]metav1.ManagedFieldsEntry{
		{
			Manager:   ssaTestOptions.FieldManager,
			Operation: metav1.ManagedFieldsOperationApply,
			FieldsV1:  metav1.NewFieldsV1(`{"f:spec":{"f:key":{}}}`),
		},
		{
			Manager:   "kubectl",
			Operation: metav1.ManagedFieldsOperationUpdate,
			FieldsV1:  metav1.NewFieldsV1(`{"f:metadata":{"f:labels":{"f:app":{}}}}`),
		},
	})
	apply(changed)

	if f.patchCount != 1 {
		t.Errorf("expected an apply patch after another client took over an owned field, got %d patches", f.patchCount)
	}
}

// The update dry run does not change the values of the child. Another field
// manager owns a label that already has the desired value. Apply must keep the
// child and apply the desired child in place, so that Metacontroller owns the
// label. The cache entry must come from the result of this apply. See issue
// 1393.
func TestServerSideApply_whenRecreateAndDryRunIsEqual_appliesInPlaceAndStoresCacheEntry(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-equal-apply", "value")
	desired.SetLabels(map[string]string{"app": "desired"})
	observed := newObservedChild(parent, desired, 1)
	observed.SetManagedFields([]metav1.ManagedFieldsEntry{
		{
			Manager:   ssaTestOptions.FieldManager,
			Operation: metav1.ManagedFieldsOperationApply,
			FieldsV1:  metav1.NewFieldsV1(`{"f:spec":{"f:key":{}}}`),
		},
		{
			Manager:   "kubectl",
			Operation: metav1.ManagedFieldsOperationUpdate,
			FieldsV1:  metav1.NewFieldsV1(`{"f:metadata":{"f:labels":{"f:app":{}}}}`),
		},
	})
	patched := observed.DeepCopy()
	patched.SetResourceVersion("11")
	patched.SetManagedFields([]metav1.ManagedFieldsEntry{{
		Manager:   ssaTestOptions.FieldManager,
		Operation: metav1.ManagedFieldsOperationApply,
		FieldsV1:  metav1.NewFieldsV1(`{"f:metadata":{"f:labels":{"f:app":{}}},"f:spec":{"f:key":{}}}`),
	}})
	dryRunResult := observed.DeepCopy()
	dryRunResult.SetManagedFields(patched.GetManagedFields())
	var realPatch []byte
	f.patchResult = func() (*unstructured.Unstructured, error) {
		if f.patchCount > f.dryRunCount {
			realPatch = f.lastPatch
			return patched.DeepCopy(), nil
		}
		return dryRunResult.DeepCopy(), nil
	}
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired.DeepCopy())

	if err != nil {
		t.Fatal(err)
	}
	if f.dryRunCount != 1 || f.patchCount != 2 {
		t.Errorf("expected 1 dry-run patch and 1 apply patch, got %d patches and %d dry runs", f.patchCount, f.dryRunCount)
	}
	if f.deleted || f.createCount != 0 {
		t.Errorf("expected no delete and no create dry run, got deleted=%v creates=%d", f.deleted, f.createCount)
	}
	sent := &unstructured.Unstructured{}
	if err := sent.UnmarshalJSON(realPatch); err != nil {
		t.Fatal(err)
	}
	if sent.GetResourceVersion() != observed.GetResourceVersion() {
		t.Errorf("expected resourceVersion %q as a precondition in the apply, got %q", observed.GetResourceVersion(), sent.GetResourceVersion())
	}
	entry := lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired))
	if entry == nil {
		t.Fatal("expected a cache entry")
	}
	if entry.resourceversion != "11" || entry.ownedFieldsHash != ownedFieldsHash(patched, ssaTestOptions.FieldManager) {
		t.Errorf("expected a cache entry from the apply result, got %+v", entry)
	}
	if !entry.applied {
		t.Error("expected an entry that records the apply")
	}
}

// The update dry run does not change the child. Then another client changes
// the child before the apply in place. Apply must return the Conflict error and
// must not store a cache entry, so that the work queue tries the sync again.
func TestServerSideApply_whenRecreateAndApplyInPlaceConflicts_returnsErrorAndStoresNoCacheEntry(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-equal-conflict", "value")
	observed := newObservedChild(parent, desired, 1)
	dryRunResult := withOwnedFields(observed.DeepCopy(), `{"f:spec":{"f:key":{}}}`)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		if f.patchCount > f.dryRunCount {
			return nil, apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), errors.New("object changed"))
		}
		return dryRunResult.DeepCopy(), nil
	}
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired.DeepCopy())

	if !apierrors.IsConflict(err) {
		t.Errorf("expected a Conflict error, got %v", err)
	}
	if f.deleted {
		t.Error("expected no delete")
	}
	if entry := lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired)); entry != nil {
		t.Errorf("expected no cache entry, got %+v", entry)
	}
}

// The update dry run does not change the child, and Metacontroller already
// owns all fields of the desired child. Apply must keep the child without a
// real apply and store a cache entry. Else each sync of a child without a
// generation sends an apply.
func TestServerSideApply_whenRecreateAndDryRunIsEqualWithSameOwnership_keepsChildWithoutApply(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-recreate-equal-owned", "value")
	desired.SetLabels(map[string]string{"app": "desired"})
	observed := withOwnedFields(newObservedChild(parent, desired, 1), `{"f:metadata":{"f:labels":{"f:app":{}}},"f:spec":{"f:key":{}}}`)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }
	cleanupCacheEntry(t, f.client, desired)

	err := applyRecreate(t, f, parent, observed, desired.DeepCopy())

	if err != nil {
		t.Fatal(err)
	}
	if f.patchCount != 1 || f.dryRunCount != 1 {
		t.Errorf("expected only 1 dry-run patch, got %d patches and %d dry runs", f.patchCount, f.dryRunCount)
	}
	if f.deleted || f.createCount != 0 {
		t.Errorf("expected no delete and no create dry run, got deleted=%v creates=%d", f.deleted, f.createCount)
	}
	entry := lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired))
	if entry == nil || !entry.liveMatch || !entry.applied {
		t.Errorf("expected a cache entry with liveMatch and applied, got %+v", entry)
	}
}

// Admission allows the dry run, but rejects the real apply in place. A
// ValidatingAdmissionPolicy rejects with Invalid by default. The values of
// the child already match the desired child. Apply must keep the child,
// return no error, and store a cache entry. The next Apply with the same
// child must send no request.
func TestServerSideApply_whenRecreateAndApplyInPlaceIsRejectedByAdmission_keepsChildAndStoresCacheEntry(t *testing.T) {
	gr := schema.GroupResource{Group: TestGroup, Resource: TestResource}
	tests := []struct {
		name      string
		childName string
		rejection error
	}{
		{name: "Forbidden", childName: "child-recreate-equal-forbidden", rejection: apierrors.NewForbidden(gr, "child-recreate-equal-forbidden", errors.New("denied"))},
		{name: "BadRequest", childName: "child-recreate-equal-bad-request", rejection: apierrors.NewBadRequest("denied")},
		{name: "Invalid", childName: "child-recreate-equal-invalid", rejection: newInvalid("child-recreate-equal-invalid", "denied by policy")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newSSATestFixture(t)
			parent := newTestParent()
			desired := newDesiredChild(tt.childName, "value")
			observed := newObservedChild(parent, desired, 1)
			dryRunResult := withOwnedFields(observed.DeepCopy(), `{"f:spec":{"f:key":{}}}`)
			f.patchResult = func() (*unstructured.Unstructured, error) {
				if f.patchCount > f.dryRunCount {
					return nil, tt.rejection
				}
				return dryRunResult.DeepCopy(), nil
			}
			cleanupCacheEntry(t, f.client, desired)

			err := applyRecreate(t, f, parent, observed, desired.DeepCopy())
			patchesAfterFirstApply := f.patchCount
			errAgain := applyRecreate(t, f, parent, observed, desired.DeepCopy())

			if err != nil || errAgain != nil {
				t.Fatalf("expected no error, got %v and %v", err, errAgain)
			}
			if patchesAfterFirstApply != 2 || f.dryRunCount != 1 {
				t.Errorf("expected 1 dry-run patch and 1 apply patch in the first Apply, got %d patches and %d dry runs", patchesAfterFirstApply, f.dryRunCount)
			}
			if f.patchCount != patchesAfterFirstApply {
				t.Errorf("expected no request in the second Apply, got %d", f.patchCount-patchesAfterFirstApply)
			}
			if f.deleted || f.createCount != 0 {
				t.Errorf("expected no delete and no create dry run, got deleted=%v creates=%d", f.deleted, f.createCount)
			}
			entry := lastUpdatedCache.Get(lastUpdateCacheKey(f.client, desired))
			if entry == nil || !entry.liveMatch || entry.resourceversion != observed.GetResourceVersion() {
				t.Errorf("expected a cache entry from the observed child, got %+v", entry)
			}
		})
	}
}
