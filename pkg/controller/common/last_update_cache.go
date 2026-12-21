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

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
)

type lastUpdate struct {
	hash               uint64
	resourcegeneration int64
	resourceversion    string
	uid                types.UID
	// applied is true if Metacontroller applied the desired child of hash to
	// the child with this UID. Another client can change the child after
	// the apply. If the UID and the hash do not change, the entry keeps
	// applied after a sync that does not apply. Examples are a dry run that
	// the API server rejected, and the OnDelete method. The recreate
	// rule of issue 1376 uses this field. See desiredUnchangedSinceLastApply.
	// Another client can change a new child before Metacontroller moves the
	// managed fields of the create (see ssaCreate). Then the entry has
	// applied, but not liveMatch. It has noMatchGeneration, so it does not
	// match a child.
	applied bool
	// liveMatch is true if the live child matched the desired child of hash
	// at resourcegeneration (or at resourceversion if the generation is 0).
	// Only storeState in ServerSideApply.Apply sets it. It does this in
	// these cases:
	//   - After an apply.
	//   - After an equal dry run that does not change the managedFields of
	//     Metacontroller (ssaRecreateKeep).
	//   - After an in-place apply (ssaRecreateApply). If admission rejects
	//     this apply with Forbidden, BadRequest, or Invalid, Metacontroller
	//     keeps the child and stores the entry from the observed child.
	//   - After a dry run that keeps the child based on creation history.
	// In each case, Metacontroller keeps the child as it is, so the rollout
	// must not wait for it. A sync that does not apply sets liveMatch to
	// false. A rolling update uses this field. See ChildIsUpToDate.
	liveMatch bool
	// method is the update method of the sync that stored the entry. Apply
	// and ChildIsUpToDate use the entry only for the same method.
	method v1alpha1.ChildUpdateMethod
	// ownedFieldsHash is the hash of the server-side apply managedFields
	// entry of Metacontroller. See ownedFieldsHash.
	ownedFieldsHash uint64
	pendingBaseline *pendingRecreateBaseline
}

type LastUpdateCache struct {
	SyncMap[string, *lastUpdate]
}

// Set stores an entry for a live child that matches the desired child of
// hash. The entry has applied and liveMatch.
func (c *LastUpdateCache) Set(key string, method v1alpha1.ChildUpdateMethod, hash uint64, generation int64, resourceVersion string, uid types.UID, ownedHash uint64) {
	c.set(key, method, hash, generation, resourceVersion, uid, ownedHash, true, true)
}

func (c *LastUpdateCache) set(key string, method v1alpha1.ChildUpdateMethod, hash uint64, generation int64, resourceVersion string, uid types.UID, ownedHash uint64, applied, liveMatch bool) {
	if c == nil {
		return
	}
	c.Store(key, &lastUpdate{
		hash:               hash,
		resourcegeneration: generation,
		resourceversion:    resourceVersion,
		uid:                uid,
		applied:            applied,
		liveMatch:          liveMatch,
		method:             method,
		ownedFieldsHash:    ownedHash,
	})
}

// swapEntry stores newEntry for key only if key still has oldEntry.
// The function compares the pointers, so it does not replace a newer entry.
func (c *LastUpdateCache) swapEntry(key string, oldEntry, newEntry *lastUpdate) bool {
	return c.m.CompareAndSwap(key, oldEntry, newEntry)
}

// entryMatches returns cacheEntryMatches for entry, the entry of key. If the
// entry matches and observed has a different resourceVersion, the function
// stores a copy of the entry with the resourceVersion of observed. The match
// shows that the owned fields did not change at this resourceVersion. Thus
// the next check of the same child does not calculate ownedFieldsHash again.
// The function stores the copy only if key still has entry. Thus it does not
// replace a newer entry.
func (c *LastUpdateCache) entryMatches(key string, entry *lastUpdate, observed *unstructured.Unstructured, desiredHash uint64, fieldManager string) bool {
	if !cacheEntryMatches(entry, observed, desiredHash, fieldManager) {
		return false
	}
	resourceVersion := observed.GetResourceVersion()
	if c != nil && resourceVersion != "" && resourceVersion != entry.resourceversion {
		refreshed := *entry
		refreshed.resourceversion = resourceVersion
		c.swapEntry(key, entry, &refreshed)
	}
	return true
}

func NewLastUpdateCache() *LastUpdateCache {
	return &LastUpdateCache{}
}

var (
	lastUpdatedCache = NewLastUpdateCache()
)

func lastUpdateCacheKey(client *dynamicclientset.ResourceClient, obj *unstructured.Unstructured) string {
	return fmt.Sprintf("%s/%s/%s/%s", client.Group, client.Kind, obj.GetNamespace(), obj.GetName())
}

// cacheEntryMatches returns true if entry is for the observed child and the
// desired child of desiredHash. The observed child also must not change after
// Metacontroller stored the entry. A nil entry does not match. The function
// does not examine applied, liveMatch, or method. fieldManager is the field
// manager of Metacontroller for server-side apply. See ownedFieldsHash.
func cacheEntryMatches(entry *lastUpdate, observed *unstructured.Unstructured, desiredHash uint64, fieldManager string) bool {
	switch {
	case entry == nil:
		return false
	case entry.uid != observed.GetUID(), entry.hash != desiredHash:
		return false
	case observed.GetGeneration() == 0 && observed.GetResourceVersion() != entry.resourceversion:
		// Some objects do not have a generation. Use the resourceVersion.
		return false
	case observed.GetGeneration() != entry.resourcegeneration:
		return false
	case entry.resourceversion != "" && observed.GetResourceVersion() == entry.resourceversion:
		// The owned fields did not change after Metacontroller stored the
		// entry, or after entryMatches stored this resourceVersion. Thus the
		// hash of the owned fields is also the same.
		return true
	default:
		// Another client can change or remove a field that Metacontroller
		// applied. Such a change does not change the generation. Do this
		// check last, because ownedFieldsHash parses JSON.
		return entry.ownedFieldsHash == ownedFieldsHash(observed, fieldManager)
	}
}
