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
package decorator

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	utilptr "k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
	. "metacontroller/pkg/internal/testutils/common"
)

func newStatusChangeTestController(rules ...v1alpha1.DecoratorControllerAttachmentRule) *decoratorController {
	return &decoratorController{dc: &v1alpha1.DecoratorController{Spec: v1alpha1.DecoratorControllerSpec{Attachments: rules}}}
}

func TestIgnoresStatusChanges_whenRuleForResourceSetsTrue_returnsTrue(t *testing.T) {
	c := newStatusChangeTestController(
		v1alpha1.DecoratorControllerAttachmentRule{ResourceRule: v1alpha1.ResourceRule{APIVersion: "v1", Resource: "configmaps"}},
		v1alpha1.DecoratorControllerAttachmentRule{ResourceRule: v1alpha1.ResourceRule{APIVersion: "autoscaling/v2", Resource: "horizontalpodautoscalers"}, IgnoreStatusChanges: utilptr.To(true)},
	)

	result := c.ignoresStatusChanges(schema.GroupVersionResource{Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"})

	assert.True(t, result)
}

func TestIgnoresStatusChanges_whenRuleForResourceDoesNotSetField_returnsFalse(t *testing.T) {
	c := newStatusChangeTestController(
		v1alpha1.DecoratorControllerAttachmentRule{ResourceRule: v1alpha1.ResourceRule{APIVersion: "v1", Resource: "configmaps"}},
		v1alpha1.DecoratorControllerAttachmentRule{ResourceRule: v1alpha1.ResourceRule{APIVersion: "autoscaling/v2", Resource: "horizontalpodautoscalers"}, IgnoreStatusChanges: utilptr.To(true)},
	)

	result := c.ignoresStatusChanges(schema.GroupVersionResource{Version: "v1", Resource: "configmaps"})

	assert.False(t, result)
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

// newHasKnownParentTestController returns a controller with one parent in the
// parent informer. The parent has the name TestName and no UID. The cleanup
// stops the informer before the next test starts. If the informer runs, its
// log calls race with the logging setup of other tests.
func newHasKnownParentTestController(t *testing.T) *decoratorController {
	//nolint:dogsled // The test needs only the parent informers.
	_, _, _, _, parentInformersMap := newDefaultControllerClientsAndInformers(func(*fake.FakeDynamicClient) {}, true, false)
	parentInformers := common.NewInformerMap()
	for gvr, informer := range parentInformersMap {
		parentInformers.Set(gvr, informer)
		t.Cleanup(func() {
			informer.Close()
			require.Eventually(t, informer.Informer().IsStopped, 5*time.Second, 10*time.Millisecond)
		})
	}
	return &decoratorController{
		parentKinds:     defaultGroupKindMap,
		parentSelector:  defaultParentSelector,
		parentInformers: parentInformers,
	}
}

func TestHasKnownParent_whenChildHasNoControllerRef_returnsFalse(t *testing.T) {
	c := &decoratorController{}

	result := c.hasKnownParent(newHasKnownParentTestChild())

	assert.False(t, result)
}

func TestHasKnownParent_whenControllerRefIsForOtherKind_returnsFalse(t *testing.T) {
	c := &decoratorController{parentKinds: common.NewGroupKindMap()}
	controllerRef := metav1.OwnerReference{APIVersion: TestAPIVersion, Kind: "OtherKind", Name: TestName, Controller: utilptr.To(true)}

	result := c.hasKnownParent(newHasKnownParentTestChild(controllerRef))

	assert.False(t, result)
}

func TestHasKnownParent_whenControllerRefPointsToParent_returnsTrue(t *testing.T) {
	c := newHasKnownParentTestController(t)
	controllerRef := metav1.OwnerReference{APIVersion: TestAPIVersion, Kind: TestKind, Name: TestName, Controller: utilptr.To(true)}

	result := c.hasKnownParent(newHasKnownParentTestChild(controllerRef))

	assert.True(t, result)
}

func TestHasKnownParent_whenControllerRefHasOtherUID_returnsFalse(t *testing.T) {
	c := newHasKnownParentTestController(t)
	controllerRef := metav1.OwnerReference{APIVersion: TestAPIVersion, Kind: TestKind, Name: TestName, UID: "other", Controller: utilptr.To(true)}

	result := c.hasKnownParent(newHasKnownParentTestChild(controllerRef))

	assert.False(t, result)
}
