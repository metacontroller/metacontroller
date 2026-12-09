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
	"errors"
	"testing"

	"metacontroller/pkg/events"
	. "metacontroller/pkg/internal/testutils/common"
	testhooks "metacontroller/pkg/internal/testutils/hooks"

	"github.com/stretchr/testify/assert"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
)

// newUpdateConflictTestController returns a controller whose parent update
// and parent status update fail with a Conflict error. The sync hook asks for
// one child and a changed parent status.
func newUpdateConflictTestController(t *testing.T) (*decoratorController, *fake.FakeDynamicClient, func() []string) {
	t.Helper()
	response := deleteParentResponse(newDeleteParentTestAttachment())
	response.DeleteParent = false
	c, fakeClient, recorder := newDeleteParentTestController(t, newDeleteParentTestParent(), true, testhooks.NewHookExecutorStub(response), testhooks.NewDisabledExecutorStub(), nil)
	conflict := apierrors.NewConflict(schema.GroupResource{Group: TestGroup, Resource: TestResource}, TestName, errors.New("changed"))
	fakeClient.PrependReactor("update", TestResource, func(action clientgotesting.Action) (bool, runtime.Object, error) {
		return true, nil, conflict
	})
	fakeClient.ClearActions()
	return c, fakeClient, func() []string { return DrainEvents(recorder) }
}

func TestSync_whenParentUpdateConflicts_returnsConflictErrorAndSkipsChildren(t *testing.T) {
	c, fakeClient, drainEvents := newUpdateConflictTestController(t)

	err := c.sync(context.TODO(), defaultTestKey)

	assert.ErrorIs(t, err, ErrParentUpdateConflict)
	assert.True(t, apierrors.IsConflict(err))
	assert.Empty(t, ActionsWithVerb(fakeClient, "create"))
	assert.Equal(t, 0, CountEvents(drainEvents(), events.ReasonSyncError))
}

// TestProcessNextWorkItem_whenParentUpdateConflicts_requeuesWithoutErrorHandler
// tests that a parent update conflict requeues the parent with backoff and
// does not report the conflict to the error handlers of utilruntime.
// Do not call t.Parallel in this test. CountHandledErrors replaces global
// error handlers.
func TestProcessNextWorkItem_whenParentUpdateConflicts_requeuesWithoutErrorHandler(t *testing.T) {
	c, fakeClient, _ := newUpdateConflictTestController(t)
	c.queue.Add(defaultTestKey)
	handledErrors := CountHandledErrors(t)

	c.processNextWorkItem(context.TODO())

	assert.NotEmpty(t, ActionsWithVerb(fakeClient, "update"))
	assert.Empty(t, ActionsWithVerb(fakeClient, "create"))
	assert.Equal(t, 1, c.queue.NumRequeues(defaultTestKey))
	assert.Zero(t, handledErrors.Load())
}
