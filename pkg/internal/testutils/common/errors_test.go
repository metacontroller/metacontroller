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
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
)

// TestCountHandledErrors_whenErrorIsHandled_countsErrorAndRestoresHandlers
// uses a subtest, so the cleanup of the helper runs before the last checks.
func TestCountHandledErrors_whenErrorIsHandled_countsErrorAndRestoresHandlers(t *testing.T) {
	original := utilruntime.ErrorHandlers
	var count *atomic.Int32

	t.Run("count", func(t *testing.T) {
		count = CountHandledErrors(t)
		utilruntime.HandleError(errors.New("test error"))
	})

	require.NotNil(t, count)
	assert.Equal(t, int32(1), count.Load())
	assert.Len(t, utilruntime.ErrorHandlers, len(original))
	assert.True(t, errorHandlersMu.TryLock(), "the lock must be free after the test")
	errorHandlersMu.Unlock()
}
