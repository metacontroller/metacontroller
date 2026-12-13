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
	"testing"

	. "metacontroller/pkg/internal/testutils/common"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/utils/ptr"
)

func newOwnedAnnotationsChild(annotations map[string]string) *unstructured.Unstructured {
	obj := NewDefaultUnstructured()
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{{
		Manager:    "metacontroller",
		Operation:  metav1.ManagedFieldsOperationApply,
		FieldsType: "FieldsV1",
		FieldsV1:   metav1.NewFieldsV1(`{"f:metadata":{"f:annotations":{"f:a":{},"f:b":{}}}}`),
	}})
	obj.SetAnnotations(annotations)
	return obj
}

// Two owned annotations can contain the separators of an encoding without
// lengths. Then a different split of the same bytes gives the same data. The
// hash must be different for different values.
func TestOwnedFieldsHash_whenValuesContainSeparators_returnsDifferentHashes(t *testing.T) {
	prefixB := "\x00annotations\x00b\x00"
	first := newOwnedAnnotationsChild(map[string]string{"a": "X", "b": "T" + prefixB + "=Y"})
	second := newOwnedAnnotationsChild(map[string]string{"a": "X" + prefixB + "=T", "b": "Y"})

	if ownedFieldsHash(first, "metacontroller") == ownedFieldsHash(second, "metacontroller") {
		t.Error("expected different hashes for different annotation values")
	}
}

// The child has the resourceVersion of the cache entry, so it did not
// change. cacheEntryMatches must not compare the hash of the owned fields.
// The entry has a hash that does not match, to show this.
func TestCacheEntryMatches_whenResourceVersionIsSame_matchesWithoutOwnedFieldsHash(t *testing.T) {
	observed := newOwnedAnnotationsChild(map[string]string{"a": "X"})
	observed.SetUID("uid-same")
	observed.SetGeneration(2)
	observed.SetResourceVersion("rv-same")
	entry := &lastUpdate{
		hash:               1,
		resourcegeneration: 2,
		resourceversion:    "rv-same",
		uid:                "uid-same",
		ownedFieldsHash:    ownedFieldsHash(observed, "metacontroller") + 1,
	}

	if !cacheEntryMatches(entry, observed, 1, "metacontroller") {
		t.Error("expected a match for the same resourceVersion")
	}
	observed.SetResourceVersion("rv-new")
	if cacheEntryMatches(entry, observed, 1, "metacontroller") {
		t.Error("expected no match for a new resourceVersion and a different owned fields hash")
	}
}

// The child has a new resourceVersion, but the owned fields did not change.
// After the match, the entry has the new resourceVersion. Thus the next
// check of the same child uses the resourceVersion and does not calculate
// ownedFieldsHash again.
func TestLastUpdateCacheEntryMatches_whenOwnedFieldsHashMatches_storesResourceVersion(t *testing.T) {
	cache := NewLastUpdateCache()
	observed := newOwnedAnnotationsChild(map[string]string{"a": "X"})
	observed.SetUID("uid-refresh")
	observed.SetGeneration(2)
	observed.SetResourceVersion("rv-new")
	entry := &lastUpdate{hash: 1, resourcegeneration: 2, resourceversion: "rv-old", uid: "uid-refresh", liveMatch: true,
		ownedFieldsHash: ownedFieldsHash(observed, "metacontroller")}
	cache.Store("key", entry)

	if !cache.entryMatches("key", entry, observed, 1, "metacontroller") {
		t.Fatal("expected a match for the same owned fields")
	}

	stored, _ := cache.Load("key")
	if stored.resourceversion != "rv-new" {
		t.Errorf("expected the resourceVersion rv-new in the entry, got %q", stored.resourceversion)
	}
	if stored.ownedFieldsHash != entry.ownedFieldsHash || !stored.liveMatch || stored.hash != entry.hash {
		t.Errorf("expected the other fields of the entry to stay, got %+v", stored)
	}
	if entry.resourceversion != "rv-old" {
		t.Errorf("expected no change of the old entry, got %q", entry.resourceversion)
	}
}

// The owned fields changed. The entry does not match, and it stays as it is.
func TestLastUpdateCacheEntryMatches_whenOwnedFieldsHashIsDifferent_keepsEntry(t *testing.T) {
	cache := NewLastUpdateCache()
	observed := newOwnedAnnotationsChild(map[string]string{"a": "X"})
	observed.SetUID("uid-changed")
	observed.SetGeneration(2)
	observed.SetResourceVersion("rv-new")
	entry := &lastUpdate{hash: 1, resourcegeneration: 2, resourceversion: "rv-old", uid: "uid-changed",
		ownedFieldsHash: ownedFieldsHash(observed, "metacontroller") + 1}
	cache.Store("key", entry)

	if cache.entryMatches("key", entry, observed, 1, "metacontroller") {
		t.Fatal("expected no match for changed owned fields")
	}

	if stored, _ := cache.Load("key"); stored != entry {
		t.Errorf("expected the same entry, got %+v", stored)
	}
}

// Another sync stored a new entry after the load of the old entry. The match
// of the old entry must not replace the new entry.
func TestLastUpdateCacheEntryMatches_whenEntryChanged_keepsNewEntry(t *testing.T) {
	cache := NewLastUpdateCache()
	observed := newOwnedAnnotationsChild(map[string]string{"a": "X"})
	observed.SetUID("uid-race")
	observed.SetGeneration(2)
	observed.SetResourceVersion("rv-new")
	oldEntry := &lastUpdate{hash: 1, resourcegeneration: 2, resourceversion: "rv-old", uid: "uid-race",
		ownedFieldsHash: ownedFieldsHash(observed, "metacontroller")}
	newEntry := &lastUpdate{hash: 2, resourcegeneration: 3, resourceversion: "rv-newer", uid: "uid-race"}
	cache.Store("key", newEntry)

	if !cache.entryMatches("key", oldEntry, observed, 1, "metacontroller") {
		t.Fatal("expected a match of the old entry")
	}

	if stored, _ := cache.Load("key"); stored != newEntry {
		t.Errorf("expected the new entry to stay, got %+v", stored)
	}
	if oldEntry.resourceversion != "rv-old" {
		t.Errorf("expected no change of the old entry, got %q", oldEntry.resourceversion)
	}
}

const ownedFinalizerAndOwnerFieldsV1 = `{"f:metadata":{"f:finalizers":{".":{},"v:\"example.com/cleanup\"":{}},` +
	`"f:ownerReferences":{".":{},"k:{\"uid\":\"parent-uid\"}":{}}}}`

// newOwnedFinalizerChild returns a child with an owned finalizer and an owned
// owner reference. The generation and the managedFields are always the same.
func newOwnedFinalizerChild(finalizers []string, refs []metav1.OwnerReference) *unstructured.Unstructured {
	obj := NewDefaultUnstructured()
	obj.SetUID("child-uid")
	obj.SetGeneration(2)
	obj.SetResourceVersion("rv-1")
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{{
		Manager:    "metacontroller",
		Operation:  metav1.ManagedFieldsOperationApply,
		FieldsType: "FieldsV1",
		FieldsV1:   metav1.NewFieldsV1(ownedFinalizerAndOwnerFieldsV1),
	}})
	obj.SetFinalizers(finalizers)
	obj.SetOwnerReferences(refs)
	return obj
}

func ownedParentRef(blockOwnerDeletion bool) metav1.OwnerReference {
	return metav1.OwnerReference{
		APIVersion:         "example.com/v1",
		Kind:               "Parent",
		Name:               "parent",
		UID:                "parent-uid",
		Controller:         ptr.To(true),
		BlockOwnerDeletion: ptr.To(blockOwnerDeletion),
	}
}

var otherRef = metav1.OwnerReference{APIVersion: "v1", Kind: "ConfigMap", Name: "other", UID: "other-uid"}

// A mutating admission webhook removes a finalizer that Metacontroller owns.
// The generation and the managedFields do not change. The cache entry must
// not match.
func TestCacheEntryMatches_whenOwnedFinalizerRemoved_doesNotMatch(t *testing.T) {
	stored := newOwnedFinalizerChild([]string{"example.com/cleanup"}, []metav1.OwnerReference{ownedParentRef(true)})
	entry := &lastUpdate{hash: 1, resourcegeneration: 2, resourceversion: "rv-1", uid: "child-uid",
		ownedFieldsHash: ownedFieldsHash(stored, "metacontroller")}
	observed := newOwnedFinalizerChild(nil, []metav1.OwnerReference{ownedParentRef(true)})
	// A new resourceVersion stops the resourceVersion shortcut.
	observed.SetResourceVersion("rv-2")

	if ownedFieldsHash(observed, "metacontroller") == entry.ownedFieldsHash {
		t.Error("expected a different hash after the owned finalizer was removed")
	}
	if cacheEntryMatches(entry, observed, 1, "metacontroller") {
		t.Error("expected no match after the owned finalizer was removed")
	}
}

// A mutating admission webhook changes blockOwnerDeletion of the owner
// reference that Metacontroller owns. The hash must change.
func TestOwnedFieldsHash_whenOwnedOwnerReferenceChanged_returnsDifferentHash(t *testing.T) {
	before := newOwnedFinalizerChild([]string{"example.com/cleanup"}, []metav1.OwnerReference{ownedParentRef(true)})
	after := newOwnedFinalizerChild([]string{"example.com/cleanup"}, []metav1.OwnerReference{ownedParentRef(false)})
	noFlag := ownedParentRef(true)
	noFlag.BlockOwnerDeletion = nil
	withoutFlag := newOwnedFinalizerChild([]string{"example.com/cleanup"}, []metav1.OwnerReference{noFlag})
	removed := newOwnedFinalizerChild([]string{"example.com/cleanup"}, nil)

	hashes := map[uint64]string{}
	for name, obj := range map[string]*unstructured.Unstructured{"true": before, "false": after, "nil": withoutFlag, "removed": removed} {
		hash := ownedFieldsHash(obj, "metacontroller")
		if other, ok := hashes[hash]; ok {
			t.Errorf("expected different hashes for %s and %s", name, other)
		}
		hashes[hash] = name
	}
}

// Other finalizers and owner references, and the order of the lists, do not
// change the hash. Metacontroller does not own these entries.
func TestOwnedFieldsHash_whenUnrelatedEntriesOrOrderChange_returnsSameHash(t *testing.T) {
	base := ownedFieldsHash(newOwnedFinalizerChild([]string{"example.com/cleanup"}, []metav1.OwnerReference{ownedParentRef(true)}), "metacontroller")

	cases := map[string]*unstructured.Unstructured{
		"other finalizer added": newOwnedFinalizerChild([]string{"example.com/cleanup", "other.example.com/keep"},
			[]metav1.OwnerReference{ownedParentRef(true)}),
		"other owner reference added": newOwnedFinalizerChild([]string{"example.com/cleanup"},
			[]metav1.OwnerReference{ownedParentRef(true), otherRef}),
		"lists in a different order": newOwnedFinalizerChild([]string{"other.example.com/keep", "example.com/cleanup"},
			[]metav1.OwnerReference{otherRef, ownedParentRef(true)}),
	}
	for name, obj := range cases {
		if got := ownedFieldsHash(obj, "metacontroller"); got != base {
			t.Errorf("%s: expected the same hash", name)
		}
	}
}

// Two live owner references can have the same UID. The hash uses only the
// first one.
func TestOwnedFieldsHash_whenTwoOwnerReferencesHaveSameUID_usesFirst(t *testing.T) {
	finalizers := []string{"example.com/cleanup"}
	first, second := ownedParentRef(true), ownedParentRef(false)
	onlyFirst := ownedFieldsHash(newOwnedFinalizerChild(finalizers, []metav1.OwnerReference{first}), "metacontroller")
	onlySecond := ownedFieldsHash(newOwnedFinalizerChild(finalizers, []metav1.OwnerReference{second}), "metacontroller")
	if onlyFirst == onlySecond {
		t.Fatal("expected different hashes for the two owner references")
	}
	if got := ownedFieldsHash(newOwnedFinalizerChild(finalizers, []metav1.OwnerReference{first, second}), "metacontroller"); got != onlyFirst {
		t.Error("expected the hash of the first owner reference")
	}
	if got := ownedFieldsHash(newOwnedFinalizerChild(finalizers, []metav1.OwnerReference{second, first}), "metacontroller"); got != onlySecond {
		t.Error("expected the hash of the first owner reference, in the other order")
	}
}

// A key with JSON that is not valid does not stop the function. The function
// ignores this key.
func TestOwnedFieldsHash_whenKeyIsNotValidJSON_ignoresKey(t *testing.T) {
	obj := newOwnedFinalizerChild([]string{"example.com/cleanup"}, []metav1.OwnerReference{ownedParentRef(true)})
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{{
		Manager:   "metacontroller",
		Operation: metav1.ManagedFieldsOperationApply,
		FieldsV1:  metav1.NewFieldsV1(`{"f:metadata":{"f:finalizers":{"v:not-json":{}},"f:ownerReferences":{"k:{bad":{}}}}`),
	}})

	if ownedFieldsHash(obj, "metacontroller") == 0 {
		t.Error("expected a hash for an entry of the manager")
	}
	owned := ownedMetadataFields(obj.GetManagedFields()[0].FieldsV1.GetRawBytes())
	if len(owned.finalizers) != 0 || len(owned.ownerUIDs) != 0 {
		t.Errorf("expected no owned finalizers and owner references, got %+v", owned)
	}
}
