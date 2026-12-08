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

	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/utils/ptr"
)

func TestSkipParentUpdate_whenOnlyStatusChanged_returnsTrue(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	_ = unstructured.SetNestedField(cur.Object, int64(2), "status", "currentReplicas")

	assert.True(t, SkipParentUpdate(old, cur))
}

func TestSkipParentUpdate_whenSamePointer_returnsFalse(t *testing.T) {
	old := newFilterTestChild()

	assert.False(t, SkipParentUpdate(old, old))
}

func TestSkipParentUpdate_whenNotUnstructured_returnsFalse(t *testing.T) {
	assert.False(t, SkipParentUpdate("old", newFilterTestChild()))
	assert.False(t, SkipParentUpdate(newFilterTestChild(), "cur"))
}

func TestSkipParentUpdate_whenMetadataChanged_returnsFalse(t *testing.T) {
	tests := map[string]func(cur *unstructured.Unstructured){
		"generation":  func(cur *unstructured.Unstructured) { cur.SetGeneration(2) },
		"labels":      func(cur *unstructured.Unstructured) { cur.SetLabels(map[string]string{"app": "other"}) },
		"annotations": func(cur *unstructured.Unstructured) { cur.SetAnnotations(map[string]string{"note": "b"}) },
		"owner references": func(cur *unstructured.Unstructured) {
			cur.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: "owner", UID: "1", Controller: ptr.To(true)}})
		},
		"deletion timestamp": func(cur *unstructured.Unstructured) {
			now := metav1.Now()
			cur.SetDeletionTimestamp(&now)
		},
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			old := newFilterTestChild()
			cur := nextVersion(old)
			change(cur)

			assert.False(t, SkipParentUpdate(old, cur))
		})
	}
}
