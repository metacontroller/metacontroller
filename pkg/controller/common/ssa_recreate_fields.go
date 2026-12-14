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
	"maps"
	"slices"
	"strconv"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8sjson "k8s.io/apimachinery/pkg/util/json"
)

type managedFieldTree map[string]managedFieldTree

const maxRecreateCollectionDigests = 64

type recreateCollectionProjection struct {
	digest   string
	granular bool
}

type recreateFieldProjection struct {
	fields      string
	collections []recreateCollectionProjection
}

func (p recreateFieldProjection) collectionDigests() string {
	var result strings.Builder
	result.Grow(recreateDigestSize * len(p.collections))
	for _, collection := range p.collections {
		result.WriteString(collection.digest)
	}
	return result.String()
}

func (p recreateFieldProjection) matches(fields, collections string) bool {
	if p.fields != fields || len(collections) != recreateDigestSize*len(p.collections) {
		return false
	}
	for i, collection := range p.collections {
		if !collection.granular && collection.digest != collections[i*recreateDigestSize:(i+1)*recreateDigestSize] {
			return false
		}
	}
	return true
}

// recreateOwnedProjection includes the owned field paths and their values.
// An empty projection means the manager owns no fields at this API version.
// The function returns false if it cannot read the managed fields.
func recreateOwnedProjection(obj *unstructured.Unstructured, manager string) (recreateFieldProjection, bool) {
	entries := obj.GetManagedFields()
	for _, entry := range entries {
		if entry.Manager != manager || entry.Operation != metav1.ManagedFieldsOperationApply ||
			entry.Subresource != "" || entry.FieldsV1 == nil || entry.APIVersion != obj.GetAPIVersion() {
			continue
		}
		var fields managedFieldTree
		if err := json.Unmarshal(entry.FieldsV1.GetRawBytes(), &fields); err != nil || len(fields) == 0 {
			return recreateFieldProjection{}, false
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
			return recreateFieldProjection{}, false
		}

		var otherOwners []managedFieldTree
		for _, other := range entries {
			if other.Subresource != "" || other.FieldsV1 == nil ||
				(other.Manager == manager && other.Operation == metav1.ManagedFieldsOperationApply && other.APIVersion == entry.APIVersion) {
				continue
			}
			var otherFields managedFieldTree
			if json.Unmarshal(other.FieldsV1.GetRawBytes(), &otherFields) == nil {
				otherOwners = append(otherOwners, otherFields)
			}
		}
		collections := make(map[string]recreateCollectionProjection)
		projected, ok := projectManagedFields(fields, sanitizeForSSACompare(obj).Object, true, otherOwners, nil, collections)
		if !ok {
			return recreateFieldProjection{}, false
		}
		data, err := json.Marshal(projected)
		if err != nil {
			return recreateFieldProjection{}, false
		}

		result := recreateFieldProjection{fields: fingerprint(data)}
		for _, path := range slices.Sorted(maps.Keys(collections)) {
			result.collections = append(result.collections, collections[path])
		}
		return result, true
	}
	return recreateFieldProjection{}, true
}

// projectManagedFields selects values by the FieldsV1 paths. An empty node
// owns the value at its path. A "." entry owns only the presence of the
// enclosing map or list item. Other managers can own fields below that item.
func projectManagedFields(fields managedFieldTree, node any, present bool, otherOwners []managedFieldTree, path []string, collections map[string]recreateCollectionProjection) (any, bool) {
	switch {
	case fields == nil:
		return nil, false
	case len(fields) == 0:
		return projectManagedLeaf(node, present, otherOwners, path, collections)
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
		result[canonical], ok = projectManagedFields(children, value, found, nextOwners, append(path, canonical), collections)
		if !ok {
			return nil, false
		}
	}
	return result, true
}

// projectManagedLeaf hashes collections separately. A descendant path owned
// by another manager identifies a granular collection, even if admission
// added fields before the other manager owned them. An atomic collection
// owns its entire value. If versions rename paths, only paths that resolve
// against the current object supply evidence of descendant ownership.
func projectManagedLeaf(node any, present bool, otherOwners []managedFieldTree, path []string, collections map[string]recreateCollectionProjection) (any, bool) {
	var kind string
	switch node.(type) {
	case map[string]any:
		kind = "map"
	case []any:
		kind = "list"
	default:
		// Record presence so that an absent field differs from a null field.
		return []any{"value", present, node}, true
	}
	if len(collections) == maxRecreateCollectionDigests {
		return nil, false
	}
	value, err := json.Marshal(node)
	if err != nil {
		return nil, false
	}
	key, err := json.Marshal(path)
	if err != nil {
		return nil, false
	}
	collections[string(key)] = recreateCollectionProjection{
		digest: fingerprint(value), granular: hasManagedDescendant(otherOwners, node),
	}
	return []any{kind, present}, true
}

func hasManagedDescendant(otherOwners []managedFieldTree, node any) bool {
	for _, owner := range otherOwners {
		for path := range owner {
			if _, _, found, valid := selectManagedField(path, node); found && valid {
				return true
			}
		}
	}
	return false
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
	var selector any
	if err := k8sjson.Unmarshal([]byte(key), &selector); err != nil {
		return "", nil, false, false
	}
	match := func(item any) bool { return DeepEqual(selector, item) }
	if kind == "k" {
		keys, ok := selector.(map[string]any)
		if !ok || len(keys) == 0 {
			return "", nil, false, false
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
		return "", nil, false, false
	}
	var value any
	found := false
	items, _ := node.([]any)
	for _, item := range items {
		if match(item) {
			if found {
				return "", nil, false, false
			}
			found = true
			value = item
		}
	}
	return kind + ":" + string(canonical), value, found, true
}
