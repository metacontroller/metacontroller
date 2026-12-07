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
	"testing"

	commonv1 "metacontroller/pkg/controller/common/api/v1"
	commonv2 "metacontroller/pkg/controller/common/api/v2"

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
