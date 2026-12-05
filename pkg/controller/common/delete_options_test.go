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
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
)

const testChildUID = types.UID("child-uid")

func newTestChild(deletionGracePeriodSeconds *int64) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion("v1")
	obj.SetKind("Pod")
	obj.SetName("child")
	obj.SetUID(testChildUID)
	if deletionGracePeriodSeconds != nil {
		obj.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})
		obj.SetDeletionGracePeriodSeconds(deletionGracePeriodSeconds)
	}
	return obj
}

func newPendingChildWithoutGracePeriod() *unstructured.Unstructured {
	obj := newTestChild(nil)
	obj.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})
	return obj
}

func TestValidateGracePeriodSeconds_whenNotNegative_returnsNoError(t *testing.T) {
	for _, value := range []*int64{nil, ptr.To[int64](0), ptr.To[int64](30)} {
		assert.NoError(t, ValidateGracePeriodSeconds(value))
	}
}

func TestValidateGracePeriodSeconds_whenNegative_returnsError(t *testing.T) {
	assert.Error(t, ValidateGracePeriodSeconds(ptr.To[int64](-1)))
}

func TestChildDeleteOptions_whenGracePeriodIsNil_omitsGracePeriod(t *testing.T) {
	options := childDeleteOptions(testChildUID, nil)

	assert.Nil(t, options.GracePeriodSeconds)
	assertUIDPrecondition(t, options)
	assert.Equal(t, ptr.To(metav1.DeletePropagationBackground), options.PropagationPolicy)
}

func TestChildDeleteOptions_whenGracePeriodIsSet_setsGracePeriod(t *testing.T) {
	for _, value := range []int64{0, 30} {
		options := childDeleteOptions(testChildUID, ptr.To(value))

		assert.Equal(t, ptr.To(value), options.GracePeriodSeconds)
		assertUIDPrecondition(t, options)
	}
}

func TestShortenDeleteOptions_whenRequestIsShorter_returnsOptionsWithoutPropagation(t *testing.T) {
	options, ok := shortenDeleteOptions(newTestChild(ptr.To[int64](30)), ptr.To[int64](0))

	require.True(t, ok)
	assert.Equal(t, ptr.To[int64](0), options.GracePeriodSeconds)
	assert.Nil(t, options.PropagationPolicy)
	assertUIDPrecondition(t, options)
}

func TestShortenDeleteOptions_whenDeleteMustNotBeSentAgain_returnsFalse(t *testing.T) {
	tests := []struct {
		name      string
		obj       *unstructured.Unstructured
		requested *int64
	}{
		{name: "request is nil", obj: newTestChild(ptr.To[int64](30)), requested: nil},
		{name: "request is equal", obj: newTestChild(ptr.To[int64](5)), requested: ptr.To[int64](5)},
		{name: "request is longer", obj: newTestChild(ptr.To[int64](5)), requested: ptr.To[int64](10)},
		{name: "child is not pending deletion", obj: newTestChild(nil), requested: ptr.To[int64](0)},
		{name: "child is pending deletion without grace period", obj: newPendingChildWithoutGracePeriod(), requested: ptr.To[int64](0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := shortenDeleteOptions(tt.obj, tt.requested)

			assert.False(t, ok)
		})
	}
}

func TestRemovedChildDeleteOptions_whenChildIsPendingWithoutGracePeriod_returnsFalse(t *testing.T) {
	_, ok := removedChildDeleteOptions(newPendingChildWithoutGracePeriod(), ptr.To[int64](0))

	assert.False(t, ok)
}

func TestRemovedChildDeleteOptions_whenChildIsNotPendingDeletion_returnsFirstDeleteOptions(t *testing.T) {
	options, ok := removedChildDeleteOptions(newTestChild(nil), ptr.To[int64](7))

	require.True(t, ok)
	assert.Equal(t, ptr.To[int64](7), options.GracePeriodSeconds)
	assert.Equal(t, ptr.To(metav1.DeletePropagationBackground), options.PropagationPolicy)
}

func assertUIDPrecondition(t *testing.T, options metav1.DeleteOptions) {
	t.Helper()
	require.NotNil(t, options.Preconditions)
	assert.Equal(t, ptr.To(testChildUID), options.Preconditions.UID)
}
