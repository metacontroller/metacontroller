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
	"time"

	v1 "metacontroller/pkg/controller/composite/api/v1"
	dynamicobject "metacontroller/pkg/dynamic/object"
	. "metacontroller/pkg/internal/testutils/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
)

var testParentGVR = schema.GroupVersionResource{Group: TestGroup, Version: TestVersion, Resource: TestResource}

// updatedStatus returns a status with the condition Updated. An empty since
// gives a condition with no lastTransitionTime.
func updatedStatus(status, since string) map[string]interface{} {
	condition := map[string]interface{}{"type": updatedConditionType, "status": status}
	if since != "" {
		condition["lastTransitionTime"] = since
	}
	return map[string]interface{}{"conditions": []interface{}{condition}}
}

// setLiveParentStatus writes status to the parent in the fake API server.
func setLiveParentStatus(t *testing.T, client *fake.FakeDynamicClient, status map[string]interface{}) {
	t.Helper()
	live := NewDefaultUnstructured()
	live.Object["status"] = status
	require.NoError(t, client.Tracker().Update(testParentGVR, live, TestNamespace))
}

// liveUpdatedCondition returns the condition Updated of the parent in the fake
// API server.
func liveUpdatedCondition(t *testing.T, client *fake.FakeDynamicClient) map[string]interface{} {
	t.Helper()
	live, err := client.Resource(testParentGVR).Namespace(TestNamespace).Get(context.Background(), TestName, metav1.GetOptions{})
	require.NoError(t, err)
	conditions, _, err := unstructured.NestedSlice(live.Object, "status", "conditions")
	require.NoError(t, err)
	require.Len(t, conditions, 1)
	return conditions[0].(map[string]interface{})
}

// syncStaleRollout sets Updated=True for a parent from a stale informer
// cache, as the rollout does when all children are on the latest revision.
// The cached parent has Updated=False since T1. The hook copies the cached
// condition into its response. Then the function writes the status to the
// parent in the fake API server.
func syncStaleRollout(t *testing.T, pc *parentController) {
	t.Helper()
	cached := NewDefaultUnstructured()
	cached.Object["status"] = updatedStatus("False", "2026-01-01T00:00:00Z")
	latest := &parentRevision{
		parent:     cached,
		syncResult: &v1.CompositeHookResponse{Status: updatedStatus("False", "2026-01-01T00:00:00Z")},
	}
	require.NoError(t, setUpdatedCondition(latest, &dynamicobject.StatusCondition{Type: updatedConditionType, Status: "True", Reason: "OnLatestRevision"}))
	result := aggregateRevisionResults([]*parentRevision{latest}, nil)

	_, err := pc.updateParentStatus(context.Background(), cached, result.Status, result.UpdatedCondition)

	require.NoError(t, err)
}

// The live parent already has Updated=True since T0. The informer cache is
// stale and has Updated=False. The status update must compare with the live
// parent and keep T0. Before the fix, it wrote the current time.
func TestUpdateParentStatus_whenCachedParentIsStale_keepsLiveLastTransitionTime(t *testing.T) {
	client, _, _, parentClient, parentInformer := newDefaultControllerClientsAndInformers(func(*fake.FakeDynamicClient) {}, false)
	t.Cleanup(parentInformer.Close)
	setLiveParentStatus(t, client, updatedStatus("True", "2026-01-02T00:00:00Z"))
	pc := &parentController{parentClient: parentClient}

	syncStaleRollout(t, pc)

	got := liveUpdatedCondition(t, client)
	assert.Equal(t, "True", got["status"])
	assert.Equal(t, "2026-01-02T00:00:00Z", got["lastTransitionTime"])
}

// The first status update returns Conflict. Before the retry, the live parent
// gets Updated=True since T0. The retry reads the live parent again and must
// keep T0.
func TestUpdateParentStatus_whenConflictAndLiveParentChanges_keepsNewLiveLastTransitionTime(t *testing.T) {
	conflicts := 0
	var client *fake.FakeDynamicClient
	client, _, _, parentClient, parentInformer := newDefaultControllerClientsAndInformers(func(c *fake.FakeDynamicClient) {
		c.PrependReactor("update", TestResource, func(clientgotesting.Action) (bool, runtime.Object, error) {
			if conflicts > 0 {
				return false, nil, nil
			}
			conflicts++
			// Another writer sets Updated=True since T0 before this update.
			setLiveParentStatus(t, client, updatedStatus("True", "2026-01-02T00:00:00Z"))
			return true, nil, apierrors.NewConflict(testParentGVR.GroupResource(), TestName, nil)
		})
	}, false)
	t.Cleanup(parentInformer.Close)
	pc := &parentController{parentClient: parentClient}

	syncStaleRollout(t, pc)

	require.Equal(t, 1, conflicts)
	got := liveUpdatedCondition(t, client)
	assert.Equal(t, "True", got["status"])
	assert.Equal(t, "2026-01-02T00:00:00Z", got["lastTransitionTime"])
}

// withLiveUpdatedCondition must change a copy. The status update can try
// again after a Conflict error, and the next try needs the input status.
func TestWithLiveUpdatedCondition_whenLiveConditionHasSameStatus_doesNotChangeInput(t *testing.T) {
	status := updatedStatus("True", "2026-01-03T00:00:00Z")
	updated := &v1.RolloutCondition{
		Condition:  &dynamicobject.StatusCondition{Type: updatedConditionType, Status: "True"},
		HookStatus: updatedStatus("True", "2026-01-03T00:00:00Z"),
	}

	got := withLiveUpdatedCondition(status, updatedStatus("True", "2026-01-02T00:00:00Z"), updated)

	assert.Equal(t, "2026-01-02T00:00:00Z", got["conditions"].([]interface{})[0].(map[string]interface{})["lastTransitionTime"])
	assert.Equal(t, updatedStatus("True", "2026-01-03T00:00:00Z"), status)
}

// The live parent has no condition Updated. Then the function compares with
// the condition in the hook response, not with the result of the rollout. The
// hook has Updated=False, the rollout sets True, so the time is the current
// time.
func TestWithLiveUpdatedCondition_whenLiveHasNoCondition_comparesWithHookCondition(t *testing.T) {
	// The rollout compared with a cache that had Updated=True since T2.
	status := updatedStatus("True", "2026-01-02T00:00:00Z")
	updated := &v1.RolloutCondition{
		Condition:  &dynamicobject.StatusCondition{Type: updatedConditionType, Status: "True"},
		HookStatus: updatedStatus("False", "2026-01-01T00:00:00Z"),
	}
	before := time.Now().UTC().Truncate(time.Second)

	got := withLiveUpdatedCondition(status, map[string]interface{}{}, updated)

	since, err := time.Parse(time.RFC3339, got["conditions"].([]interface{})[0].(map[string]interface{})["lastTransitionTime"].(string))
	require.NoError(t, err)
	assert.False(t, since.Before(before), "expected the current time, got %v", since)
}
