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

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/runtime/schema"
	utilptr "k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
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
