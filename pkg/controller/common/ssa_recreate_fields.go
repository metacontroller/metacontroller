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
	"encoding/json"
	"strconv"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8sjson "k8s.io/apimachinery/pkg/util/json"
)

type managedFieldTree map[string]managedFieldTree

// recreateOwnedProjection includes the owned field paths and their values.
// An empty projection means the manager owns no fields at this API version.
// The function returns false if it cannot read the managed fields.
func recreateOwnedProjection(obj *unstructured.Unstructured, manager string) (string, bool) {
	entries := obj.GetManagedFields()
	for _, entry := range entries {
		if entry.Manager != manager || entry.Operation != metav1.ManagedFieldsOperationApply ||
			entry.Subresource != "" || entry.FieldsV1 == nil || entry.APIVersion != obj.GetAPIVersion() {
			continue
		}
		var fields managedFieldTree
		if err := json.Unmarshal(entry.FieldsV1.GetRawBytes(), &fields); err != nil || len(fields) == 0 {
			return "", false
		}
		delete(fields, "f:status")
		metadata := fields["f:metadata"]
		for _, name := range objectMetaSystemFields {
			delete(metadata, "f:"+name)
		}
		annotations := metadata["f:annotations"]
		if _, ok := annotations["f:"+recreateBaselineAnnotation]; ok {
			delete(annotations, "f:"+recreateBaselineAnnotation)
			if len(annotations) == 0 {
				delete(metadata, "f:annotations")
			}
		}
		if len(fields) == 0 {
			return "", false
		}

		var otherOwners []managedFieldTree
		for _, other := range entries {
			if other.Subresource != "" || other.FieldsV1 == nil || other.APIVersion != entry.APIVersion ||
				(other.Manager == manager && other.Operation == metav1.ManagedFieldsOperationApply) {
				continue
			}
			var otherFields managedFieldTree
			if json.Unmarshal(other.FieldsV1.GetRawBytes(), &otherFields) == nil {
				otherOwners = append(otherOwners, otherFields)
			}
		}
		projected, ok := projectManagedFields(fields, sanitizeForSSACompare(obj).Object, true, otherOwners)
		if !ok {
			return "", false
		}
		data, err := json.Marshal(projected)
		if err != nil {
			return "", false
		}

		return fingerprint(data), true
	}
	return "", true
}

// projectManagedFields selects values by the FieldsV1 paths. An empty node
// owns the value at its path. A "." entry owns only the presence of the
// enclosing map or list item. Other managers can own fields below that item.
func projectManagedFields(fields managedFieldTree, node any, present bool, otherOwners []managedFieldTree) (any, bool) {
	switch {
	case fields == nil:
		return nil, false
	case len(fields) == 0:
		// Include presence so a missing field differs from a field set to null.
		return []any{present, withoutManagedDescendants(node, otherOwners)}, true
	}
	result := make(map[string]any, len(fields))
	for element, children := range fields {
		if element == "." && children != nil && len(children) == 0 {
			result[element] = present
			continue
		}
		canonical, value, found, ok := selectManagedField(element, node)
		if !ok {
			return nil, false
		}
		if _, duplicate := result[canonical]; duplicate {
			return nil, false
		}
		var nextOwners []managedFieldTree
		for _, owner := range otherOwners {
			if next := owner[element]; len(next) != 0 {
				nextOwners = append(nextOwners, next)
			}
		}
		result[canonical], ok = projectManagedFields(children, value, found, nextOwners)
		if !ok {
			return nil, false
		}
	}
	return result, true
}

func withoutManagedDescendants(node any, owners []managedFieldTree) any {
	if len(owners) == 0 {
		return node
	}
	switch value := node.(type) {
	case map[string]any:
		result := make(map[string]any, len(value))
		for key, child := range value {
			var children []managedFieldTree
			for _, owner := range owners {
				if fields := owner["f:"+key]; fields != nil {
					children = append(children, fields)
				}
			}
			if filtered, keep := withoutManagedValue(child, children); keep {
				result[key] = filtered
			}
		}
		return result
	case []any:
		indexOwners := make(map[int][]managedFieldTree)
		for _, owner := range owners {
			for selector, fields := range owner {
				if fields == nil {
					continue
				}
				index, found := managedListIndex(selector, value)
				if found {
					indexOwners[index] = append(indexOwners[index], fields)
				}
			}
		}
		result := make([]any, 0, len(value))
		for i, child := range value {
			if filtered, keep := withoutManagedValue(child, indexOwners[i]); keep {
				result = append(result, filtered)
			}
		}
		return result
	default:
		return node
	}
}

func withoutManagedValue(value any, owners []managedFieldTree) (any, bool) {
	var ownsPresence bool
	for _, owner := range owners {
		if len(owner) == 0 {
			return nil, false
		}
		if _, ok := owner["."]; ok {
			ownsPresence = true
		}
	}
	filtered := withoutManagedDescendants(value, owners)
	switch item := filtered.(type) {
	case map[string]any:
		return item, len(item) != 0 || !ownsPresence
	case []any:
		return item, len(item) != 0 || !ownsPresence
	default:
		return filtered, true
	}
}

func managedListIndex(selector string, list []any) (int, bool) {
	kind, value, ok := strings.Cut(selector, ":")
	if !ok {
		return 0, false
	}
	switch kind {
	case "i":
		index, err := strconv.Atoi(value)
		return index, err == nil && index >= 0 && index < len(list)
	case "k", "v":
		_, index, valid := selectManagedListIndex(kind, value, list)
		return index, valid && index >= 0
	default:
		return 0, false
	}
}

// selectManagedField resolves a field name or a list selector. It also
// normalizes list selectors so that JSON formatting does not affect the hash.
func selectManagedField(path string, node any) (string, any, bool, bool) {
	kind, key, ok := strings.Cut(path, ":")
	if !ok {
		return "", nil, false, false
	}
	switch kind {
	case "f":
		object, _ := node.(map[string]any)
		value, found := object[key]
		return path, value, found, true
	case "i":
		index, err := strconv.Atoi(key)
		if err != nil || index < 0 {
			return "", nil, false, false
		}
		items, _ := node.([]any)
		if index >= len(items) {
			return path, nil, false, true
		}
		return path, items[index], true, true
	case "k", "v":
		return selectManagedListItem(kind, key, node)
	default:
		return "", nil, false, false
	}
}

func selectManagedListItem(kind, key string, node any) (string, any, bool, bool) {
	items, _ := node.([]any)
	path, index, valid := selectManagedListIndex(kind, key, items)
	if !valid || index < 0 {
		return path, nil, false, valid
	}
	return path, items[index], true, true
}

func selectManagedListIndex(kind, key string, items []any) (string, int, bool) {
	var selector any
	if err := k8sjson.Unmarshal([]byte(key), &selector); err != nil {
		return "", -1, false
	}
	match := func(item any) bool { return DeepEqual(selector, item) }
	if kind == "k" {
		keys, ok := selector.(map[string]any)
		if !ok || len(keys) == 0 {
			return "", -1, false
		}
		match = func(item any) bool {
			fields, _ := item.(map[string]any)
			for key, expected := range keys {
				value, exists := fields[key]
				if !exists || !DeepEqual(expected, value) {
					return false
				}
			}
			return true
		}
	}
	canonical, err := json.Marshal(selector)
	if err != nil {
		return "", -1, false
	}
	found := -1
	for index, item := range items {
		if match(item) {
			if found >= 0 {
				return "", -1, false
			}
			found = index
		}
	}
	return kind + ":" + string(canonical), found, true
}
