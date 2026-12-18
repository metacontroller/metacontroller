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
	"maps"

	v1 "metacontroller/pkg/controller/composite/api/v1"
	dynamicobject "metacontroller/pkg/dynamic/object"
	"metacontroller/pkg/logging"

	"k8s.io/apimachinery/pkg/runtime"
)

// setUpdatedCondition sets the condition in the status of the latest
// revision. It compares the condition with the condition in the stored
// parent, so that lastTransitionTime changes only when the status changes.
// The stored parent comes from the informer cache. Thus it also keeps the
// condition in the sync result. The status update compares the condition
// again with the live parent. See withLiveUpdatedCondition.
func setUpdatedCondition(latest *parentRevision, condition *dynamicobject.StatusCondition) error {
	// The hook can return "status": null. updateParentStatus writes a nil
	// status as an empty status. Thus start from an empty status here.
	if latest.syncResult.Status == nil {
		latest.syncResult.Status = make(map[string]interface{})
	}
	// Keep a copy of the hook status before the rollout changes it. Copy
	// the "conditions" list too, so that the copy does not depend on how
	// SetConditionSince changes the list.
	hookStatus := maps.Clone(latest.syncResult.Status)
	if conditions, ok := hookStatus["conditions"]; ok {
		hookStatus["conditions"] = runtime.DeepCopyJSONValue(conditions)
	}
	latest.syncResult.UpdatedCondition = &v1.RolloutCondition{
		Condition:  condition,
		HookStatus: hookStatus,
	}
	stored, _ := latest.parent.Object["status"].(map[string]interface{})
	return dynamicobject.SetConditionSince(latest.syncResult.Status, stored, condition)
}

// withLiveUpdatedCondition returns the status to write to the parent. live is
// the status of the parent from the API server. The rollout compared the
// condition Updated with the parent from the informer cache, and the cache
// can be old. Thus compare the condition again with the live status. Then
// lastTransitionTime stays if the live condition has the same status. If the
// live status has no condition Updated, compare with the condition in the
// hook response.
// The status update can try again after a Conflict error with a new live
// status. Thus change a copy of status, not status.
func withLiveUpdatedCondition(status map[string]interface{}, live interface{}, updated *v1.RolloutCondition) map[string]interface{} {
	if updated == nil {
		return status
	}
	stored, _ := live.(map[string]interface{})
	liveCondition, err := dynamicobject.GetStatusCondition(map[string]interface{}{"status": stored}, updated.Condition.Type)
	if err == nil && liveCondition == nil {
		stored = updated.HookStatus
	}
	// SetConditionSince replaces only the top-level "conditions" field.
	// A shallow copy is sufficient.
	result := maps.Clone(status)
	if err := dynamicobject.SetConditionSince(result, stored, updated.Condition); err != nil {
		// The rollout already set the condition in this status with no
		// error. If an error occurs, keep the status of the rollout.
		logging.Logger.V(4).Info("Can't compare condition Updated with the live parent", "error", err)
		return status
	}
	return result
}
