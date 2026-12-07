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
	"fmt"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
)

const (
	statusKey   = "status"
	metadataKey = "metadata"
)

// metadataKeysIgnoredOnStatusChange are the metadata keys that the API server
// changes on each write. A status write changes only these keys.
var metadataKeysIgnoredOnStatusChange = map[string]bool{
	"resourceVersion": true,
	"managedFields":   true,
}

// OnlyStatusChanged returns true if old and cur are different only in
// status, metadata.resourceVersion, and metadata.managedFields.
//
// The function does not use metadata.generation to find a spec change,
// because some kinds, for example ConfigMap, do not have it. The function
// does not copy the objects, because it runs for each update of a watched
// resource.
func OnlyStatusChanged(old, cur *unstructured.Unstructured) bool {
	if old == nil || cur == nil {
		return false
	}
	if !equalExceptKeys(old.Object, cur.Object, map[string]bool{statusKey: true, metadataKey: true}) {
		return false
	}
	oldMetadata, oldOK := old.Object[metadataKey].(map[string]interface{})
	curMetadata, curOK := cur.Object[metadataKey].(map[string]interface{})
	if !oldOK || !curOK {
		return false
	}
	return equalExceptKeys(oldMetadata, curMetadata, metadataKeysIgnoredOnStatusChange)
}

// equalExceptKeys returns true if left and right have the same keys and the
// same values, if you do not include the keys in ignored.
func equalExceptKeys(left, right map[string]interface{}, ignored map[string]bool) bool {
	if countKeysExcept(left, ignored) != countKeysExcept(right, ignored) {
		return false
	}
	for key, leftValue := range left {
		if ignored[key] {
			continue
		}
		rightValue, found := right[key]
		if !found || !DeepEqual(leftValue, rightValue) {
			return false
		}
	}
	return true
}

func countKeysExcept(object map[string]interface{}, ignored map[string]bool) int {
	count := 0
	for key := range object {
		if !ignored[key] {
			count++
		}
	}
	return count
}

// StatusChangeRule is the part of a child rule that IgnoresStatusChanges
// reads.
type StatusChangeRule struct {
	Rule                v1alpha1.ResourceRule
	IgnoreStatusChanges *bool
}

// IgnoresStatusChanges returns true if each rule for gvr has
// ignoreStatusChanges set to true. Each controller has one update handler for
// each resource. Thus, two rules of one controller for the same resource use
// the same handler. If one rule for gvr does not set the field, that
// rule must get the status changes. Thus, the function returns false.
func IgnoresStatusChanges(gvr schema.GroupVersionResource, rules []StatusChangeRule) bool {
	found := false
	for _, rule := range rules {
		if !RuleMatchesResource(rule.Rule, gvr) {
			continue
		}
		if rule.IgnoreStatusChanges == nil || !*rule.IgnoreStatusChanges {
			return false
		}
		found = true
	}
	return found
}

// RuleMatchesResource returns true if rule is for gvr. It returns false if the
// apiVersion of rule is not valid.
func RuleMatchesResource(rule v1alpha1.ResourceRule, gvr schema.GroupVersionResource) bool {
	groupVersion, err := schema.ParseGroupVersion(rule.APIVersion)
	return err == nil && groupVersion.WithResource(rule.Resource) == gvr
}

// NewChildUpdateHandler returns an informer update handler for a child
// resource. The handler calls onChange for each real update. It does not call
// onChange when the resourceVersion did not change, for example on a resync.
// If ignoreStatusChanges is true, it also does not call onChange when only the
// status changed.
//
// The informer of a child resource watches all objects of that resource in the
// cluster. Some of these objects do not have a parent of this controller.
// Because of this, the handler logs an ignored status change only if
// hasKnownParent returns true for the child. The handler calls hasKnownParent
// only if the logger writes messages at level 5.
func NewChildUpdateHandler(
	ignoreStatusChanges bool,
	onChange func(obj interface{}),
	hasKnownParent func(child *unstructured.Unstructured) bool,
	logger logr.Logger,
) func(old, cur interface{}) {
	return func(old, cur interface{}) {
		oldChild, oldOK := old.(*unstructured.Unstructured)
		curChild, curOK := cur.(*unstructured.Unstructured)
		if !oldOK || !curOK {
			utilruntime.HandleError(fmt.Errorf("ignore a child update with an unexpected object type: old %T, cur %T", old, cur))
			return
		}
		// A resync or a relist gives the same object again. The parent resync
		// is sufficient, thus ignore it.
		if oldChild.GetResourceVersion() == curChild.GetResourceVersion() {
			return
		}
		if ignoreStatusChanges && OnlyStatusChanged(oldChild, curChild) {
			if debugLogger := logger.V(5); debugLogger.Enabled() && hasKnownParent(curChild) {
				debugLogger.Info("Ignore a status change of a child", "kind", curChild.GetKind(), "namespace", curChild.GetNamespace(), "name", curChild.GetName())
			}
			return
		}
		// Treat an update as a create. A level-triggered controller does not
		// use the old state.
		onChange(cur)
	}
}
