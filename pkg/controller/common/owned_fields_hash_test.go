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
