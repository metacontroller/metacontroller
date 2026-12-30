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
	dynamicapply "metacontroller/pkg/dynamic/apply"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"

	"github.com/cespare/xxhash/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// addControllerRef makes sure that obj has a controller reference to the
// parent. If obj has an owner reference to the parent with controller set to
// true, the function does not change obj. The function replaces each owner
// reference to the parent without controller set to true with one controller
// reference to the parent (issue 1412). The controller reference goes to the
// position of the first replaced reference. If obj has no owner reference to
// the parent, the function adds the controller reference at the end. The
// function keeps all owner references to other objects.
func addControllerRef(parent, obj *unstructured.Unstructured) {
	controllerRef := MakeControllerRef(parent)
	// GetOwnerReferences returns a new slice, so a change to it does not
	// change obj.
	ownerRefs := obj.GetOwnerReferences()
	for _, ref := range ownerRefs {
		if ref.UID == controllerRef.UID && ref.Controller != nil && *ref.Controller {
			return // already controlled by the parent
		}
	}
	result := make([]metav1.OwnerReference, 0, len(ownerRefs)+1)
	added := false
	for _, ref := range ownerRefs {
		if ref.UID != controllerRef.UID {
			result = append(result, ref)
			continue
		}
		if !added {
			result = append(result, *controllerRef)
			added = true
		}
	}
	if !added {
		result = append(result, *controllerRef)
	}
	obj.SetOwnerReferences(result)
}

// dynamicApplyDesired returns the desired child for the 3-way merge of
// dynamic apply. observed is the live child, or nil for a create.
//
// The 3-way merge takes the controller field of an owner reference from
// desired. It also removes an owner reference that the last-applied
// annotation of observed has and desired does not have. Thus the function
// returns a copy of desired with the controller reference to the parent
// (see addControllerRef) in two cases:
//   - desired has an owner reference to the parent. Else a hook that sets
//     controller to false removes the controller reference (issue 1412).
//   - The last-applied annotation of observed has an owner reference to the
//     parent. Else a hook that no longer returns this owner reference
//     removes the controller reference.
//
// In all other cases, the merge does not change the controller reference,
// and the function returns desired.
func dynamicApplyDesired(parent, observed, desired *unstructured.Unstructured) *unstructured.Unstructured {
	if !hasOwnerRefTo(parent, desired) && !lastAppliedHasOwnerRefTo(parent, observed) {
		return desired
	}
	owned := desired.DeepCopy()
	addControllerRef(parent, owned)
	return owned
}

// hasOwnerRefTo returns true if obj has an owner reference with the UID of
// parent.
func hasOwnerRefTo(parent, obj *unstructured.Unstructured) bool {
	for _, ref := range obj.GetOwnerReferences() {
		if ref.UID == parent.GetUID() {
			return true
		}
	}
	return false
}

// lastAppliedHasOwnerRefTo returns true if the last-applied annotation of
// observed has an owner reference with the UID of parent. It returns false if
// observed is nil or if the annotation is not valid. ApplyUpdate returns the
// error of an annotation that is not valid.
func lastAppliedHasOwnerRefTo(parent, observed *unstructured.Unstructured) bool {
	if observed == nil {
		return false
	}
	lastApplied, err := dynamicapply.GetLastApplied(observed)
	if err != nil || lastApplied == nil {
		return false
	}
	return hasOwnerRefTo(parent, &unstructured.Unstructured{Object: lastApplied})
}

func sanitizeForSSACompare(obj *unstructured.Unstructured) *unstructured.Unstructured {
	c := obj.DeepCopy()

	// Remove metadata fields that are known to be read-only, system fields,
	// so that they don't cause cache misses or SSA conflicts.
	// Remove status because we don't currently support a parent changing status of
	// its children.
	removeSystemFieldsAndStatus(c)

	// prevent setting last applied values in the new object
	nullifyLastAppliedAnnotation(c)
	stripRecreateBaseline(c)

	return c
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
// of an entry alone is not enough. It can stay true after another client
// changed the child.
// If no entry is enough and dryRun is true, the function sends a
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
		updated, err := ApplyUpdate(observed, dynamicApplyDesired(parent, observed, desired))
		if err != nil {
			return false, err
		}
		return DeepEqual(observed, updated), nil
	}

	// Make the same object that ServerSideApply.Apply sends, so that the
	// hash is the same.
	owned := desired.DeepCopy()
	addControllerRef(parent, owned)
	sanitized, desiredData, desiredHash, err := ssaApplyData(owned)
	if err != nil {
		return false, err
	}
	cacheKey := lastUpdateCacheKey(client, sanitized)
	entry, ok := lastUpdatedCache.Load(cacheKey)
	if ok && entry.liveMatch && entry.method == method && lastUpdatedCache.entryMatches(cacheKey, entry, observed, desiredHash, applyOptions.FieldManager) {
		return true, nil
	}
	if !dryRun {
		return false, nil
	}

	result, err := ssaDryRunMatches(ctx, client, applyOptions.FieldManager, observed, sanitized)
	keep := isRecreateMethod(method) && ((err == nil && !result.equal) || apierrors.IsInvalid(err)) &&
		recreateKeepReason(observed, parent, applyOptions.FieldManager, desiredData, err != nil,
			desiredUnchangedSinceLastApply(lastUpdatedCache, cacheKey, observed, desiredHash)) != ""
	if ok && !entry.liveMatch && entry.method == method && cacheEntryMatches(entry, observed, desiredHash, applyOptions.FieldManager) && dryRunNeedsApply(method, result, err, keep) {
		// The entry is from a sync that did not apply, for example after a
		// Forbidden dry-run. Such an entry stops ServerSideApply.Apply until
		// the child or the desired child changes. Now the dry-run gives a
		// result that Apply acts on, for example after a change of the
		// admission policy. Make the entry not match, so that Apply
		// examines the child again. Keep applied, the UID, and the hash.
		// The rule of issue 1376 uses them if a later dry-run returns
		// Invalid.
		lastUpdatedCache.set(cacheKey, entry.method, entry.hash, noMatchGeneration, "", entry.uid, entry.ownedFieldsHash, entry.applied, false)
	}
	if keep {
		// ServerSideApply.Apply keeps such a child for the Recreate
		// methods. See recreateDecision and issue 1376. The rollout check
		// must make the same decision. Else the rollout waits for a child
		// that Apply does not change.
		return true, nil
	}
	return result.equal, err
}

// noMatchGeneration is a generation that no child has. A cache entry with
// this generation and an empty resourceVersion does not match a child. See
// cacheEntryMatches.
const noMatchGeneration = -1

// dryRunNeedsApply returns true if ServerSideApply.Apply changes the child
// after this result of the dry-run. The dry-run succeeded with a diff, or it
// returned Invalid for a Recreate method and Apply does not keep the child.
// Then Apply recreates the child. For a Recreate method, an equal dry-run
// needs Apply only if it changes the managedFields entry of Metacontroller.
// Then Apply applies the desired child in place, so that Metacontroller owns
// all fields of the desired child (ssaRecreateApply).
func dryRunNeedsApply(method v1alpha1.ChildUpdateMethod, result ssaDryRunResult, err error, keep bool) bool {
	if err == nil {
		return !result.equal || (isRecreateMethod(method) && result.ownershipChanges)
	}
	return apierrors.IsInvalid(err) && isRecreateMethod(method) && !keep
}

// isRecreateMethod returns true for the update methods that delete and
// create a child to update it.
func isRecreateMethod(method v1alpha1.ChildUpdateMethod) bool {
	return method == v1alpha1.ChildUpdateRecreate || method == v1alpha1.ChildUpdateRollingRecreate
}
