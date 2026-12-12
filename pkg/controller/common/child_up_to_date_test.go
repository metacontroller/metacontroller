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
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicapply "metacontroller/pkg/dynamic/apply"
	. "metacontroller/pkg/internal/testutils/common"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

type childUpdateRollingInPlaceStrategy struct{}

func (m childUpdateRollingInPlaceStrategy) GetMethod(string, string) v1alpha1.ChildUpdateMethod {
	return v1alpha1.ChildUpdateRollingInPlace
}

// This is the regression test for issue 1037. Before the fix, a rolling
// update under server-side apply never found an updated child, because the
// child has no last-applied annotation.
func TestChildIsUpToDate_whenSSAAppliedSameDesiredChild_returnsTrueWithoutDryRun(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-applied", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }
	cleanupCacheEntry(t, f.client, desired)

	// The child exists with an old desired state. Metacontroller applies the
	// new desired state. This fills lastUpdatedCache.
	old := newDesiredChild("child-applied", "old")
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	err = applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRollingInPlaceStrategy{},
		parent:         parent,
		observed:       newObservedChild(parent, old, 0),
		desired:        desired.DeepCopy(),
	})
	if err != nil {
		t.Fatal(err)
	}
	patchesAfterApply := f.patchCount

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)
	if err != nil {
		t.Fatal(err)
	}
	if !upToDate {
		t.Error("expected the child to be up to date")
	}
	if f.patchCount != patchesAfterApply {
		t.Errorf("expected no API request, got %d", f.patchCount-patchesAfterApply)
	}

	// The old check, a 3-way merge, finds a diff for the same child.
	updated, err := ApplyUpdate(observed, desired)
	if err != nil {
		t.Fatal(err)
	}
	if DeepEqual(observed, updated) {
		t.Error("expected the 3-way merge to find a diff under server-side apply")
	}
}

func TestChildIsUpToDate_whenSSACacheMissAndNoDryRun_returnsFalseWithoutRequest(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-no-dry-run", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }
	cleanupCacheEntry(t, f.client, desired)

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, false)
	if err != nil {
		t.Fatal(err)
	}
	if upToDate {
		t.Error("expected false when there is no cache entry and no dry-run")
	}
	if f.patchCount != 0 {
		t.Errorf("expected no API request, got %d", f.patchCount)
	}
}

func TestChildIsUpToDate_whenSSACacheMissAndDryRunIsEqual_returnsTrueWithoutCacheEntry(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-dry-run-equal", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }
	cleanupCacheEntry(t, f.client, desired)

	for i := 0; i < 2; i++ {
		upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)
		if err != nil {
			t.Fatal(err)
		}
		if !upToDate {
			t.Fatalf("call %d: expected the child to be up to date", i)
		}
	}
	if f.dryRunCount != 2 {
		t.Errorf("expected 2 dry-run requests, a dry-run must not fill the cache, got %d", f.dryRunCount)
	}
	if _, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired)); ok {
		t.Error("expected no cache entry after a dry-run")
	}
}

// A child that dynamic apply created has the last-applied annotation. The
// dry-run ignores the annotation and finds that the child matches. Apply must
// still send a live request. The request removes the annotation and takes
// ownership of the fields.
func TestServerSideApply_whenChildIsUpToDateByDryRun_sendsLivePatch(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-migrated", "value")
	observed := newObservedChild(parent, desired, 1)
	observed.SetAnnotations(map[string]string{dynamicapply.LastAppliedAnnotation: "{}"})
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }
	cleanupCacheEntry(t, f.client, desired)
	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)
	if err != nil {
		t.Fatal(err)
	}
	if !upToDate {
		t.Fatal("expected the child to be up to date after the dry-run")
	}
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}

	err = applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRollingInPlaceStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	})

	if err != nil {
		t.Fatal(err)
	}
	if livePatches := f.patchCount - f.dryRunCount; livePatches != 2 {
		t.Errorf("expected 2 live requests, one to remove the annotation and one to apply, got %d", livePatches)
	}
}

// A dry-run that changes the spec returns a new generation. This is not an
// error: it shows that the child is not up to date.
func TestChildIsUpToDate_whenSSADryRunChangesChild_returnsFalse(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-dry-run-diff", "new")
	observed := newObservedChild(parent, newDesiredChild("child-dry-run-diff", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	cleanupCacheEntry(t, f.client, desired)

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if upToDate {
		t.Error("expected the child to be not up to date")
	}
}

func TestChildIsUpToDate_whenSSADryRunConflicts_returnsError(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-dry-run-conflict", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), nil)
	}
	cleanupCacheEntry(t, f.client, desired)

	_, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)

	if !apierrors.IsConflict(err) {
		t.Errorf("expected a Conflict error, got %v", err)
	}
}

func TestChildIsUpToDate_whenDynamicApply_usesThreeWayMerge(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-dynamic", "value")
	created, err := ApplyUpdate(desired, desired)
	if err != nil {
		t.Fatal(err)
	}
	options := &ApplyOptions{Strategy: ApplyStrategyDynamicApply}

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, options, v1alpha1.ChildUpdateRollingInPlace, parent, created, desired, true)
	if err != nil {
		t.Fatal(err)
	}
	if !upToDate {
		t.Error("expected the child to be up to date")
	}

	upToDate, err = ChildIsUpToDate(context.Background(), f.client, options, v1alpha1.ChildUpdateRollingInPlace, parent, created, newDesiredChild("child-dynamic", "new"), true)
	if err != nil {
		t.Fatal(err)
	}
	if upToDate {
		t.Error("expected the child to be not up to date")
	}
	if f.patchCount != 0 {
		t.Errorf("expected no API request with dynamic apply, got %d", f.patchCount)
	}
}

// An OnDelete sync stores a cache entry without an apply. The rollout must
// not use that entry as a proof that the child is updated.
func TestChildIsUpToDate_whenSSACacheEntryIsFromOnDeleteSync_sendsDryRun(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-on-delete-entry", "new")
	observed := newObservedChild(parent, newDesiredChild("child-on-delete-entry", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	cleanupCacheEntry(t, f.client, desired)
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

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if upToDate {
		t.Error("expected the child to be not up to date")
	}
	if f.dryRunCount != 1 {
		t.Errorf("expected 1 dry-run request, got %d", f.dryRunCount)
	}
}

// An OnDelete sync stores a cache entry without an apply. Then the update method
// changes to a rolling method. The desired child and the observed child do
// not change. Apply must not use the OnDelete entry and must update the child.
func TestServerSideApply_whenMethodChangesFromOnDeleteToRollingInPlace_sendsLivePatch(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-method-change", "new")
	observed := newObservedChild(parent, newDesiredChild("child-method-change", "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	cleanupCacheEntry(t, f.client, desired)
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
		t.Fatalf("expected no request for OnDelete, got %d", f.patchCount)
	}

	err = applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRollingInPlaceStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	})

	if err != nil {
		t.Fatal(err)
	}
	if livePatches := f.patchCount - f.dryRunCount; livePatches != 1 {
		t.Errorf("expected 1 live request, got %d", livePatches)
	}
}

// Metacontroller applied the desired child (generation 1). Then another
// client changed the child (generation 2), and the API server rejected the
// update dry-run with Forbidden. The new cache entry keeps applied for the
// recreate rule of issue 1376. But the live child can be different from the
// desired child, so ChildIsUpToDate must send a dry-run.
func TestChildIsUpToDate_whenSSAEntryAfterForbiddenDryRun_sendsDryRun(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-forbidden-after-apply", "value")
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 1), nil }
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	strategy := childUpdateRollingRecreateStrategy{}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: strategy,
		parent:         parent,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	changed := newObservedChild(parent, newDesiredChild("child-forbidden-after-apply", "changed"), 2)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), errors.New("denied"))
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: strategy,
		parent:         parent,
		observed:       changed,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	if !desiredUnchangedSinceLastApply(lastUpdatedCache, lastUpdateCacheKey(f.client, desired), changed, mustSSAHash(t, parent, desired)) {
		t.Fatal("expected the entry to keep applied for the rule of issue 1376")
	}
	dryRunsBefore := f.dryRunCount
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 3), nil }

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingRecreate, parent, changed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if upToDate {
		t.Error("expected the changed child to be not up to date")
	}
	if got := f.dryRunCount - dryRunsBefore; got != 1 {
		t.Errorf("expected 1 dry-run request, got %d", got)
	}
}

// Metacontroller created the child with the OnDelete method (generation 1).
// Then another client changed the child (generation 2). The OnDelete sync
// does not apply. ChildIsUpToDate must not use the entry as a proof that the
// live child matches the desired child.
func TestChildIsUpToDate_whenSSAEntryFromOnDeleteSyncAfterApply_sendsDryRun(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-on-delete-after-apply", "value")
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 1), nil }
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateOnDeleteStrategy{},
		parent:         parent,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	changed := newObservedChild(parent, newDesiredChild("child-on-delete-after-apply", "changed"), 2)
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateOnDeleteStrategy{},
		parent:         parent,
		observed:       changed,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	dryRunsBefore := f.dryRunCount
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 3), nil }

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateOnDelete, parent, changed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if upToDate {
		t.Error("expected the changed child to be not up to date")
	}
	if got := f.dryRunCount - dryRunsBefore; got != 1 {
		t.Errorf("expected 1 dry-run request, got %d", got)
	}
}

// A Recreate sync kept the child after an equal dry-run and stored an entry.
// Then the update method changes to RollingInPlace. ChildIsUpToDate must not
// use the entry of the other method.
func TestChildIsUpToDate_whenSSAEntryHasOtherMethod_sendsDryRun(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-other-method", "value")
	observed := newObservedChild(parent, desired, 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }
	cleanupCacheEntry(t, f.client, desired)
	if err := applyRecreate(t, f, parent, observed, desired.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	dryRunsBefore := f.dryRunCount

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingInPlace, parent, observed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if !upToDate {
		t.Error("expected the child to be up to date after the dry-run")
	}
	if got := f.dryRunCount - dryRunsBefore; got != 1 {
		t.Errorf("expected 1 dry-run request, got %d", got)
	}
}

type childUpdateRollingRecreateStrategy struct{}

func (m childUpdateRollingRecreateStrategy) GetMethod(string, string) v1alpha1.ChildUpdateMethod {
	return v1alpha1.ChildUpdateRollingRecreate
}

// mustSSAHash returns the hash that ServerSideApply.Apply stores for desired.
func mustSSAHash(t *testing.T, parent, desired *unstructured.Unstructured) uint64 {
	t.Helper()
	owned := desired.DeepCopy()
	addControllerRef(parent, owned)
	_, _, hash, err := ssaApplyData(owned)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

// Metacontroller applied the desired child. Then another client changed an
// immutable field, so the dry-run returns Invalid. Apply keeps such a child
// for the Recreate methods (issue 1376). The rollout check must also count it
// as updated. Else the rollout waits for a child that Apply does not change.
func TestChildIsUpToDate_whenSSADryRunIsInvalidAndDesiredUnchanged_returnsTrue(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-invalid-unchanged", "value")
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 1), nil }
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRollingRecreateStrategy{},
		parent:         parent,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	changed := newObservedChild(parent, newDesiredChild("child-invalid-unchanged", "changed"), 2)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "field is immutable")
	}

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingRecreate, parent, changed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if !upToDate {
		t.Error("expected the child to be up to date, because Apply keeps it")
	}
}

// The same Invalid dry-run with an in-place method is an error. Apply does
// not keep the child for an in-place method.
func TestChildIsUpToDate_whenSSADryRunIsInvalidAndMethodIsInPlace_returnsError(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-invalid-in-place", "value")
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 1), nil }
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRollingInPlaceStrategy{},
		parent:         parent,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	changed := newObservedChild(parent, newDesiredChild("child-invalid-in-place", "changed"), 2)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "field is immutable")
	}

	_, err = ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingInPlace, parent, changed, desired, true)

	if !apierrors.IsInvalid(err) {
		t.Errorf("expected an Invalid error, got %v", err)
	}
}

// Apply did not apply the desired child, because admission rejected the
// dry-run with Forbidden. The entry stops Apply. Then the admission policy
// changes, and the dry-run of the rollout check succeeds with a diff. The
// check makes the entry not match, so that Apply examines the child again.
func TestChildIsUpToDate_whenSSADryRunSucceedsAfterRejection_makesCacheEntryNotMatch(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-allowed-after-rejection", "new")
	observed := newObservedChild(parent, newDesiredChild("child-allowed-after-rejection", "old"), 1)
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), errors.New("denied"))
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateRollingRecreateStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	key := lastUpdateCacheKey(f.client, desired)
	if _, ok := lastUpdatedCache.Load(key); !ok {
		t.Fatal("expected a cache entry after the rejected dry-run")
	}
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingRecreate, parent, observed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if upToDate {
		t.Error("expected the child to be not up to date")
	}
	entry, ok := lastUpdatedCache.Load(key)
	if ok && cacheEntryMatches(entry, observed, mustSSAHash(t, parent, desired), ssaTestOptions.FieldManager) {
		t.Error("expected no matching cache entry after the dry-run succeeded with a diff")
	}
}

// Admission rejected the dry-run with Forbidden, so Apply did not apply the
// desired child. Then the admission policy changes, and the dry-run of the
// rollout check is equal to the child. The dry-run also makes Metacontroller
// an owner of more fields. For a Recreate method, Apply must then apply the
// desired child in place, so that Metacontroller owns all its fields (issue
// 1393). Thus the check must make the entry not match, and the next Apply must
// send a real apply request.
func TestChildIsUpToDate_whenSSADryRunIsEqualAfterRejection_letsApplyApplyInPlace(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-equal-after-rejection", "value")
	observed := newObservedChild(parent, desired, 1)
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	strategy := childUpdateRollingRecreateStrategy{}
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), errors.New("denied"))
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: strategy,
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	key := lastUpdateCacheKey(f.client, desired)
	if entry, ok := lastUpdatedCache.Load(key); !ok || !cacheEntryMatches(entry, observed, mustSSAHash(t, parent, desired), ssaTestOptions.FieldManager) {
		t.Fatal("expected a matching cache entry after the rejected dry-run")
	}
	takesOwnership := withOwnedFields(observed.DeepCopy(), `{"f:spec":{"f:key":{}}}`)
	f.patchResult = func() (*unstructured.Unstructured, error) { return takesOwnership.DeepCopy(), nil }

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingRecreate, parent, observed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if !upToDate {
		t.Error("expected the child to be up to date after an equal dry-run")
	}
	if entry, ok := lastUpdatedCache.Load(key); ok && cacheEntryMatches(entry, observed, mustSSAHash(t, parent, desired), ssaTestOptions.FieldManager) {
		t.Fatal("expected no matching cache entry after an equal dry-run for a Recreate method")
	}
	patchesBefore, dryRunsBefore := f.patchCount, f.dryRunCount
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: strategy,
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	if got := (f.patchCount - patchesBefore) - (f.dryRunCount - dryRunsBefore); got != 1 {
		t.Errorf("expected 1 real apply request after the equal dry-run, got %d", got)
	}
}

// Admission rejected the dry-run with Forbidden, so Apply did not apply the
// desired child. Then the admission policy changes, and the dry-run of the
// rollout check is equal to the child. Metacontroller already owns all
// fields of the desired child, so an apply does not change the child. The
// check must keep the entry, and the next Apply must send no request.
func TestChildIsUpToDate_whenSSADryRunIsEqualWithSameOwnershipAfterRejection_keepsCacheEntry(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-equal-owned-after-rejection", "value")
	observed := newObservedChild(parent, desired, 1)
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	strategy := childUpdateRollingRecreateStrategy{}
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), errors.New("denied"))
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: strategy,
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	key := lastUpdateCacheKey(f.client, desired)
	if entry, ok := lastUpdatedCache.Load(key); !ok || !cacheEntryMatches(entry, observed, mustSSAHash(t, parent, desired), ssaTestOptions.FieldManager) {
		t.Fatal("expected a matching cache entry after the rejected dry-run")
	}
	f.patchResult = func() (*unstructured.Unstructured, error) { return observed.DeepCopy(), nil }

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingRecreate, parent, observed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if !upToDate {
		t.Error("expected the child to be up to date after an equal dry-run")
	}
	if entry, ok := lastUpdatedCache.Load(key); !ok || !cacheEntryMatches(entry, observed, mustSSAHash(t, parent, desired), ssaTestOptions.FieldManager) {
		t.Fatal("expected a matching cache entry after an equal dry-run without an ownership change")
	}
	patchesBefore, dryRunsBefore := f.patchCount, f.dryRunCount
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: strategy,
		parent:         parent,
		observed:       observed,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	if f.patchCount != patchesBefore || f.dryRunCount != dryRunsBefore {
		t.Errorf("expected no request after the equal dry-run, got %d patches", f.patchCount-patchesBefore)
	}
}

// Metacontroller applied the desired child. Then another client changed the
// child, and admission rejected the dry-run with Forbidden. The entry keeps
// applied. Then the dry-run of the rollout check succeeds with a diff. The
// check must keep applied, the UID, and the hash for the rule of issue 1376.
func TestChildIsUpToDate_whenSSADryRunSucceedsAfterRejection_keepsApplied(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-allowed-keeps-applied", "value")
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 1), nil }
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	strategy := childUpdateRollingRecreateStrategy{}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: strategy,
		parent:         parent,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	changed := newObservedChild(parent, newDesiredChild("child-allowed-keeps-applied", "changed"), 2)
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), errors.New("denied"))
	}
	if err := applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: strategy,
		parent:         parent,
		observed:       changed,
		desired:        desired.DeepCopy(),
	}); err != nil {
		t.Fatal(err)
	}
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 3), nil }

	upToDate, err := ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingRecreate, parent, changed, desired, true)

	if err != nil {
		t.Fatal(err)
	}
	if upToDate {
		t.Error("expected the changed child to be not up to date")
	}
	key := lastUpdateCacheKey(f.client, desired)
	hash := mustSSAHash(t, parent, desired)
	if entry, ok := lastUpdatedCache.Load(key); ok && cacheEntryMatches(entry, changed, hash, ssaTestOptions.FieldManager) {
		t.Error("expected no matching cache entry after the dry-run succeeded with a diff")
	}
	if !desiredUnchangedSinceLastApply(lastUpdatedCache, key, changed, hash) {
		t.Error("expected the entry to keep applied for the rule of issue 1376")
	}
}

// Admission rejected the dry-run with Forbidden, and Metacontroller never
// applied this desired child. Then the cause of the rejection goes away, and
// the dry-run returns Invalid, for example for an immutable field. Apply
// recreates such a child. The rollout check makes the entry not match, so
// that Apply examines the child again and sends a request.
func TestChildIsUpToDate_whenSSADryRunIsInvalidAfterRejection_makesCacheEntryNotMatch(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-invalid-after-rejection", "new")
	observed := newObservedChild(parent, newDesiredChild("child-invalid-after-rejection", "old"), 1)
	cleanupCacheEntry(t, f.client, desired)
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	op := func() *ApplyOperation {
		return &ApplyOperation{
			updateStrategy: childUpdateRollingRecreateStrategy{},
			parent:         parent,
			observed:       observed,
			desired:        desired.DeepCopy(),
		}
	}
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, desired.GetName(), errors.New("denied"))
	}
	if err := applier.Apply(context.Background(), op()); err != nil {
		t.Fatal(err)
	}
	f.patchResult = func() (*unstructured.Unstructured, error) {
		return nil, newInvalid(desired.GetName(), "field is immutable")
	}

	_, err = ChildIsUpToDate(context.Background(), f.client, ssaTestOptions, v1alpha1.ChildUpdateRollingRecreate, parent, observed, desired, true)

	if !apierrors.IsInvalid(err) {
		t.Fatalf("expected an Invalid error, got %v", err)
	}
	key := lastUpdateCacheKey(f.client, desired)
	if entry, ok := lastUpdatedCache.Load(key); ok && cacheEntryMatches(entry, observed, mustSSAHash(t, parent, desired), ssaTestOptions.FieldManager) {
		t.Error("expected no matching cache entry after the Invalid dry-run")
	}
	dryRunsBefore := f.dryRunCount
	_ = applier.Apply(context.Background(), op())
	if f.dryRunCount == dryRunsBefore {
		t.Error("expected Apply to send a dry-run request")
	}
}
