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

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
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
