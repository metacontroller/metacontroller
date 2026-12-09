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

package object

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetCondition_whenConditionExists_replacesConditionAndKeepsOthers(t *testing.T) {
	status := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": "Updated", "status": "True", "reason": "OnLatestRevision"},
			map[string]interface{}{"type": "Other", "status": "True"},
		},
	}

	err := SetCondition(status, &StatusCondition{Type: "Updated", Status: "False", Reason: "RolloutWaiting", Message: "waiting"})

	require.NoError(t, err)
	assert.Equal(t, []interface{}{
		map[string]interface{}{"type": "Updated", "status": "False", "reason": "RolloutWaiting", "message": "waiting"},
		map[string]interface{}{"type": "Other", "status": "True"},
	}, status["conditions"])
}

func TestSetCondition_whenConditionIsMissing_appendsCondition(t *testing.T) {
	status := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": "Other", "status": "True"},
		},
	}

	err := SetCondition(status, &StatusCondition{Type: "Updated", Status: "True"})

	require.NoError(t, err)
	assert.Equal(t, []interface{}{
		map[string]interface{}{"type": "Other", "status": "True"},
		map[string]interface{}{"type": "Updated", "status": "True"},
	}, status["conditions"])
}

func TestSetCondition_whenConditionHasOtherFields_keepsThem(t *testing.T) {
	status := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{
				"type":               "Updated",
				"status":             "True",
				"reason":             "OnLatestRevision",
				"message":            "old message",
				"lastTransitionTime": "2026-01-01T00:00:00Z",
			},
		},
	}

	err := SetCondition(status, &StatusCondition{Type: "Updated", Status: "True", Reason: "RolloutWaiting"})

	require.NoError(t, err)
	assert.Equal(t, []interface{}{
		map[string]interface{}{
			"type":               "Updated",
			"status":             "True",
			"reason":             "RolloutWaiting",
			"lastTransitionTime": "2026-01-01T00:00:00Z",
		},
	}, status["conditions"])
}

func TestSetCondition_whenStatusChanges_setsLastTransitionTime(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	status := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{
				"type":               "Updated",
				"status":             "True",
				"reason":             "OnLatestRevision",
				"lastTransitionTime": "2026-01-01T00:00:00Z",
			},
		},
	}

	err := SetCondition(status, &StatusCondition{Type: "Updated", Status: "False", Reason: "RolloutWaiting"})

	require.NoError(t, err)
	assert.Equal(t, []interface{}{
		map[string]interface{}{
			"type":               "Updated",
			"status":             "False",
			"reason":             "RolloutWaiting",
			"lastTransitionTime": "2026-02-03T04:05:06Z",
		},
	}, status["conditions"])
}
