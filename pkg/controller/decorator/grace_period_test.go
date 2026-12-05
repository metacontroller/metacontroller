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
	"context"
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	commonv2 "metacontroller/pkg/controller/common/api/v2"
	v2 "metacontroller/pkg/controller/decorator/api/v2"
	"metacontroller/pkg/internal/testutils/hooks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ptrutil "k8s.io/utils/ptr"
)

func TestConvertV2ToV1Response_whenGracePeriodIsSet_copiesGracePeriod(t *testing.T) {
	c := &decoratorController{}

	v1Response := c.convertV2ToV1Response(v2.DecoratorHookResponse{GracePeriodSeconds: ptrutil.To[int64](3)})

	assert.Equal(t, ptrutil.To[int64](3), v1Response.GracePeriodSeconds)
}

func TestCallHook_whenGracePeriodIsNegative_returnsError(t *testing.T) {
	for _, version := range []v1alpha1.HookVersion{v1alpha1.HookVersionV1, v1alpha1.HookVersionV2} {
		t.Run(string(version), func(t *testing.T) {
			c := decoratorController{
				dc:           &v1alpha1.DecoratorController{Spec: v1alpha1.DecoratorControllerSpec{Hooks: &v1alpha1.DecoratorControllerHooks{}}},
				syncHook:     hooks.NewSerializingExecutorStubWithVersion(`{"attachments": [], "gracePeriodSeconds": -1}`, version),
				finalizeHook: hooks.NewDisabledExecutorStub(),
			}
			parent := &unstructured.Unstructured{}
			parent.SetNamespace("some")

			response, err := c.callHook(context.TODO(), parent, make(commonv2.UniformObjectMap), make(commonv2.UniformObjectMap))

			require.Error(t, err)
			assert.Contains(t, err.Error(), "version="+string(version))
			assert.Contains(t, err.Error(), "gracePeriodSeconds")
			assert.Nil(t, response)
		})
	}
}

func TestCallHook_whenGracePeriodIsZero_returnsGracePeriod(t *testing.T) {
	c := decoratorController{
		dc:           &v1alpha1.DecoratorController{Spec: v1alpha1.DecoratorControllerSpec{Hooks: &v1alpha1.DecoratorControllerHooks{}}},
		syncHook:     hooks.NewSerializingExecutorStub(`{"attachments": [], "gracePeriodSeconds": 0}`),
		finalizeHook: hooks.NewDisabledExecutorStub(),
	}
	parent := &unstructured.Unstructured{}
	parent.SetNamespace("some")

	response, err := c.callHook(context.TODO(), parent, make(commonv2.UniformObjectMap), make(commonv2.UniformObjectMap))

	require.NoError(t, err)
	assert.Equal(t, ptrutil.To[int64](0), response.GracePeriodSeconds)
}
