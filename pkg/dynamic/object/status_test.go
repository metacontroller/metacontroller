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

// The hook can return a condition that is different from the stored
// condition. If the stored status does not change, the stored
// lastTransitionTime stays.
func TestSetConditionSince_whenStoredStatusIsSame_keepsStoredLastTransitionTime(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	status := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": "Updated", "status": "True", "lastTransitionTime": "2026-01-01T00:00:00Z"},
		},
	}
	stored := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": "Updated", "status": "False", "lastTransitionTime": "2026-01-02T00:00:00Z"},
		},
	}

	err := SetConditionSince(status, stored, &StatusCondition{Type: "Updated", Status: "False", Reason: "RolloutWaiting"})

	require.NoError(t, err)
	assert.Equal(t, []interface{}{
		map[string]interface{}{
			"type":               "Updated",
			"status":             "False",
			"reason":             "RolloutWaiting",
			"lastTransitionTime": "2026-01-02T00:00:00Z",
		},
	}, status["conditions"])
}

// If the stored status is different, the status changes. The hook can
// return the new status already, but lastTransitionTime is the current time.
func TestSetConditionSince_whenStoredStatusIsDifferent_setsLastTransitionTime(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	status := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": "Updated", "status": "False", "lastTransitionTime": "2026-01-01T00:00:00Z"},
		},
	}
	stored := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": "Updated", "status": "True", "lastTransitionTime": "2026-01-02T00:00:00Z"},
		},
	}

	err := SetConditionSince(status, stored, &StatusCondition{Type: "Updated", Status: "False", Reason: "RolloutWaiting"})

	require.NoError(t, err)
	assert.Equal(t, "2026-02-03T04:05:06Z", status["conditions"].([]interface{})[0].(map[string]interface{})["lastTransitionTime"])
}

// The stored condition has the same status, but no lastTransitionTime. The
// value from the hook stays.
func TestSetConditionSince_whenStoredConditionHasNoLastTransitionTime_keepsHookValue(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	status := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": "Updated", "status": "True", "lastTransitionTime": "2026-01-01T00:00:00Z"},
		},
	}
	stored := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": "Updated", "status": "False"},
		},
	}

	err := SetConditionSince(status, stored, &StatusCondition{Type: "Updated", Status: "False"})

	require.NoError(t, err)
	assert.Equal(t, "2026-01-01T00:00:00Z", status["conditions"].([]interface{})[0].(map[string]interface{})["lastTransitionTime"])
}

// The stored status has no condition of the type. The function compares the
// status with the condition in the hook response.
func TestSetConditionSince_whenStoredHasNoCondition_comparesWithHookCondition(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	stored := map[string]interface{}{
		"conditions": []interface{}{
			map[string]interface{}{"type": "Other", "status": "True"},
		},
	}
	for _, tt := range []struct {
		hookStatus string
		want       string
	}{
		{hookStatus: "False", want: "2026-01-01T00:00:00Z"},
		{hookStatus: "True", want: "2026-02-03T04:05:06Z"},
	} {
		status := map[string]interface{}{
			"conditions": []interface{}{
				map[string]interface{}{"type": "Updated", "status": tt.hookStatus, "lastTransitionTime": "2026-01-01T00:00:00Z"},
			},
		}

		err := SetConditionSince(status, stored, &StatusCondition{Type: "Updated", Status: "False"})

		require.NoError(t, err)
		assert.Equal(t, tt.want, status["conditions"].([]interface{})[0].(map[string]interface{})["lastTransitionTime"], "hook status %s", tt.hookStatus)
	}
}

// A nil status has no place for the condition. The function must return an
// error. It must not panic.
func TestSetConditionSince_whenStatusIsNil_returnsError(t *testing.T) {
	var status map[string]interface{}

	err := SetConditionSince(status, nil, &StatusCondition{Type: "Updated", Status: "True"})

	require.Error(t, err)
}
