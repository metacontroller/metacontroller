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
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	clientgotesting "k8s.io/client-go/testing"
	ptrutil "k8s.io/utils/ptr"

	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	testcommon "metacontroller/pkg/internal/testutils/common"
	"metacontroller/pkg/internal/testutils/dynamic/clientset"
)

func newDeleteParentTestParent() *unstructured.Unstructured {
	parent := testcommon.NewDefaultUnstructured()
	parent.SetUID("parent-uid")
	parent.SetResourceVersion("42")
	return parent
}

func TestCheckDeleteParent_whenParentHasControllerReference_refusesDelete(t *testing.T) {
	parent := newDeleteParentTestParent()
	parent.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: "apps/v1", Kind: "Deployment", Name: "owner", UID: "owner-uid", Controller: ptrutil.To(true),
	}})

	allowed, reason := CheckDeleteParent(parent, true)

	assert.False(t, allowed)
	assert.Contains(t, reason, "controller reference")
}

func TestCheckDeleteParent_whenOwnerReferenceIsNotController_allowsDelete(t *testing.T) {
	parent := newDeleteParentTestParent()
	parent.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: "apps/v1", Kind: "Deployment", Name: "owner", UID: "owner-uid",
	}})

	allowed, reason := CheckDeleteParent(parent, true)

	assert.True(t, allowed)
	assert.Empty(t, reason)
}

func TestCheckDeleteParent_whenControllerDoesNotAllow_refusesDelete(t *testing.T) {
	parent := newDeleteParentTestParent()

	allowed, reason := CheckDeleteParent(parent, false)

	assert.False(t, allowed)
	assert.Contains(t, reason, "allowDeleteParent")
}

func TestCheckDeleteParent_whenNoRuleRefuses_allowsDelete(t *testing.T) {
	parent := newDeleteParentTestParent()

	allowed, reason := CheckDeleteParent(parent, true)

	assert.True(t, allowed)
	assert.Empty(t, reason)
}

// newDeleteParentTestClient returns a client for the parent resource. The
// reactor gets the options of each delete and returns the given error.
func newDeleteParentTestClient(t *testing.T, deleteErr error) (*dynamicclientset.ResourceClient, *[]metav1.DeleteOptions) {
	t.Helper()
	dynClient, fakeClient, _ := clientset.NewFakeClients(map[string]string{testcommon.TestResource: testcommon.TestKind}, newDeleteParentTestParent())
	var options []metav1.DeleteOptions
	fakeClient.PrependReactor("delete", testcommon.TestResource, func(action clientgotesting.Action) (bool, runtime.Object, error) {
		deleteAction := action.(clientgotesting.DeleteAction)
		options = append(options, deleteAction.GetDeleteOptions())
		assert.Equal(t, testcommon.TestNamespace, deleteAction.GetNamespace())
		assert.Equal(t, testcommon.TestName, deleteAction.GetName())
		if deleteErr != nil {
			return true, nil, deleteErr
		}
		return false, nil, nil
	})
	client, err := dynClient.Resource(testcommon.TestAPIVersion, testcommon.TestResource)
	require.NoError(t, err)
	return client, &options
}

func TestDeleteParent_whenDeleteSucceeds_sendsPreconditionsAndBackgroundPropagation(t *testing.T) {
	client, options := newDeleteParentTestClient(t, nil)

	deleted, err := DeleteParent(context.TODO(), client, newDeleteParentTestParent())

	require.NoError(t, err)
	assert.True(t, deleted)
	require.Len(t, *options, 1)
	got := (*options)[0]
	require.NotNil(t, got.Preconditions)
	assert.Equal(t, "parent-uid", string(*got.Preconditions.UID))
	assert.Equal(t, "42", *got.Preconditions.ResourceVersion)
	assert.Equal(t, metav1.DeletePropagationBackground, *got.PropagationPolicy)
}

func TestDeleteParent_whenConflict_returnsConflictError(t *testing.T) {
	gr := schema.GroupResource{Group: testcommon.TestGroup, Resource: testcommon.TestResource}
	client, _ := newDeleteParentTestClient(t, apierrors.NewConflict(gr, testcommon.TestName, errors.New("changed")))

	deleted, err := DeleteParent(context.TODO(), client, newDeleteParentTestParent())

	assert.False(t, deleted)
	assert.ErrorIs(t, err, ErrParentDeleteConflict)
}

func TestDeleteParent_whenNotFound_returnsNoError(t *testing.T) {
	gr := schema.GroupResource{Group: testcommon.TestGroup, Resource: testcommon.TestResource}
	client, _ := newDeleteParentTestClient(t, apierrors.NewNotFound(gr, testcommon.TestName))

	deleted, err := DeleteParent(context.TODO(), client, newDeleteParentTestParent())

	assert.False(t, deleted)
	assert.NoError(t, err)
}

func TestDeleteParent_whenOtherError_returnsError(t *testing.T) {
	gr := schema.GroupResource{Group: testcommon.TestGroup, Resource: testcommon.TestResource}
	client, _ := newDeleteParentTestClient(t, apierrors.NewForbidden(gr, testcommon.TestName, errors.New("no access")))

	deleted, err := DeleteParent(context.TODO(), client, newDeleteParentTestParent())

	assert.False(t, deleted)
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrParentDeleteConflict)
	assert.True(t, apierrors.IsForbidden(err))
}
