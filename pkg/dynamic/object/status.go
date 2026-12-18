/*
Copyright 2018 Google Inc.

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
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// now returns the current time. Tests replace it.
var now = time.Now

type StatusCondition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

func (c *StatusCondition) Object() map[string]interface{} {
	obj := map[string]interface{}{
		"type":   c.Type,
		"status": c.Status,
	}
	if c.Reason != "" {
		obj["reason"] = c.Reason
	}
	if c.Message != "" {
		obj["message"] = c.Message
	}
	return obj
}

func NewStatusCondition(obj map[string]interface{}) *StatusCondition {
	cond := &StatusCondition{}
	if ctype, ok := obj["type"].(string); ok {
		cond.Type = ctype
	}
	if cstatus, ok := obj["status"].(string); ok {
		cond.Status = cstatus
	}
	if creason, ok := obj["reason"].(string); ok {
		cond.Reason = creason
	}
	if cmessage, ok := obj["message"].(string); ok {
		cond.Message = cmessage
	}
	return cond
}

func GetStatusCondition(obj map[string]interface{}, conditionType string) (*StatusCondition, error) {
	conditions, found, err := unstructured.NestedSlice(obj, "status", "conditions")
	if !found || err != nil {
		return nil, err
	}
	for _, item := range conditions {
		if obj, ok := item.(map[string]interface{}); ok {
			if ctype, ok := obj["type"].(string); ok && ctype == conditionType {
				return NewStatusCondition(obj), nil
			}
		}
	}
	return nil, nil
}

// SetCondition sets the condition in status. If status has a condition of the
// same type, SetCondition changes it. Otherwise, it adds the condition.
func SetCondition(status map[string]interface{}, condition *StatusCondition) error {
	return SetConditionSince(status, nil, condition)
}

// SetConditionSince is SetCondition, but it compares the condition with the
// condition of the same type in stored. Stored is the status that the API
// server has now. It can be nil.
//
// Status usually comes from a hook response. The hook can return a condition
// that is different from the stored condition. Thus, if stored has the
// condition, SetConditionSince uses it to decide if the status changes. If
// the status does not change, it keeps lastTransitionTime of the stored
// condition. Then a sync that does not change the status does not change the
// object.
func SetConditionSince(status, stored map[string]interface{}, condition *StatusCondition) error {
	// A nil map has no place for the condition, and a write to it panics.
	// The caller must give an empty map for an empty status.
	if status == nil {
		return fmt.Errorf("can't set condition %v: status is nil", condition.Type)
	}
	conditions, found, err := unstructured.NestedSlice(status, "conditions")
	if err != nil {
		return err
	}
	// If the condition is already there, update it.
	if found {
		for i, item := range conditions {
			if cobj, ok := item.(map[string]interface{}); ok {
				if ctype, ok := cobj["type"].(string); ok && ctype == condition.Type {
					// Change only the fields of StatusCondition. Keep other
					// fields, for example lastTransitionTime from the hook.
					// If the status changes and the condition has
					// lastTransitionTime, set it to the current time.
					// NestedSlice returns a copy. Write the changed copy back.
					if _, ok := cobj["lastTransitionTime"]; ok {
						setLastTransitionTime(cobj, findCondition(stored, condition.Type), condition.Status)
					}
					delete(cobj, "reason")
					delete(cobj, "message")
					for key, value := range condition.Object() {
						cobj[key] = value
					}
					conditions[i] = cobj
					return unstructured.SetNestedSlice(status, conditions, "conditions")
				}
			}
		}
	}
	// The condition wasn't found. Append it.
	conditions = append(conditions, condition.Object())
	if err := unstructured.SetNestedField(status, conditions, "conditions"); err != nil {
		return err
	}
	return nil
}

// setLastTransitionTime sets lastTransitionTime of cobj for the new status.
// If stored is nil, it compares with the status in cobj.
func setLastTransitionTime(cobj, stored map[string]interface{}, status string) {
	if stored == nil {
		if cobj["status"] != status {
			cobj["lastTransitionTime"] = now().UTC().Format(time.RFC3339)
		}
		return
	}
	if stored["status"] != status {
		cobj["lastTransitionTime"] = now().UTC().Format(time.RFC3339)
		return
	}
	if storedTime, ok := stored["lastTransitionTime"]; ok {
		cobj["lastTransitionTime"] = storedTime
	}
}

// findCondition returns the condition of the type in status, or nil.
func findCondition(status map[string]interface{}, conditionType string) map[string]interface{} {
	if status == nil {
		return nil
	}
	conditions, ok := status["conditions"].([]interface{})
	if !ok {
		return nil
	}
	for _, item := range conditions {
		if cobj, ok := item.(map[string]interface{}); ok && cobj["type"] == conditionType {
			return cobj
		}
	}
	return nil
}

func SetStatusCondition(obj map[string]interface{}, condition *StatusCondition) error {
	status, found, err := unstructured.NestedMap(obj, "status")
	if err != nil {
		return err
	}
	if !found {
		status = make(map[string]interface{})
	}
	if err = SetCondition(status, condition); err != nil {
		return err
	}
	if err := unstructured.SetNestedField(obj, status, "status"); err != nil {
		return err
	}
	return nil
}

func GetObservedGeneration(obj map[string]interface{}) (int64, bool, error) {
	return unstructured.NestedInt64(obj, "status", "observedGeneration")
}
