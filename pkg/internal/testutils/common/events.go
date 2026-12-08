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
	"strings"

	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
	"k8s.io/client-go/tools/record"
)

// DrainEvents removes all events from the recorder and returns them.
func DrainEvents(recorder *record.FakeRecorder) []string {
	var result []string
	for {
		select {
		case event := <-recorder.Events:
			result = append(result, event)
		default:
			return result
		}
	}
}

// CountEvents returns the number of events with the given reason.
func CountEvents(events []string, reason string) int {
	count := 0
	for _, event := range events {
		if strings.Contains(event, " "+reason+" ") {
			count++
		}
	}
	return count
}

// ActionsWithVerb returns the actions of the fake client with the given verb.
// It returns the actions on all objects.
func ActionsWithVerb(fakeClient *fake.FakeDynamicClient, verb string) []clientgotesting.Action {
	var result []clientgotesting.Action
	for _, action := range fakeClient.Actions() {
		if action.GetVerb() == verb {
			result = append(result, action)
		}
	}
	return result
}
