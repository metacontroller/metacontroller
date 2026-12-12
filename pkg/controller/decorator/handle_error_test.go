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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	cache "k8s.io/client-go/tools/cache"

	"metacontroller/pkg/internal/testutils/common"
)

const objectDataMarker = "marker-in-object-data"

func newSecretWithMarker() *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "credentials"},
		StringData: map[string]string{"password": objectDataMarker},
	}
}

func TestOnChildDelete_whenObjectHasUnexpectedType_reportsTypeOnly(t *testing.T) {
	handledErrors := common.RecordHandledErrors(t)

	(&decoratorController{}).onChildDelete(newSecretWithMarker())

	messages := handledErrors()
	require.Len(t, messages, 1)
	assert.Contains(t, messages[0], "unexpected type *v1.Secret")
	assert.NotContains(t, messages[0], objectDataMarker)
}

func TestOnChildDelete_whenTombstoneHasUnexpectedObject_reportsKeyAndTypeOnly(t *testing.T) {
	handledErrors := common.RecordHandledErrors(t)
	tombstone := cache.DeletedFinalStateUnknown{Key: "default/credentials", Obj: newSecretWithMarker()}

	(&decoratorController{}).onChildDelete(tombstone)

	messages := handledErrors()
	require.Len(t, messages, 1)
	assert.Contains(t, messages[0], `"default/credentials"`)
	assert.Contains(t, messages[0], "*v1.Secret")
	assert.NotContains(t, messages[0], objectDataMarker)
}

func TestEnqueueParentObject_whenKeyIsNotAvailable_reportsTypeOnly(t *testing.T) {
	handledErrors := common.RecordHandledErrors(t)
	obj := struct{ Data string }{Data: objectDataMarker}

	(&decoratorController{}).enqueueParentObject(obj)
	(&decoratorController{}).enqueueParentObjectAfter(obj, 0)

	messages := handledErrors()
	require.Len(t, messages, 2)
	for _, message := range messages {
		assert.Contains(t, message, "of type struct { Data string }")
		assert.NotContains(t, message, objectDataMarker)
	}
}
