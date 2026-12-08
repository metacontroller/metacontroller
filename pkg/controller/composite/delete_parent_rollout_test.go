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
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/record"
	ptrutil "k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	mcclientset "metacontroller/pkg/client/generated/clientset/internalclientset"
	mclisters "metacontroller/pkg/client/generated/lister/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
	commonv2 "metacontroller/pkg/controller/common/api/v2"
	v1 "metacontroller/pkg/controller/composite/api/v1"
	"metacontroller/pkg/events"
	. "metacontroller/pkg/internal/testutils/common"
	testhooks "metacontroller/pkg/internal/testutils/hooks"
)

// newDeleteParentRolloutTestController returns a controller that does a
// rolling update of the children. An older revision claims the child
// "child". handler is the fake ControllerRevision API.
func newDeleteParentRolloutTestController(t *testing.T, parent *unstructured.Unstructured, syncResponse *v1.CompositeHookResponse, deleteErr error, handler http.HandlerFunc) (*parentController, *record.FakeRecorder) {
	t.Helper()
	syncHook := testhooks.NewHookExecutorStub(syncResponse)
	pc, _, recorder := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), deleteErr)
	pc.updateStrategy = updateStrategyMap{
		claimMapKey(TestGroup, TestKind): {Method: v1alpha1.ChildUpdateRollingInPlace},
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	pc.mcClient = mcclientset.NewForConfigOrDie(&rest.Config{Host: server.URL})

	older, err := pc.newControllerRevision(parent, map[string]interface{}{"spec": map[string]interface{}{"version": "old"}})
	require.NoError(t, err)
	older.Children = []v1alpha1.ControllerRevisionChildren{
		{APIGroup: TestGroup, Kind: TestKind, Names: []string{"child"}},
	}
	indexer := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{cache.NamespaceIndex: cache.MetaNamespaceIndexFunc})
	require.NoError(t, indexer.Add(older))
	pc.revisionLister = mclisters.NewControllerRevisionLister(indexer)
	return pc, recorder
}

// An older revision claims a child during a rolling update. The latest sync
// hook response omits the child and sets deleteParent, and the delete fails.
// Before the fix, syncRevisions removed the claim of the older revision and
// saved the revisions before the delete. Then a later sync could update the
// child without the readiness checks of the rollout.
func TestSync_whenDeleteFailsDuringRollout_keepsRevisionClaims(t *testing.T) {
	parent := newDeleteParentTestParent()
	conflict := apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, TestName, errors.New("changed"))
	// Each request to the ControllerRevision API is a change of the rollout.
	var revisionRequests atomic.Int32
	handler := func(w http.ResponseWriter, _ *http.Request) {
		revisionRequests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}
	pc, recorder := newDeleteParentRolloutTestController(t, parent, deleteParentResponse(), conflict, handler)

	err := pc.sync(context.TODO(), defaultTestKey)

	assert.ErrorIs(t, err, common.ErrParentDeleteConflict)
	assert.Zero(t, revisionRequests.Load(), "the sync changed ControllerRevisions before the delete")
	assert.Equal(t, 0, CountEvents(DrainEvents(recorder), events.ReasonParentDeleted))
}

// The sync hook sets deleteParent, but the parent has a controller reference.
// Metacontroller refuses the delete. Then syncRevisions must do the normal
// rollout and return the desired children of the response.
func TestSyncRevisions_whenDeleteIsRefusedDuringRollout_returnsDesiredChildren(t *testing.T) {
	parent := newDeleteParentTestParent()
	parent.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: "apps/v1", Kind: "Deployment", Name: "owner", UID: "owner-uid", Controller: ptrutil.To(true),
	}})
	// Accept each change of a ControllerRevision.
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete {
			_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Success"}`))
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
	pc, _ := newDeleteParentRolloutTestController(t, parent, deleteParentResponse(newDeleteParentTestChild()), nil, handler)

	result, err := pc.syncRevisions(context.TODO(), parent, make(commonv2.UniformObjectMap), make(commonv2.UniformObjectMap))

	require.NoError(t, err)
	require.Len(t, result.Children, 1)
	assert.Equal(t, "child", result.Children[0].GetName())
}

func TestDecideDeleteParent(t *testing.T) {
	ownedParent := newDeleteParentTestParent()
	ownedParent.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: "apps/v1", Kind: "Deployment", Name: "owner", UID: "owner-uid", Controller: ptrutil.To(true),
	}})
	deletingParent := newDeleteParentTestParent()
	deletingParent.SetDeletionTimestamp(ptrutil.To(metav1.Now()))
	notSet := deleteParentResponse()
	notSet.DeleteParent = false
	tests := []struct {
		name       string
		parent     *unstructured.Unstructured
		response   *v1.CompositeHookResponse
		want       deleteParentDecision
		wantReason bool
	}{
		{name: "flag not set", parent: newDeleteParentTestParent(), response: notSet, want: deleteParentIgnored},
		{name: "parent has deletionTimestamp", parent: deletingParent, response: deleteParentResponse(), want: deleteParentIgnored},
		{name: "parent has controller reference", parent: ownedParent, response: deleteParentResponse(), want: deleteParentRefused, wantReason: true},
		{name: "delete allowed", parent: newDeleteParentTestParent(), response: deleteParentResponse(), want: deleteParentAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision, reason := decideDeleteParent(tt.parent, tt.response)

			assert.Equal(t, tt.want, decision)
			assert.Equal(t, tt.wantReason, reason != "")
		})
	}
}
