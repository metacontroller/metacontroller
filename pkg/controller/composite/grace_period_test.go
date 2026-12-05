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
	"context"
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	commonv2 "metacontroller/pkg/controller/common/api/v2"
	v1 "metacontroller/pkg/controller/composite/api/v1"
	v2 "metacontroller/pkg/controller/composite/api/v2"
	"metacontroller/pkg/internal/testutils/hooks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ptrutil "k8s.io/utils/ptr"
)

func TestConvertV2ToV1Response_whenGracePeriodIsSet_copiesGracePeriod(t *testing.T) {
	pc := &parentController{}

	v1Response := pc.convertV2ToV1Response(v2.CompositeHookResponse{GracePeriodSeconds: ptrutil.To[int64](3)})

	assert.Equal(t, ptrutil.To[int64](3), v1Response.GracePeriodSeconds)
}

func TestCallHook_whenGracePeriodIsNegative_returnsError(t *testing.T) {
	for _, version := range []v1alpha1.HookVersion{v1alpha1.HookVersionV1, v1alpha1.HookVersionV2} {
		t.Run(string(version), func(t *testing.T) {
			pc := parentController{
				syncHook:     hooks.NewSerializingExecutorStubWithVersion(`{"children": [], "gracePeriodSeconds": -1}`, version),
				finalizeHook: hooks.NewDisabledExecutorStub(),
			}
			parent := &unstructured.Unstructured{}
			parent.SetNamespace("some")

			response, err := pc.callHook(context.TODO(), parent, make(commonv2.UniformObjectMap), make(commonv2.UniformObjectMap))

			require.Error(t, err)
			assert.Contains(t, err.Error(), "version="+string(version))
			assert.Contains(t, err.Error(), "gracePeriodSeconds")
			assert.Nil(t, response)
		})
	}
}

func TestCallHook_whenGracePeriodIsZero_returnsGracePeriod(t *testing.T) {
	pc := parentController{
		syncHook:     hooks.NewSerializingExecutorStub(`{"children": [], "gracePeriodSeconds": 0}`),
		finalizeHook: hooks.NewDisabledExecutorStub(),
	}
	parent := &unstructured.Unstructured{}
	parent.SetNamespace("some")

	response, err := pc.callHook(context.TODO(), parent, make(commonv2.UniformObjectMap), make(commonv2.UniformObjectMap))

	require.NoError(t, err)
	assert.Equal(t, ptrutil.To[int64](0), response.GracePeriodSeconds)
}

func TestAggregateRevisionResults_whenOlderRevisionSetsGracePeriod_usesLatestRevisionValue(t *testing.T) {
	tests := []struct {
		name   string
		latest *int64
		older  *int64
		want   *int64
	}{
		{name: "latest not set", latest: nil, older: ptrutil.To[int64](0), want: nil},
		{name: "latest larger", latest: ptrutil.To[int64](10), older: ptrutil.To[int64](0), want: ptrutil.To[int64](10)},
		{name: "latest smaller", latest: ptrutil.To[int64](0), older: ptrutil.To[int64](10), want: ptrutil.To[int64](0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			revisions := []*parentRevision{
				{syncResult: &v1.CompositeHookResponse{GracePeriodSeconds: tt.latest, ResyncAfterSeconds: 5, Finalized: true}},
				{syncResult: &v1.CompositeHookResponse{GracePeriodSeconds: tt.older, ResyncAfterSeconds: 2, Finalized: false}},
			}

			result := aggregateRevisionResults(revisions, nil)

			assert.Equal(t, tt.want, result.GracePeriodSeconds)
			assert.Equal(t, 2.0, result.ResyncAfterSeconds)
			assert.False(t, result.Finalized)
		})
	}
}
