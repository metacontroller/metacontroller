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
	"testing"

	dynamicapply "metacontroller/pkg/dynamic/apply"
	. "metacontroller/pkg/internal/testutils/common"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
)

// The informer can show an old child, while another object with the same
// name exists. The server-side apply patch must contain the UID of the
// observed child, so that the API server rejects the patch for the other
// object. The UID must not change the hash in the cache entry.
func TestServerSideApply_whenInPlace_sendsUIDOfObservedChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-uid-precondition", "new")
	observed := newObservedChild(parent, newDesiredChild(desired.GetName(), "old"), 1)
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	cleanupCacheEntry(t, f.client, desired)

	err := applyInPlace(t, f, parent, observed, desired.DeepCopy())

	if err != nil {
		t.Fatal(err)
	}
	if len(f.patches) != 1 || f.patchTypes[0] != types.ApplyPatchType {
		t.Fatalf("expected 1 server-side apply patch, got %v", f.patchTypes)
	}
	if got := patchUID(t, f.patches[0]); got != string(observed.GetUID()) {
		t.Errorf("expected the UID %q of the observed child in the patch, got %q", observed.GetUID(), got)
	}
	owned := desired.DeepCopy()
	addControllerRef(parent, owned)
	_, _, wantHash, err := ssaApplyData(owned)
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired))
	if !ok || entry.hash != wantHash {
		t.Errorf("expected a cache entry with the hash of the desired child without the UID, got %+v", entry)
	}
}

// The JSON patch that removes the last-applied annotation must first test
// the UID of the observed child. Then the server-side apply patch follows.
func TestServerSideApply_whenInPlaceRemovesLastApplied_testsUIDOfObservedChild(t *testing.T) {
	f := newSSATestFixture(t)
	parent := newTestParent()
	desired := newDesiredChild("child-uid-last-applied", "new")
	observed := newObservedChild(parent, newDesiredChild(desired.GetName(), "old"), 1)
	observed.SetAnnotations(map[string]string{dynamicapply.LastAppliedAnnotation: "{}"})
	f.patchResult = func() (*unstructured.Unstructured, error) { return newObservedChild(parent, desired, 2), nil }
	cleanupCacheEntry(t, f.client, desired)

	err := applyInPlace(t, f, parent, observed, desired.DeepCopy())

	if err != nil {
		t.Fatal(err)
	}
	if len(f.patches) != 2 || f.patchTypes[0] != types.JSONPatchType || f.patchTypes[1] != types.ApplyPatchType {
		t.Fatalf("expected a JSON patch and a server-side apply patch, got %v", f.patchTypes)
	}
	var operations []map[string]interface{}
	if err := json.Unmarshal(f.patches[0], &operations); err != nil {
		t.Fatal(err)
	}
	if len(operations) != 2 || operations[0]["op"] != "test" || operations[0]["path"] != "/metadata/uid" || operations[0]["value"] != string(observed.GetUID()) {
		t.Errorf("expected a test of the UID before the remove operation, got %v", operations)
	}
	if len(operations) == 2 && operations[1]["op"] != "remove" {
		t.Errorf("expected a remove operation after the test, got %v", operations[1])
	}
	if got := patchUID(t, f.patches[1]); got != string(observed.GetUID()) {
		t.Errorf("expected the UID %q of the observed child in the server-side apply patch, got %q", observed.GetUID(), got)
	}
}

// The API server rejects the patch with the UID of the observed child. It
// returns Conflict if the child was deleted, and Invalid if a different
// object has the name. Apply must ignore Conflict, because the delete event
// starts the next sync. It must return Invalid, so that the work queue tries
// again. It must not store a cache entry.
func TestServerSideApply_whenUIDPreconditionFails_handlesError(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr bool
	}{
		{name: "child was deleted", err: apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, "child", errors.New("uid mismatch"))},
		{name: "different object has the name", err: apierrors.NewInvalid(schema.GroupKind{Kind: "TestKind"}, "child", nil), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newSSATestFixture(t)
			parent := newTestParent()
			desired := newDesiredChild("child-uid-error", "new")
			observed := newObservedChild(parent, newDesiredChild(desired.GetName(), "old"), 1)
			f.patchResult = func() (*unstructured.Unstructured, error) { return nil, tt.err }
			cleanupCacheEntry(t, f.client, desired)

			err := applyInPlace(t, f, parent, observed, desired.DeepCopy())

			if (err != nil) != tt.wantErr {
				t.Errorf("expected error %v, got %v", tt.wantErr, err)
			}
			if _, ok := lastUpdatedCache.Load(lastUpdateCacheKey(f.client, desired)); ok {
				t.Error("expected no cache entry")
			}
		})
	}
}

func applyInPlace(t *testing.T, f *ssaTestFixture, parent, observed, desired *unstructured.Unstructured) error {
	t.Helper()
	applier, err := NewApplier(f.client, ssaTestOptions)
	if err != nil {
		t.Fatal(err)
	}
	return applier.Apply(context.Background(), &ApplyOperation{
		updateStrategy: childUpdateInPlaceStrategy{},
		parent:         parent,
		observed:       observed,
		desired:        desired,
	})
}

func patchUID(t *testing.T, patch []byte) string {
	t.Helper()
	var obj unstructured.Unstructured
	if err := json.Unmarshal(patch, &obj.Object); err != nil {
		t.Fatal(err)
	}
	return string(obj.GetUID())
}
