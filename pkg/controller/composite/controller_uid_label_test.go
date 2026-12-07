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
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestDesiredChildLabels_whenAddUIDIsFalse_doesNotChangeChild(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	parent.SetUID("parent-uid")
	child := newRollingTestObject("example.com/v1", "Child", "ns", "child")
	child.SetLabels(map[string]string{"app": "test"})

	got, err := desiredChildLabels(parent, child, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := map[string]string{"app": "test"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected labels %v, got %v", want, got)
	}
	if !reflect.DeepEqual(child.GetLabels(), want) {
		t.Errorf("expected child labels %v, got %v", want, child.GetLabels())
	}
}

func TestDesiredChildLabels_whenChildHasNoLabels_addsParentUID(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	parent.SetUID("parent-uid")
	child := newRollingTestObject("example.com/v1", "Child", "ns", "child")

	got, err := desiredChildLabels(parent, child, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := map[string]string{controllerUIDLabel: "parent-uid"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected labels %v, got %v", want, got)
	}
	if !reflect.DeepEqual(child.GetLabels(), want) {
		t.Errorf("expected child labels %v, got %v", want, child.GetLabels())
	}
}

func TestDesiredChildLabels_whenLabelsAreNotValid_returnsError(t *testing.T) {
	parent := newRollingTestObject("example.com/v1", "Parent", "ns", "parent")
	child := newRollingTestObject("example.com/v1", "Child", "ns", "child")
	if err := unstructured.SetNestedField(child.Object, "not-a-map", "metadata", "labels"); err != nil {
		t.Fatalf("can't set labels: %v", err)
	}

	if _, err := desiredChildLabels(parent, child, true); err == nil {
		t.Fatal("expected an error, got nil")
	}
	if got, _, _ := unstructured.NestedString(child.Object, "metadata", "labels"); got != "not-a-map" {
		t.Errorf("expected labels to stay %q, got %q", "not-a-map", got)
	}
}
