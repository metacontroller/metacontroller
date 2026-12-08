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
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	mcclientset "metacontroller/pkg/client/generated/clientset/internalclientset"
	mclisters "metacontroller/pkg/client/generated/lister/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
	"metacontroller/pkg/events"
	. "metacontroller/pkg/internal/testutils/common"
	testhooks "metacontroller/pkg/internal/testutils/hooks"
)

// An older revision claims a child during a rolling update. The latest sync
// hook response omits the child and sets deleteParent, and the delete fails.
// Before the fix, syncRevisions removed the claim of the older revision and
// saved the revisions before the delete. Then a later sync could update the
// child without the readiness checks of the rollout.
func TestSync_whenDeleteFailsDuringRollout_keepsRevisionClaims(t *testing.T) {
	parent := newDeleteParentTestParent()
	conflict := apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, TestName, errors.New("changed"))
	syncHook := testhooks.NewHookExecutorStub(deleteParentResponse())
	pc, _, recorder := newDeleteParentTestController(t, parent, syncHook, testhooks.NewDisabledExecutorStub(), conflict)
	pc.updateStrategy = updateStrategyMap{
		claimMapKey(TestGroup, TestKind): {Method: v1alpha1.ChildUpdateRollingInPlace},
	}

	// Each request to the ControllerRevision API is a change of the rollout.
	var revisionRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		revisionRequests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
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

	err = pc.sync(context.TODO(), defaultTestKey)

	assert.ErrorIs(t, err, common.ErrParentDeleteConflict)
	assert.Zero(t, revisionRequests.Load(), "the sync changed ControllerRevisions before the delete")
	assert.Equal(t, 0, CountEvents(DrainEvents(recorder), events.ReasonParentDeleted))
}
