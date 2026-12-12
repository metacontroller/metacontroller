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
