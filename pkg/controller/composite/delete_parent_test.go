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
	"errors"
	"fmt"
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
	commonv2 "metacontroller/pkg/controller/common/api/v2"
	v1 "metacontroller/pkg/controller/composite/api/v1"
	v2 "metacontroller/pkg/controller/composite/api/v2"
	"metacontroller/pkg/events"
	"metacontroller/pkg/hooks"
	. "metacontroller/pkg/internal/testutils/common"
	testhooks "metacontroller/pkg/internal/testutils/hooks"
	"metacontroller/pkg/logging"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
	"k8s.io/client-go/tools/record"
	ptrutil "k8s.io/utils/ptr"
)

func newDeleteParentTestParent() *unstructured.Unstructured {
	parent := NewDefaultUnstructured()
	parent.SetUID("parent-uid")
	parent.SetResourceVersion("42")
	return parent
}

func newDeleteParentTestChild() *unstructured.Unstructured {
	return NewUnstructured(TestAPIVersion, TestKind, TestNamespace, "child")
}

// newDeleteParentTestController returns a controller that syncs the given
// parent. The fake API server and the informer have the parent. deleteErr is the
// error of each parent delete. Nil means that the delete succeeds.
func newDeleteParentTestController(t *testing.T, parent *unstructured.Unstructured, syncHook, finalizeHook hooks.Hook, deleteErr error) (*parentController, *fake.FakeDynamicClient, *record.FakeRecorder) {
	t.Helper()
	clientFn := func(fakeClient *fake.FakeDynamicClient) {
		gvr := schema.GroupVersionResource{Group: TestGroup, Version: TestVersion, Resource: TestResource}
		require.NoError(t, fakeClient.Tracker().Update(gvr, parent.DeepCopy(), TestNamespace))
		fakeClient.PrependReactor("delete", TestResource, func(action clientgotesting.Action) (bool, runtime.Object, error) {
			// Fail a delete of a different object, so that a test that
			// expects a successful delete fails too.
			deleteAction := action.(clientgotesting.DeleteAction)
			if deleteAction.GetNamespace() != parent.GetNamespace() || deleteAction.GetName() != parent.GetName() {
				return true, nil, fmt.Errorf("unexpected delete of %s/%s", deleteAction.GetNamespace(), deleteAction.GetName())
			}
			if deleteErr != nil {
				return true, nil, deleteErr
			}
			return true, nil, nil
		})
	}
	fakeClient, _, dynClient, parentClient, parentInformer := newDefaultControllerClientsAndInformers(clientFn, true)
	t.Cleanup(parentInformer.Close)
	recorder := record.NewFakeRecorder(100)
	pc := &parentController{
		cc:             newDefaultCompositeController(),
		parentResource: &DefaultApiResource,
		dynClient:      dynClient,
		parentClient:   parentClient,
		parentInformer: parentInformer,
		doneCh:         NewCh(),
		queue:          NewDefaultWorkQueue(),
		childInformers: common.NewInformerMap(),
		numWorkers:     1,
		ssaOptions:     &common.ApplyOptions{},
		eventRecorder:  recorder,
		finalizer:      DefaultFinalizerManager,
		customize:      defaultCustomizeManager(),
		syncHook:       syncHook,
		finalizeHook:   finalizeHook,
		logger:         logging.Logger,
	}
	t.Cleanup(pc.queue.ShutDown)
	return pc, fakeClient, recorder
}

func deleteParentResponse(children ...*unstructured.Unstructured) *v1.CompositeHookResponse {
	return &v1.CompositeHookResponse{
		Status:       map[string]interface{}{"phase": "done"},
		Children:     children,
		DeleteParent: true,
	}
}

func TestConvertV2ToV1Response_whenDeleteParentIsSet_copiesFlag(t *testing.T) {
	pc := &parentController{}

	v1Response := pc.convertV2ToV1Response(v2.CompositeHookResponse{DeleteParent: true})

	assert.True(t, v1Response.DeleteParent)
}

func TestCallHook_whenFinalizing_clearsDeleteParent(t *testing.T) {
	for _, version := range []v1alpha1.HookVersion{v1alpha1.HookVersionV1, v1alpha1.HookVersionV2} {
		t.Run(string(version), func(t *testing.T) {
			pc := parentController{
				syncHook:     testhooks.NewSerializingExecutorStubWithVersion(`{"children": [], "deleteParent": true}`, version),
				finalizeHook: testhooks.NewSerializingExecutorStubWithVersion(`{"children": [], "deleteParent": true, "finalized": true}`, version),
			}
			parent := &unstructured.Unstructured{}
			parent.SetNamespace("some")
			parent.SetDeletionTimestamp(ptrutil.To(metav1.Now()))

			response, err := pc.callHook(context.TODO(), parent, make(commonv2.UniformObjectMap), make(commonv2.UniformObjectMap))

			require.NoError(t, err)
			assert.True(t, response.Finalized)
			assert.False(t, response.DeleteParent)
		})
	}
}

func TestCallHook_whenSyncing_keepsDeleteParent(t *testing.T) {
	for _, version := range []v1alpha1.HookVersion{v1alpha1.HookVersionV1, v1alpha1.HookVersionV2} {
		t.Run(string(version), func(t *testing.T) {
			pc := parentController{
				syncHook:     testhooks.NewSerializingExecutorStubWithVersion(`{"children": [], "deleteParent": true}`, version),
				finalizeHook: testhooks.NewDisabledExecutorStub(),
			}
			parent := &unstructured.Unstructured{}
			parent.SetNamespace("some")

			response, err := pc.callHook(context.TODO(), parent, make(commonv2.UniformObjectMap), make(commonv2.UniformObjectMap))

			require.NoError(t, err)
			assert.True(t, response.DeleteParent)
		})
	}
}

func TestAggregateRevisionResults_whenOlderRevisionSetsDeleteParent_usesLatestRevisionValue(t *testing.T) {
	tests := []struct {
		name   string
		latest bool
		older  bool
	}{
		{name: "only older revision sets flag", latest: false, older: true},
		{name: "only latest revision sets flag", latest: true, older: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			revisions := []*parentRevision{
				{syncResult: &v1.CompositeHookResponse{DeleteParent: tt.latest}},
				{syncResult: &v1.CompositeHookResponse{DeleteParent: tt.older}},
			}

			result := aggregateRevisionResults(revisions, nil)

			assert.Equal(t, tt.latest, result.DeleteParent)
		})
	}
}

func TestSync_whenDeleteParentIsSet_deletesParentAndSkipsChildrenAndStatus(t *testing.T) {
	parent := newDeleteParentTestParent()
	syncHook := testhooks.NewHookExecutorStub(deleteParentResponse(newDeleteParentTestChild()))
	pc, fakeClient, recorder := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), nil)
	fakeClient.ClearActions()

	err := pc.sync(context.TODO(), defaultTestKey)

	require.NoError(t, err)
	deletes := ActionsWithVerb(fakeClient, "delete")
	require.Len(t, deletes, 1)
	options := deletes[0].(clientgotesting.DeleteAction).GetDeleteOptions()
	assert.Equal(t, "parent-uid", string(*options.Preconditions.UID))
	assert.Equal(t, "42", *options.Preconditions.ResourceVersion)
	assert.Empty(t, ActionsWithVerb(fakeClient, "create"))
	assert.Empty(t, ActionsWithVerb(fakeClient, "update"))
	assert.Empty(t, ActionsWithVerb(fakeClient, "patch"))
	recorded := DrainEvents(recorder)
	assert.Equal(t, 1, CountEvents(recorded, events.ReasonParentDeleted))
	assert.Equal(t, 0, CountEvents(recorded, events.ReasonInvalidChild))
}

func TestSync_whenDeleteParentIsNotSet_recordsInvalidChildEvent(t *testing.T) {
	parent := newDeleteParentTestParent()
	response := deleteParentResponse(newDeleteParentTestChild())
	response.DeleteParent = false
	pc, fakeClient, recorder := newDeleteParentTestController(t, parent, testhooks.NewHookExecutorStub(response), testhooks.NewDisabledExecutorStub(), nil)
	fakeClient.ClearActions()

	_ = pc.sync(context.TODO(), defaultTestKey)

	assert.Empty(t, ActionsWithVerb(fakeClient, "delete"))
	assert.Positive(t, CountEvents(DrainEvents(recorder), events.ReasonInvalidChild))
}

func TestSync_whenDeleteConflicts_returnsConflictErrorWithoutSyncErrorEvent(t *testing.T) {
	parent := newDeleteParentTestParent()
	conflict := apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, TestName, errors.New("changed"))
	syncHook := testhooks.NewHookExecutorStub(deleteParentResponse())
	pc, _, recorder := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), conflict)

	err := pc.sync(context.TODO(), defaultTestKey)

	assert.ErrorIs(t, err, common.ErrParentDeleteConflict)
	recorded := DrainEvents(recorder)
	assert.Equal(t, 0, CountEvents(recorded, events.ReasonSyncError))
	assert.Equal(t, 0, CountEvents(recorded, events.ReasonParentDeleted))
}

// TestProcessNextWorkItem_whenDeleteConflicts_requeuesWithoutErrorHandler tests
// that a conflict requeues the parent with backoff and does not report the
// conflict to the error handlers of utilruntime.
// Do not call t.Parallel in this test. CountHandledErrors replaces global
// error handlers.
func TestProcessNextWorkItem_whenDeleteConflicts_requeuesWithoutErrorHandler(t *testing.T) {
	parent := newDeleteParentTestParent()
	conflict := apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, TestName, errors.New("changed"))
	syncHook := testhooks.NewHookExecutorStub(deleteParentResponse())
	pc, _, _ := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), conflict)
	pc.queue.Add(defaultTestKey)
	handledErrors := CountHandledErrors(t)

	pc.processNextWorkItem(context.TODO())

	assert.Positive(t, pc.queue.NumRequeues(defaultTestKey))
	assert.Zero(t, handledErrors.Load())
}

func TestSync_whenDeleteReturnsNotFound_stopsSyncWithoutEvent(t *testing.T) {
	parent := newDeleteParentTestParent()
	notFound := apierrors.NewNotFound(schema.GroupResource{Group: TestGroup, Resource: TestResource}, TestName)
	syncHook := testhooks.NewHookExecutorStub(deleteParentResponse(newDeleteParentTestChild()))
	pc, fakeClient, recorder := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), notFound)
	fakeClient.ClearActions()

	err := pc.sync(context.TODO(), defaultTestKey)

	require.NoError(t, err)
	assert.Len(t, ActionsWithVerb(fakeClient, "delete"), 1)
	assert.Empty(t, ActionsWithVerb(fakeClient, "create"))
	assert.Empty(t, ActionsWithVerb(fakeClient, "update"))
	assert.Empty(t, ActionsWithVerb(fakeClient, "patch"))
	assert.Empty(t, DrainEvents(recorder))
}

func TestSync_whenDeleteIsForbidden_recordsSyncError(t *testing.T) {
	parent := newDeleteParentTestParent()
	forbidden := apierrors.NewForbidden(schema.GroupResource{Group: TestGroup, Resource: TestResource}, TestName, errors.New("no access"))
	syncHook := testhooks.NewHookExecutorStub(deleteParentResponse())
	pc, _, recorder := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), forbidden)

	err := pc.sync(context.TODO(), defaultTestKey)

	require.Error(t, err)
	assert.True(t, apierrors.IsForbidden(err))
	recorded := DrainEvents(recorder)
	assert.Equal(t, 1, CountEvents(recorded, events.ReasonSyncError))
	assert.Equal(t, 0, CountEvents(recorded, events.ReasonParentDeleted))
}

func TestSync_whenConflictErrorIsWrapped_recordsNoSyncErrorEvent(t *testing.T) {
	parent := newDeleteParentTestParent()
	syncHook := testhooks.NewErrorExecutorStub(fmt.Errorf("wrapped: %w", common.ErrParentDeleteConflict))
	pc, _, recorder := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), nil)

	err := pc.sync(context.TODO(), defaultTestKey)

	assert.ErrorIs(t, err, common.ErrParentDeleteConflict)
	assert.Equal(t, 0, CountEvents(DrainEvents(recorder), events.ReasonSyncError))
}

func TestSync_whenParentHasDeletionTimestamp_doesNotDeleteParent(t *testing.T) {
	parent := newDeleteParentTestParent()
	parent.SetDeletionTimestamp(ptrutil.To(metav1.Now()))
	syncHook := testhooks.NewHookExecutorStub(deleteParentResponse())
	pc, fakeClient, recorder := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), nil)
	fakeClient.ClearActions()

	err := pc.sync(context.TODO(), defaultTestKey)

	require.NoError(t, err)
	assert.Empty(t, ActionsWithVerb(fakeClient, "delete"))
	assert.NotEmpty(t, ActionsWithVerb(fakeClient, "update"))
	assert.Equal(t, 0, CountEvents(DrainEvents(recorder), events.ReasonParentDeleted))
}

func TestSync_whenParentHasControllerReference_refusesDeleteAndSyncs(t *testing.T) {
	parent := newDeleteParentTestParent()
	parent.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: "apps/v1", Kind: "Deployment", Name: "owner", UID: "owner-uid", Controller: ptrutil.To(true),
	}})
	syncHook := testhooks.NewHookExecutorStub(deleteParentResponse())
	pc, fakeClient, recorder := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), nil)
	fakeClient.ClearActions()

	err := pc.sync(context.TODO(), defaultTestKey)

	require.NoError(t, err)
	assert.Empty(t, ActionsWithVerb(fakeClient, "delete"))
	assert.NotEmpty(t, ActionsWithVerb(fakeClient, "update"))
	assert.Equal(t, 1, CountEvents(DrainEvents(recorder), events.ReasonParentDeleteRefused))
}
