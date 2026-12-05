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
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/record"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	commonv2 "metacontroller/pkg/controller/common/api/v2"
	dynamicdiscovery "metacontroller/pkg/dynamic/discovery"
)

const testChildAPIVersion = "example.com/v1"

// testKindLookup knows the namespaced kind Child (resource children) and the
// cluster-scoped kind Global (resource globals), in testChildAPIVersion only.
func testKindLookup(apiVersion, kind string) (*dynamicdiscovery.APIResource, error) {
	if apiVersion != testChildAPIVersion {
		return nil, fmt.Errorf("unknown apiVersion %s", apiVersion)
	}
	switch kind {
	case "Child":
		return &dynamicdiscovery.APIResource{APIResource: metav1.APIResource{Name: "children", Namespaced: true, Kind: kind}, APIVersion: apiVersion}, nil
	case "Global":
		return &dynamicdiscovery.APIResource{APIResource: metav1.APIResource{Name: "globals", Namespaced: false, Kind: kind}, APIVersion: apiVersion}, nil
	default:
		return nil, fmt.Errorf("unknown kind %s", kind)
	}
}

func newTestObject(apiVersion, kind, namespace, name string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion(apiVersion)
	obj.SetKind(kind)
	obj.SetNamespace(namespace)
	obj.SetName(name)
	return obj
}

var testDeclaredRules = []v1alpha1.ResourceRule{
	{APIVersion: testChildAPIVersion, Resource: "children"},
	{APIVersion: testChildAPIVersion, Resource: "globals"},
}

func findInvalid(parent *unstructured.Unstructured, children ...*unstructured.Unstructured) []InvalidChild {
	desired := commonv2.MakeUniformObjectMap(parent, children)
	return FindInvalidChildren(testKindLookup, parent, testDeclaredRules, desired)
}

func TestFindInvalidChildren_whenChildIsInParentNamespace_returnsNothing(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	child := newTestObject(testChildAPIVersion, "Child", "ns", "c")

	invalid := findInvalid(parent, child)

	assert.Empty(t, invalid)
}

func TestFindInvalidChildren_whenChildIsInOtherNamespace_returnsChild(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	child := newTestObject(testChildAPIVersion, "Child", "other", "c")

	invalid := findInvalid(parent, child)

	require.Len(t, invalid, 1)
	assert.Equal(t, child, invalid[0].Child)
	assert.Contains(t, invalid[0].Reason, "is not the parent namespace")
}

func TestFindInvalidChildren_whenNamespacedParentHasClusterScopedChild_returnsChild(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	child := newTestObject(testChildAPIVersion, "Global", "ns", "g")

	invalid := findInvalid(parent, child)

	require.Len(t, invalid, 1)
	assert.Contains(t, invalid[0].Reason, "cannot have a cluster-scoped child")
}

func TestFindInvalidChildren_whenClusterScopedParentHasChildInAnyNamespace_returnsNothing(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "", "p")
	children := []*unstructured.Unstructured{
		newTestObject(testChildAPIVersion, "Child", "a", "c"),
		newTestObject(testChildAPIVersion, "Child", "b", "c"),
		newTestObject(testChildAPIVersion, "Global", "", "g"),
	}

	invalid := findInvalid(parent, children...)

	assert.Empty(t, invalid)
}

func TestFindInvalidChildren_whenClusterScopedParentHasNamespacedChildWithoutNamespace_returnsChild(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "", "p")
	child := newTestObject(testChildAPIVersion, "Child", "", "c")

	invalid := findInvalid(parent, child)

	require.Len(t, invalid, 1)
	assert.Contains(t, invalid[0].Reason, "must have a namespace")
}

func TestFindInvalidChildren_whenResourceIsNotDeclared_returnsChild(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	child := newTestObject(testChildAPIVersion, "Child", "ns", "c")
	desired := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{child})
	declared := []v1alpha1.ResourceRule{{APIVersion: testChildAPIVersion, Resource: "globals"}}

	invalid := FindInvalidChildren(testKindLookup, parent, declared, desired)

	require.Len(t, invalid, 1)
	assert.Contains(t, invalid[0].Reason, "does not declare resource \"children\"")
}

func TestFindInvalidChildren_whenResourceIsDeclaredInOtherAPIVersion_returnsChild(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	child := newTestObject(testChildAPIVersion, "Child", "ns", "c")
	desired := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{child})
	declared := []v1alpha1.ResourceRule{{APIVersion: "example.com/v2", Resource: "children"}}

	invalid := FindInvalidChildren(testKindLookup, parent, declared, desired)

	require.Len(t, invalid, 1)
	assert.Contains(t, invalid[0].Reason, "in apiVersion \"example.com/v1\"")
}

func TestFindInvalidChildren_whenDiscoveryDoesNotKnowKind_skipsChild(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	child := newTestObject(testChildAPIVersion, "Unknown", "other", "u")

	invalid := findInvalid(parent, child)

	assert.Empty(t, invalid)
}

func TestFindInvalidChildren_whenDesiredIsNil_returnsNothing(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")

	invalid := FindInvalidChildren(testKindLookup, parent, testDeclaredRules, nil)

	assert.Empty(t, invalid)
}

func TestWarnInvalidChildren_whenControllerIsNil_recordsOneEventOnParent(t *testing.T) {
	recorder := record.NewFakeRecorder(10)
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	invalid := []InvalidChild{
		{Child: newTestObject(testChildAPIVersion, "Child", "other", "a"), Reason: "reason a"},
		{Child: newTestObject(testChildAPIVersion, "Child", "other", "b"), Reason: "reason b"},
	}

	WarnInvalidChildren(recorder, nil, parent, invalid)

	require.Len(t, recorder.Events, 1)
	event := <-recorder.Events
	assert.True(t, strings.HasPrefix(event, "Warning InvalidChild "), event)
	assert.Contains(t, event, "2 invalid children: example.com/v1 Child other/a (reason a); example.com/v1 Child other/b (reason b).")
	assert.Contains(t, event, InvalidChildFutureNote)
}

func TestWarnInvalidChildren_whenControllerIsSet_recordsEventWithParentOnController(t *testing.T) {
	recorder := record.NewFakeRecorder(10)
	controller := &v1alpha1.CompositeController{ObjectMeta: metav1.ObjectMeta{Name: "cc"}}
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	invalid := []InvalidChild{{Child: newTestObject(testChildAPIVersion, "Child", "other", "c"), Reason: "test reason"}}

	WarnInvalidChildren(recorder, controller, parent, invalid)

	require.Len(t, recorder.Events, 2)
	parentEvent := <-recorder.Events
	controllerEvent := <-recorder.Events
	assert.Contains(t, parentEvent, "1 invalid children: example.com/v1 Child other/c (test reason).")
	assert.True(t, strings.HasPrefix(controllerEvent, "Warning InvalidChild "), controllerEvent)
	assert.Contains(t, controllerEvent, "Parent example.com/v1 Parent ns/p: 1 invalid children: example.com/v1 Child other/c (test reason).")
	assert.Contains(t, controllerEvent, InvalidChildFutureNote)
}

func TestWarnInvalidChildren_whenManyChildrenAreInvalid_listsOnlyFirstChildren(t *testing.T) {
	recorder := record.NewFakeRecorder(10)
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	var invalid []InvalidChild
	for i := 0; i < maxListedInvalidChildren+3; i++ {
		invalid = append(invalid, InvalidChild{Child: newTestObject(testChildAPIVersion, "Child", "other", fmt.Sprintf("c%d", i)), Reason: "r"})
	}

	WarnInvalidChildren(recorder, nil, parent, invalid)

	require.Len(t, recorder.Events, 1)
	event := <-recorder.Events
	assert.Contains(t, event, fmt.Sprintf("%d invalid children: ", maxListedInvalidChildren+3))
	assert.Contains(t, event, fmt.Sprintf("other/c%d (r); and 3 more.", maxListedInvalidChildren-1))
	assert.NotContains(t, event, fmt.Sprintf("other/c%d ", maxListedInvalidChildren))
}

func TestWarnInvalidChildren_whenNoChildIsInvalid_recordsNoEvent(t *testing.T) {
	recorder := record.NewFakeRecorder(10)
	controller := &v1alpha1.CompositeController{ObjectMeta: metav1.ObjectMeta{Name: "cc"}}
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")

	WarnInvalidChildren(recorder, controller, parent, nil)

	assert.Empty(t, recorder.Events)
}

func TestFindInvalidChildren_whenClusterScopedChildHasNamespace_returnsChild(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "", "p")
	child := newTestObject(testChildAPIVersion, "Global", "ns", "g")

	invalid := findInvalid(parent, child)

	require.Len(t, invalid, 1)
	assert.Contains(t, invalid[0].Reason, "a cluster-scoped child cannot have a namespace")
}

func TestFindInvalidChildren_whenManyChildrenHaveOneKind_looksUpKindOneTime(t *testing.T) {
	parent := newTestObject("example.com/v1", "Parent", "ns", "p")
	children := []*unstructured.Unstructured{
		newTestObject(testChildAPIVersion, "Child", "ns", "a"),
		newTestObject(testChildAPIVersion, "Child", "ns", "b"),
		newTestObject(testChildAPIVersion, "Child", "other", "c"),
		newTestObject(testChildAPIVersion, "Unknown", "ns", "u1"),
		newTestObject(testChildAPIVersion, "Unknown", "ns", "u2"),
	}
	desired := commonv2.MakeUniformObjectMap(parent, children)
	calls := map[string]int{}
	countingLookup := func(apiVersion, kind string) (*dynamicdiscovery.APIResource, error) {
		calls[apiVersion+"/"+kind]++
		return testKindLookup(apiVersion, kind)
	}

	invalid := FindInvalidChildren(countingLookup, parent, testDeclaredRules, desired)

	assert.Equal(t, map[string]int{"example.com/v1/Child": 1, "example.com/v1/Unknown": 1}, calls)
	require.Len(t, invalid, 1)
	assert.Equal(t, "c", invalid[0].Child.GetName())
}
