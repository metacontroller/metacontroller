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
	"encoding/json"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"

	"github.com/cespare/xxhash/v2"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// addControllerRef adds a controller reference to the parent in obj, if obj
// does not have it.
func addControllerRef(parent, obj *unstructured.Unstructured) {
	controllerRef := MakeControllerRef(parent)
	ownerRefs := obj.GetOwnerReferences()
	for _, ref := range ownerRefs {
		if ref.UID == controllerRef.UID {
			return // already owned
		}
	}
	ownerRefs = append(ownerRefs, *controllerRef)
	obj.SetOwnerReferences(ownerRefs)
}

// ssaApplyData returns the object that server-side apply sends for desired,
// its JSON, and the hash of the JSON. The hash is the key in lastUpdatedCache.
// The function does not change desired.
func ssaApplyData(desired *unstructured.Unstructured) (*unstructured.Unstructured, []byte, uint64, error) {
	sanitized := sanitizeForSSACompare(desired)
	data, err := json.Marshal(sanitized)
	if err != nil {
		return nil, nil, 0, err
	}
	return sanitized, data, xxhash.Sum64(data), nil
}

// ChildIsUpToDate returns true if the observed child already matches the
// desired child. A rolling update uses it to find the children that are
// updated. method is the update method of the child kind.
//
// With dynamic apply, the function does a 3-way merge of desired into
// observed and compares the result with observed. It does not use client,
// so client can be nil.
//
// With server-side apply, the child has no last-applied annotation, so a
// 3-way merge always finds a diff. The function first looks in
// lastUpdatedCache. It uses an entry only if all these conditions are true:
//   - The entry has liveMatch.
//   - The entry has the same update method.
//   - The entry matches the observed child and the desired child.
//
// Such an entry shows that the live child matched the same desired child.
// It also shows that the child did not change after that. The applied field
// of an entry is not sufficient. It can stay true after another client
// changed the child.
// If no entry is sufficient and dryRun is true, the function sends a
// server-side apply dry-run request and compares the result with observed.
// If dryRun is false, the function returns false and sends no request.
//
// The function does not store a cache entry after a dry-run. The comparison
// ignores managedFields and the last-applied annotation of dynamic apply. An
// entry would stop ServerSideApply.Apply. Then Apply does not remove the
// annotation and does not take ownership of the fields.
func ChildIsUpToDate(
	ctx context.Context,
	client *dynamicclientset.ResourceClient,
	applyOptions *ApplyOptions,
	method v1alpha1.ChildUpdateMethod,
	parent, observed, desired *unstructured.Unstructured,
	dryRun bool,
) (bool, error) {
	if applyOptions == nil || applyOptions.Strategy != ApplyStrategyServerSideApply {
		updated, err := ApplyUpdate(observed, desired)
		if err != nil {
			return false, err
		}
		return DeepEqual(observed, updated), nil
	}

	// Make the same object that ServerSideApply.Apply sends, so that the
	// hash is the same.
	owned := desired.DeepCopy()
	addControllerRef(parent, owned)
	sanitized, _, desiredHash, err := ssaApplyData(owned)
	if err != nil {
		return false, err
	}
	entry, ok := lastUpdatedCache.Load(lastUpdateCacheKey(client, sanitized))
	if ok && entry.liveMatch && entry.method == method && cacheEntryMatches(entry, observed, desiredHash) {
		return true, nil
	}
	if !dryRun {
		return false, nil
	}

	return ssaDryRunMatches(ctx, client, applyOptions.FieldManager, observed, sanitized)
}
