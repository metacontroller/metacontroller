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

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
)

func newFilterTestChild() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "autoscaling/v2",
		"kind":       "HorizontalPodAutoscaler",
		"metadata": map[string]interface{}{
			"name":            "child",
			"namespace":       "default",
			"generation":      int64(1),
			"resourceVersion": "1",
			"labels":          map[string]interface{}{"app": "test"},
			"annotations":     map[string]interface{}{"note": "a"},
			"managedFields": []interface{}{
				map[string]interface{}{"manager": "metacontroller", "operation": "Apply"},
			},
		},
		"spec":   map[string]interface{}{"maxReplicas": int64(3)},
		"status": map[string]interface{}{"currentReplicas": int64(1)},
	}}
}

func newFilterTestConfigMap() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]interface{}{
			"name":            "child",
			"namespace":       "default",
			"resourceVersion": "1",
		},
		"data": map[string]interface{}{"key": "a"},
	}}
}

// nextVersion returns a copy of obj with a new resourceVersion, as the API
// server gives for each write.
func nextVersion(obj *unstructured.Unstructured) *unstructured.Unstructured {
	cur := obj.DeepCopy()
	cur.SetResourceVersion("2")
	return cur
}

func TestOnlyStatusChanged_whenOnlyStatusChanged_returnsTrue(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	_ = unstructured.SetNestedField(cur.Object, int64(2), "status", "currentReplicas")

	result := OnlyStatusChanged(old, cur)

	assert.True(t, result)
}

func TestOnlyStatusChanged_whenOnlyResourceVersionAndManagedFieldsChanged_returnsTrue(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	cur.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "kube-controller-manager", Operation: "Update"}})

	result := OnlyStatusChanged(old, cur)

	assert.True(t, result)
}

func TestOnlyStatusChanged_whenStatusAddedToObjectWithoutStatus_returnsTrue(t *testing.T) {
	old := newFilterTestChild()
	unstructured.RemoveNestedField(old.Object, "status")
	cur := nextVersion(old)
	_ = unstructured.SetNestedField(cur.Object, int64(1), "status", "currentReplicas")

	result := OnlyStatusChanged(old, cur)

	assert.True(t, result)
}

func TestOnlyStatusChanged_whenStatusAndGenerationChanged_returnsFalse(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	_ = unstructured.SetNestedField(cur.Object, int64(2), "status", "currentReplicas")
	cur.SetGeneration(2)

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenSpecChanged_returnsFalse(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	_ = unstructured.SetNestedField(cur.Object, int64(5), "spec", "maxReplicas")

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenConfigMapDataChanged_returnsFalse(t *testing.T) {
	old := newFilterTestConfigMap()
	cur := nextVersion(old)
	_ = unstructured.SetNestedField(cur.Object, "b", "data", "key")

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenLabelsChanged_returnsFalse(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	cur.SetLabels(map[string]string{"app": "other"})

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenAnnotationsChanged_returnsFalse(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	cur.SetAnnotations(map[string]string{"note": "b"})

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenDeletionTimestampSet_returnsFalse(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	now := metav1.Now()
	cur.SetDeletionTimestamp(&now)

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenFinalizersChanged_returnsFalse(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	cur.SetFinalizers([]string{"example.com/finalizer"})

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenOwnerReferencesChanged_returnsFalse(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	cur.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "v1", Kind: "Parent", Name: "parent", UID: "uid"}})

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenTopLevelKeyAdded_returnsFalse(t *testing.T) {
	old := newFilterTestConfigMap()
	cur := nextVersion(old)
	cur.Object["binaryData"] = map[string]interface{}{"key": "YQ=="}

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenTopLevelKeyRemoved_returnsFalse(t *testing.T) {
	old := newFilterTestConfigMap()
	cur := nextVersion(old)
	delete(cur.Object, "data")

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenMetadataKeyRemoved_returnsFalse(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	cur.SetLabels(nil)

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenMetadataIsMissing_returnsFalse(t *testing.T) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	delete(cur.Object, "metadata")

	result := OnlyStatusChanged(old, cur)

	assert.False(t, result)
}

func TestOnlyStatusChanged_whenObjectIsNil_returnsFalse(t *testing.T) {
	old := newFilterTestChild()

	result := OnlyStatusChanged(old, nil)

	assert.False(t, result)
}

var filterTestGVR = schema.GroupVersionResource{Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"}

func newStatusChangeRule(apiVersion, resource string, ignore *bool) StatusChangeRule {
	return StatusChangeRule{
		Rule:                v1alpha1.ResourceRule{APIVersion: apiVersion, Resource: resource},
		IgnoreStatusChanges: ignore,
	}
}

func TestIgnoresStatusChanges_whenRuleSetsTrue_returnsTrue(t *testing.T) {
	rules := []StatusChangeRule{
		newStatusChangeRule("v1", "configmaps", nil),
		newStatusChangeRule("autoscaling/v2", "horizontalpodautoscalers", ptr.To(true)),
	}

	result := IgnoresStatusChanges(filterTestGVR, rules)

	assert.True(t, result)
}

func TestIgnoresStatusChanges_whenRuleDoesNotSetField_returnsFalse(t *testing.T) {
	rules := []StatusChangeRule{newStatusChangeRule("autoscaling/v2", "horizontalpodautoscalers", nil)}

	result := IgnoresStatusChanges(filterTestGVR, rules)

	assert.False(t, result)
}

func TestIgnoresStatusChanges_whenRuleSetsFalse_returnsFalse(t *testing.T) {
	rules := []StatusChangeRule{newStatusChangeRule("autoscaling/v2", "horizontalpodautoscalers", ptr.To(false))}

	result := IgnoresStatusChanges(filterTestGVR, rules)

	assert.False(t, result)
}

func TestIgnoresStatusChanges_whenOneOfTwoRulesForResourceDoesNotSetField_returnsFalse(t *testing.T) {
	rules := []StatusChangeRule{
		newStatusChangeRule("autoscaling/v2", "horizontalpodautoscalers", ptr.To(true)),
		newStatusChangeRule("autoscaling/v2", "horizontalpodautoscalers", nil),
	}

	result := IgnoresStatusChanges(filterTestGVR, rules)

	assert.False(t, result)
}

func TestIgnoresStatusChanges_whenOnlyOtherResourceSetsField_returnsFalse(t *testing.T) {
	rules := []StatusChangeRule{newStatusChangeRule("autoscaling/v1", "horizontalpodautoscalers", ptr.To(true))}

	result := IgnoresStatusChanges(filterTestGVR, rules)

	assert.False(t, result)
}

// recordChanges returns an onChange function and a pointer to the number of
// its calls.
func recordChanges() (func(obj interface{}), *int) {
	calls := 0
	return func(interface{}) { calls++ }, &calls
}

func noKnownParent(*unstructured.Unstructured) bool { return false }

// recordLogs returns a logger with the given verbosity and a pointer to the
// messages that it writes.
func recordLogs(verbosity int) (logr.Logger, *[]string) {
	messages := []string{}
	logger := funcr.New(func(prefix, args string) {
		messages = append(messages, args)
	}, funcr.Options{Verbosity: verbosity})
	return logger, &messages
}

func newStatusUpdate() (*unstructured.Unstructured, *unstructured.Unstructured) {
	old := newFilterTestChild()
	cur := nextVersion(old)
	_ = unstructured.SetNestedField(cur.Object, int64(2), "status", "currentReplicas")
	return old, cur
}

func TestNewChildUpdateHandler_whenIgnoreAndOnlyStatusChanged_doesNotCallOnChange(t *testing.T) {
	onChange, calls := recordChanges()
	handler := NewChildUpdateHandler(true, onChange, noKnownParent, logr.Discard())
	old, cur := newStatusUpdate()

	handler(old, cur)

	assert.Equal(t, 0, *calls)
}

func TestNewChildUpdateHandler_whenIgnoreAndSpecChanged_callsOnChange(t *testing.T) {
	onChange, calls := recordChanges()
	handler := NewChildUpdateHandler(true, onChange, noKnownParent, logr.Discard())
	old := newFilterTestChild()
	cur := nextVersion(old)
	_ = unstructured.SetNestedField(cur.Object, int64(5), "spec", "maxReplicas")

	handler(old, cur)

	assert.Equal(t, 1, *calls)
}

func TestNewChildUpdateHandler_whenNotIgnoreAndOnlyStatusChanged_callsOnChange(t *testing.T) {
	onChange, calls := recordChanges()
	handler := NewChildUpdateHandler(false, onChange, noKnownParent, logr.Discard())
	old, cur := newStatusUpdate()

	handler(old, cur)

	assert.Equal(t, 1, *calls)
}

func TestNewChildUpdateHandler_whenResourceVersionIsSame_doesNotCallOnChange(t *testing.T) {
	onChange, calls := recordChanges()
	handler := NewChildUpdateHandler(false, onChange, noKnownParent, logr.Discard())
	old := newFilterTestChild()

	handler(old, old.DeepCopy())

	assert.Equal(t, 0, *calls)
}

func TestNewChildUpdateHandler_whenObjectIsNotUnstructured_doesNotCallOnChange(t *testing.T) {
	onChange, calls := recordChanges()
	handler := NewChildUpdateHandler(false, onChange, noKnownParent, logr.Discard())

	handler("old", "cur")

	assert.Equal(t, 0, *calls)
}

func TestNewChildUpdateHandler_whenStatusChangeIgnoredAndParentKnown_logsMessage(t *testing.T) {
	onChange, _ := recordChanges()
	logger, messages := recordLogs(5)
	handler := NewChildUpdateHandler(true, onChange, func(*unstructured.Unstructured) bool { return true }, logger)
	old, cur := newStatusUpdate()

	handler(old, cur)

	require.Len(t, *messages, 1)
	assert.Contains(t, (*messages)[0], "Ignore a status change of a child")
}

func TestNewChildUpdateHandler_whenStatusChangeIgnoredAndParentNotKnown_doesNotLog(t *testing.T) {
	onChange, calls := recordChanges()
	logger, messages := recordLogs(5)
	handler := NewChildUpdateHandler(true, onChange, noKnownParent, logger)
	old, cur := newStatusUpdate()

	handler(old, cur)

	assert.Empty(t, *messages)
	assert.Equal(t, 0, *calls)
}

func TestNewChildUpdateHandler_whenLogLevelDisabled_doesNotCallHasKnownParent(t *testing.T) {
	onChange, _ := recordChanges()
	parentChecks := 0
	hasKnownParent := func(*unstructured.Unstructured) bool {
		parentChecks++
		return true
	}
	logger, messages := recordLogs(4)
	handler := NewChildUpdateHandler(true, onChange, hasKnownParent, logger)
	old, cur := newStatusUpdate()

	handler(old, cur)

	assert.Equal(t, 0, parentChecks)
	assert.Empty(t, *messages)
}
