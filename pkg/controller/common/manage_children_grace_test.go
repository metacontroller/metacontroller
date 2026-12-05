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
	"context"
	"testing"
	"time"

	commonv2 "metacontroller/pkg/controller/common/api/v2"
	. "metacontroller/pkg/internal/testutils/common"
	. "metacontroller/pkg/internal/testutils/dynamic/clientset"
	. "metacontroller/pkg/internal/testutils/dynamic/discovery"
	"metacontroller/pkg/logging"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// manageRemovedChild calls ManageChildren with one observed child and no
// desired children. It returns the options of each delete call.
func manageRemovedChild(t *testing.T, child *unstructured.Unstructured, gracePeriodSeconds *int64) []metav1.DeleteOptions {
	t.Helper()
	logging.InitLogging(&zap.Options{})
	parent := NewDefaultUnstructured()

	var deletes []metav1.DeleteOptions
	simpleDynClient := fake.NewSimpleDynamicClient(scheme, child.DeepCopy())
	simpleDynClient.PrependReactor("delete", "*", func(action clientgotesting.Action) (bool, runtime.Object, error) {
		deletes = append(deletes, action.(clientgotesting.DeleteActionImpl).DeleteOptions)
		return true, nil, nil
	})
	dynClient := NewClientset(NewDefaultRestConfig(), NewFakeResourceMap(NewFakeClientsetWithResources(NewDefaultAPIResourceList())), simpleDynClient)
	observed := commonv2.MakeUniformObjectMap(parent, []*unstructured.Unstructured{child})

	err := ManageChildren(context.TODO(), dynClient, childUpdateOnDeleteStrategy{}, parent, observed, nil, &ApplyOptions{Strategy: ApplyStrategyDynamicApply}, gracePeriodSeconds)
	require.NoError(t, err)
	return deletes
}

func newTerminatingChild(deletionGracePeriodSeconds int64) *unstructured.Unstructured {
	child := NewDefaultUnstructured()
	child.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})
	child.SetDeletionGracePeriodSeconds(ptr.To(deletionGracePeriodSeconds))
	return child
}

func TestManageChildren_whenGracePeriodIsSet_deletesRemovedChildWithGracePeriod(t *testing.T) {
	deletes := manageRemovedChild(t, NewDefaultUnstructured(), ptr.To[int64](0))

	require.Len(t, deletes, 1)
	assert.Equal(t, ptr.To[int64](0), deletes[0].GracePeriodSeconds)
	assert.Equal(t, ptr.To(metav1.DeletePropagationBackground), deletes[0].PropagationPolicy)
}

func TestManageChildren_whenGracePeriodIsNil_deletesRemovedChildWithDefault(t *testing.T) {
	deletes := manageRemovedChild(t, NewDefaultUnstructured(), nil)

	require.Len(t, deletes, 1)
	assert.Nil(t, deletes[0].GracePeriodSeconds)
}

func TestManageChildren_whenChildIsTerminatingWithLongerPeriod_deletesAgainWithoutPropagation(t *testing.T) {
	deletes := manageRemovedChild(t, newTerminatingChild(30), ptr.To[int64](0))

	require.Len(t, deletes, 1)
	assert.Equal(t, ptr.To[int64](0), deletes[0].GracePeriodSeconds)
	assert.Nil(t, deletes[0].PropagationPolicy)
}

func TestManageChildren_whenRequestIsNotShorter_doesNotDeleteTerminatingChild(t *testing.T) {
	for _, requested := range []*int64{nil, ptr.To[int64](5), ptr.To[int64](30)} {
		deletes := manageRemovedChild(t, newTerminatingChild(5), requested)

		assert.Empty(t, deletes, "requested %v", requested)
	}
}
