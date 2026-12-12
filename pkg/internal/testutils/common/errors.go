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
	"sync"
	"sync/atomic"
	"testing"

	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
)

// errorHandlersMu makes sure that only one test at a time replaces the error
// handlers of utilruntime.
var errorHandlersMu sync.Mutex

// CountHandledErrors replaces the error handlers of utilruntime with a
// counter for the duration of the test. It returns the counter. It keeps a
// lock until the test ends, so two tests in one package cannot replace the
// handlers at the same time.
// Do not call t.Parallel in a test that uses this helper. The handlers are
// global, so a parallel test can change the counter.
func CountHandledErrors(t *testing.T) *atomic.Int32 {
	t.Helper()
	errorHandlersMu.Lock()
	count := &atomic.Int32{}
	original := utilruntime.ErrorHandlers
	utilruntime.ErrorHandlers = []utilruntime.ErrorHandler{
		func(context.Context, error, string, ...interface{}) { count.Add(1) },
	}
	t.Cleanup(func() {
		utilruntime.ErrorHandlers = original
		errorHandlersMu.Unlock()
	})
	return count
}

// RecordHandledErrors replaces the error handlers of utilruntime for the
// duration of the test. It returns a function that gives the messages of the
// errors that the handlers got. The rules of CountHandledErrors apply.
func RecordHandledErrors(t *testing.T) func() []string {
	t.Helper()
	errorHandlersMu.Lock()
	var mu sync.Mutex
	var messages []string
	original := utilruntime.ErrorHandlers
	utilruntime.ErrorHandlers = []utilruntime.ErrorHandler{
		func(_ context.Context, err error, _ string, _ ...interface{}) {
			mu.Lock()
			defer mu.Unlock()
			messages = append(messages, err.Error())
		},
	}
	t.Cleanup(func() {
		utilruntime.ErrorHandlers = original
		errorHandlersMu.Unlock()
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, messages...)
	}
}
