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
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	. "metacontroller/pkg/internal/testutils/common"
)

func newStatusChangeTestController(rules ...v1alpha1.CompositeControllerChildResourceRule) *parentController {
	return &parentController{cc: &v1alpha1.CompositeController{Spec: v1alpha1.CompositeControllerSpec{ChildResources: rules}}}
}

func TestIgnoresStatusChanges_whenRuleForResourceSetsTrue_returnsTrue(t *testing.T) {
	pc := newStatusChangeTestController(
		v1alpha1.CompositeControllerChildResourceRule{ResourceRule: v1alpha1.ResourceRule{APIVersion: "v1", Resource: "configmaps"}},
		v1alpha1.CompositeControllerChildResourceRule{ResourceRule: v1alpha1.ResourceRule{APIVersion: "autoscaling/v2", Resource: "horizontalpodautoscalers"}, IgnoreStatusChanges: ptr.To(true)},
	)

	result := pc.ignoresStatusChanges(schema.GroupVersionResource{Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"})

	assert.True(t, result)
}

func TestIgnoresStatusChanges_whenRuleForResourceDoesNotSetField_returnsFalse(t *testing.T) {
	pc := newStatusChangeTestController(
		v1alpha1.CompositeControllerChildResourceRule{ResourceRule: v1alpha1.ResourceRule{APIVersion: "v1", Resource: "configmaps"}},
		v1alpha1.CompositeControllerChildResourceRule{ResourceRule: v1alpha1.ResourceRule{APIVersion: "autoscaling/v2", Resource: "horizontalpodautoscalers"}, IgnoreStatusChanges: ptr.To(true)},
	)

	result := pc.ignoresStatusChanges(schema.GroupVersionResource{Version: "v1", Resource: "configmaps"})

	assert.False(t, result)
}

func newHPARuleWithStrategy(strategy *v1alpha1.CompositeControllerChildUpdateStrategy) v1alpha1.CompositeControllerChildResourceRule {
	return v1alpha1.CompositeControllerChildResourceRule{
		ResourceRule:        v1alpha1.ResourceRule{APIVersion: "autoscaling/v2", Resource: "horizontalpodautoscalers"},
		UpdateStrategy:      strategy,
		IgnoreStatusChanges: ptr.To(true),
	}
}

var hpaGVR = schema.GroupVersionResource{Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"}

func TestIgnoresStatusChanges_whenRollingInPlace_returnsFalse(t *testing.T) {
	pc := newStatusChangeTestController(newHPARuleWithStrategy(&v1alpha1.CompositeControllerChildUpdateStrategy{
		Method: v1alpha1.ChildUpdateRollingInPlace,
	}))

	result := pc.ignoresStatusChanges(hpaGVR)

	assert.False(t, result)
}

func TestIgnoresStatusChanges_whenRollingRecreateWithStatusChecks_returnsFalse(t *testing.T) {
	pc := newStatusChangeTestController(newHPARuleWithStrategy(&v1alpha1.CompositeControllerChildUpdateStrategy{
		Method:       v1alpha1.ChildUpdateRollingRecreate,
		StatusChecks: v1alpha1.ChildUpdateStatusChecks{Conditions: []v1alpha1.StatusConditionCheck{{Type: "Ready"}}},
	}))

	result := pc.ignoresStatusChanges(hpaGVR)

	assert.False(t, result)
}

func TestIgnoresStatusChanges_whenRollingRecreateWithoutStatusChecks_returnsTrue(t *testing.T) {
	pc := newStatusChangeTestController(newHPARuleWithStrategy(&v1alpha1.CompositeControllerChildUpdateStrategy{
		Method: v1alpha1.ChildUpdateRollingRecreate,
	}))

	result := pc.ignoresStatusChanges(hpaGVR)

	assert.True(t, result)
}

func TestIgnoresStatusChanges_whenInPlace_returnsTrue(t *testing.T) {
	pc := newStatusChangeTestController(newHPARuleWithStrategy(&v1alpha1.CompositeControllerChildUpdateStrategy{
		Method: v1alpha1.ChildUpdateInPlace,
	}))

	result := pc.ignoresStatusChanges(hpaGVR)

	assert.True(t, result)
}

func TestIgnoresStatusChanges_whenOtherResourceHasNotAllowedRule_logsNothing(t *testing.T) {
	var messages []string
	pc := newStatusChangeTestController(
		newHPARuleWithStrategy(&v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRollingInPlace}),
		v1alpha1.CompositeControllerChildResourceRule{ResourceRule: v1alpha1.ResourceRule{APIVersion: "v1", Resource: "configmaps"}, IgnoreStatusChanges: ptr.To(true)},
	)
	pc.logger = funcr.New(func(prefix, args string) { messages = append(messages, args) }, funcr.Options{})

	configMapsResult := pc.ignoresStatusChanges(schema.GroupVersionResource{Version: "v1", Resource: "configmaps"})
	configMapsMessages := len(messages)
	hpaResult := pc.ignoresStatusChanges(hpaGVR)

	assert.True(t, configMapsResult)
	assert.Equal(t, 0, configMapsMessages)
	assert.False(t, hpaResult)
	assert.Len(t, messages, 1)
}

func newHasKnownParentTestChild(ownerReferences ...metav1.OwnerReference) *unstructured.Unstructured {
	child := &unstructured.Unstructured{}
	child.SetAPIVersion("autoscaling/v2")
	child.SetKind("HorizontalPodAutoscaler")
	child.SetNamespace(TestNamespace)
	child.SetName("child")
	child.SetOwnerReferences(ownerReferences)
	return child
}

func TestHasKnownParent_whenChildHasNoControllerRef_returnsFalse(t *testing.T) {
	pc := &parentController{parentResource: &DefaultApiResource}

	result := pc.hasKnownParent(newHasKnownParentTestChild())

	assert.False(t, result)
}

func TestHasKnownParent_whenControllerRefIsForOtherGroup_returnsFalse(t *testing.T) {
	pc := &parentController{parentResource: &DefaultApiResource}
	controllerRef := metav1.OwnerReference{APIVersion: "apps/v1", Kind: TestKind, Name: TestName, Controller: ptr.To(true)}

	result := pc.hasKnownParent(newHasKnownParentTestChild(controllerRef))

	assert.False(t, result)
}

func TestHasKnownParent_whenControllerRefIsForOtherKind_returnsFalse(t *testing.T) {
	pc := &parentController{parentResource: &DefaultApiResource}
	controllerRef := metav1.OwnerReference{APIVersion: TestAPIVersion, Kind: "OtherKind", Name: TestName, Controller: ptr.To(true)}

	result := pc.hasKnownParent(newHasKnownParentTestChild(controllerRef))

	assert.False(t, result)
}

// newHasKnownParentTestController returns a controller with one parent in the
// parent informer. The parent has the name TestName and no UID. The cleanup
// stops the informer before the next test starts. If the informer runs, its
// log calls race with the logging setup of other tests.
func newHasKnownParentTestController(t *testing.T) *parentController {
	//nolint:dogsled // The test needs only the parent informer.
	_, _, _, _, parentInformer := newDefaultControllerClientsAndInformers(func(*fake.FakeDynamicClient) {}, true)
	t.Cleanup(func() {
		parentInformer.Close()
		require.Eventually(t, parentInformer.Informer().IsStopped, 5*time.Second, 10*time.Millisecond)
	})
	return &parentController{parentResource: &DefaultApiResource, parentInformer: parentInformer}
}

func TestHasKnownParent_whenControllerRefPointsToParent_returnsTrue(t *testing.T) {
	pc := newHasKnownParentTestController(t)
	controllerRef := metav1.OwnerReference{APIVersion: TestAPIVersion, Kind: TestKind, Name: TestName, Controller: ptr.To(true)}

	result := pc.hasKnownParent(newHasKnownParentTestChild(controllerRef))

	assert.True(t, result)
}

func TestHasKnownParent_whenControllerRefHasOtherUID_returnsFalse(t *testing.T) {
	pc := newHasKnownParentTestController(t)
	controllerRef := metav1.OwnerReference{APIVersion: TestAPIVersion, Kind: TestKind, Name: TestName, UID: "other", Controller: ptr.To(true)}

	result := pc.hasKnownParent(newHasKnownParentTestChild(controllerRef))

	assert.False(t, result)
}
