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

package common

import (
	"context"
	"encoding/json"
	"fmt"
	"metacontroller/pkg/controller/common/api"
	"metacontroller/pkg/logging"
	"strings"

	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicapply "metacontroller/pkg/dynamic/apply"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	utilerrors "k8s.io/apimachinery/pkg/util/errors"
)

func ApplyUpdate(orig, update *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	// The controller only returns a partial object.
	// We compute the full updated object in the style of "kubectl apply".
	lastApplied, err := dynamicapply.GetLastApplied(orig)
	if err != nil {
		return nil, err
	}
	if lastApplied != nil {
		// An older Metacontroller version wrote the full hook output in the
		// annotation. Use the same sanitized content for the merge and for
		// the comparison below. If the merge uses the old content, an old
		// empty annotations map deletes the annotations of other clients
		// on each sync.
		lastApplied = sanitizeLastApplied(lastApplied)
	}

	// Work on a copy, so that the caller's object does not change.
	update = update.DeepCopy()
	// prevent setting last applied values in the new object
	nullifyLastAppliedAnnotation(update)

	newObj := &unstructured.Unstructured{}
	newObj.Object, err = dynamicapply.Merge(orig.UnstructuredContent(), lastApplied, update.UnstructuredContent())
	if err != nil {
		return nil, err
	}
	// Revert metadata fields that are known to be read-only, system fields,
	// so that attempts to change those fields will never cause a diff to be found
	// by DeepEqual, which would cause needless, no-op updates or recreates.
	// See: https://github.com/GoogleCloudPlatform/metacontroller/issues/76
	if err := revertObjectMetaSystemFields(newObj, orig); err != nil {
		return nil, fmt.Errorf("failed to revert ObjectMeta system fields: %w", err)
	}
	// Revert status because we don't currently support a parent changing status of
	// its children, so we need to ensure no diffs on the children involve status.
	if err := revertField(newObj, orig, "status"); err != nil {
		return nil, fmt.Errorf("failed to revert .status: %w", err)
	}

	newLastApplied := sanitizeLastApplied(update.UnstructuredContent())
	if lastApplied != nil && DeepEqual(lastApplied, newLastApplied) {
		// The hook did not change the content that it controls. Keep the old
		// annotation text. A new text causes a diff, which causes an update or
		// a recreate of the child. The old text can contain fields that
		// sanitizeLastApplied removes. An older Metacontroller version wrote
		// such fields on create and on update.
		annotations := newObj.GetAnnotations()
		if annotations == nil {
			annotations = make(map[string]string, 1)
		}
		annotations[dynamicapply.LastAppliedAnnotation] = orig.GetAnnotations()[dynamicapply.LastAppliedAnnotation]
		newObj.SetAnnotations(annotations)
		return newObj, nil
	}
	if err = dynamicapply.SetLastApplied(newObj, newLastApplied); err != nil {
		logging.Logger.Error(err, "failed to set lastApplied")
	}
	return newObj, nil
}

// sanitizeLastApplied returns a copy of obj without the ObjectMeta system
// fields and without status. ApplyUpdate reverts these fields in the new
// object, so they must not go into the last-applied annotation. If they go
// into it, the annotation changes after each update, because the API server
// sets a new resourceVersion. Then the next sync finds a diff again and the
// update never stops.
// See: https://github.com/metacontroller/metacontroller/issues/1003
//
// The function also removes an empty metadata.annotations map. An empty map
// stays in obj when nullifyLastAppliedAnnotation removes the only annotation.
// An empty map records no annotations that the hook controls. But if the
// last-applied content has the map and the hook omits it, the merge deletes
// all annotations of the child. This includes annotations of other clients.
func sanitizeLastApplied(obj map[string]interface{}) map[string]interface{} {
	c := (&unstructured.Unstructured{Object: obj}).DeepCopy()
	removeSystemFieldsAndStatus(c)
	if annotations, found, _ := unstructured.NestedMap(c.Object, "metadata", "annotations"); found && len(annotations) == 0 {
		unstructured.RemoveNestedField(c.Object, "metadata", "annotations")
	}
	return c.Object
}

// removeSystemFieldsAndStatus removes the ObjectMeta system fields and status
// from obj.
func removeSystemFieldsAndStatus(obj *unstructured.Unstructured) {
	for _, fieldName := range objectMetaSystemFields {
		unstructured.RemoveNestedField(obj.Object, "metadata", fieldName)
	}
	unstructured.RemoveNestedField(obj.Object, "status")
}

// objectMetaSystemFields is a list of JSON field names within ObjectMeta that
// are both read-only and system-populated according to the comments in
// k8s.io/apimachinery/pkg/apis/meta/v1/types.go.
var objectMetaSystemFields = []string{
	"selfLink",
	"uid",
	"resourceVersion",
	"generation",
	"creationTimestamp",
	"deletionTimestamp",
	"deletionGracePeriodSeconds",
	"managedFields",
}

// revertObjectMetaSystemFields overwrites the read-only, system-populated
// fields of ObjectMeta in newObj to match what they were in orig.
// If the field existed before, we create it if necessary and set the value.
// If the field was unset before, we delete it if necessary.
func revertObjectMetaSystemFields(newObj, orig *unstructured.Unstructured) error {
	for _, fieldName := range objectMetaSystemFields {
		if err := revertField(newObj, orig, "metadata", fieldName); err != nil {
			return err
		}
	}
	return nil
}

// revertField reverts field in newObj to match what it was in orig.
func revertField(newObj, orig *unstructured.Unstructured, fieldPath ...string) error {
	field, found, err := unstructured.NestedFieldNoCopy(orig.UnstructuredContent(), fieldPath...)
	if err != nil {
		return fmt.Errorf("can't traverse UnstructuredContent to look for field %v: %w", fieldPath, err)
	}
	if found {
		// The original had this field set, so make sure it remains the same.
		// SetNestedField will recursively ensure the field and all its parent
		// fields exist, and then set the value.
		if err := unstructured.SetNestedField(newObj.UnstructuredContent(), field, fieldPath...); err != nil {
			return fmt.Errorf("can't revert field %v: %w", fieldPath, err)
		}
	} else {
		// The original had this field unset, so make sure it remains unset.
		// RemoveNestedField is a no-op if the field or any of its parents
		// don't exist.
		unstructured.RemoveNestedField(newObj.UnstructuredContent(), fieldPath...)
	}
	return nil
}

func MakeControllerRef(parent *unstructured.Unstructured) *metav1.OwnerReference {
	return &metav1.OwnerReference{
		APIVersion:         parent.GetAPIVersion(),
		Kind:               parent.GetKind(),
		Name:               parent.GetName(),
		UID:                parent.GetUID(),
		Controller:         ptr.To[bool](true),
		BlockOwnerDeletion: ptr.To[bool](true),
	}
}

type ChildUpdateStrategy interface {
	GetMethod(apiGroup, kind string) v1alpha1.ChildUpdateMethod
}

func ManageChildren(
	ctx context.Context,
	dynClient *dynamicclientset.Clientset,
	updateStrategy ChildUpdateStrategy,
	parent *unstructured.Unstructured,
	observedChildren, desiredChildren api.ObjectMap, ssaOptions *ApplyOptions, gracePeriodSeconds *int64) error {
	// If some operations fail, keep trying others so, for example,
	// we don't block recovery (create new Pod) on a failed delete.
	var errs []error

	// Delete observed, owned objects that are not desired.
	if observedChildren != nil {
		for _, gvk := range observedChildren.GetAllGVKs() {
			objects := observedChildren.GetObjectsByGVK(gvk)
			if objects == nil {
				// Skip if no objects exist for this GVK
				continue
			}

			client, err := dynClient.Kind(gvk.GroupVersion().String(), gvk.Kind)
			if err != nil {
				errs = append(errs, err)
				continue
			}

			var desiredObjects map[string]*unstructured.Unstructured
			if desiredChildren != nil {
				desiredObjects = desiredChildren.GetObjectsByGVK(gvk)
			}
			if err := deleteChildren(ctx, client, parent, objects, desiredObjects, gracePeriodSeconds); err != nil {
				errs = append(errs, err)
				continue
			}
		}
	}

	// Create or update desired objects.
	if desiredChildren != nil {
		for _, gvk := range desiredChildren.GetAllGVKs() {
			objects := desiredChildren.GetObjectsByGVK(gvk)
			if objects == nil {
				// Skip if no objects exist for this GVK
				continue
			}

			client, err := dynClient.Kind(gvk.GroupVersion().String(), gvk.Kind)
			if err != nil {
				errs = append(errs, err)
				continue
			}

			var observedObjects map[string]*unstructured.Unstructured
			if observedChildren != nil {
				observedObjects = observedChildren.GetObjectsByGVK(gvk)
			}
			if err := updateChildren(ctx, client, updateStrategy, parent, observedObjects, objects, ssaOptions); err != nil {
				errs = append(errs, err)
				continue
			}
		}
	}

	return utilerrors.NewAggregate(errs)
}

func deleteChildren(ctx context.Context, client *dynamicclientset.ResourceClient, parent *unstructured.Unstructured, observed, desired map[string]*unstructured.Unstructured, gracePeriodSeconds *int64) error {
	var errs []error
	for name, obj := range observed {
		if desired == nil || desired[name] == nil {
			// This observed object wasn't listed as desired.
			options, ok := removedChildDeleteOptions(obj, gracePeriodSeconds)
			if !ok {
				// Skip objects that are pending deletion, unless the grace period is shorter.
				continue
			}
			logging.Logger.Info("Deleting child", "parent", parent, "child", obj, "gracePeriodSeconds", gracePeriodSeconds, "shortenDelete", obj.GetDeletionTimestamp() != nil)
			err := client.Namespace(obj.GetNamespace()).Delete(ctx, obj.GetName(), options)
			if err != nil {
				if apierrors.IsNotFound(err) {
					// Swallow the error since there's no point retrying if the child is gone.
					logging.Logger.Info("Failed to delete child, child object has been deleted", "parent", parent, "child", obj)
				} else {
					errs = append(errs, fmt.Errorf("can't delete %v: %w", describeObject(obj), err))
				}
				continue
			}

			lastUpdateName := lastUpdateCacheKey(client, obj)
			lastUpdatedCache.Delete(lastUpdateName)
		}
	}
	return utilerrors.NewAggregate(errs)
}

type lastUpdate struct {
	hash               uint64
	resourcegeneration int64
	resourceversion    string
	uid                types.UID
	// applied is true if Metacontroller applied the desired child of hash to
	// the child with this UID. Another client can change the child after
	// the apply. The entry keeps applied after a sync that does not apply,
	// for example after the API server rejected the dry run, or for the
	// OnDelete method, if the UID and the hash do not change. The recreate
	// rule of issue 1376 uses this field. See desiredUnchangedSinceLastApply.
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
	//   - After the Invalid dry run of issue 1376 (ssaRecreateKeep).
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

type ApplyOperation struct {
	updateStrategy ChildUpdateStrategy
	parent         *unstructured.Unstructured
	observed       *unstructured.Unstructured
	desired        *unstructured.Unstructured
}

type baseApply struct {
	client *dynamicclientset.ResourceClient
}

type Applier interface {
	Apply(ctx context.Context, operation *ApplyOperation) error
}

type ServerSideApply struct {
	*baseApply
	ssaOptions *ApplyOptions
}

type DynamicApply struct {
	*baseApply
}

func NewApplier(client *dynamicclientset.ResourceClient, ssaOptions *ApplyOptions) (Applier, error) {
	switch ssaOptions.Strategy {
	case ApplyStrategyDynamicApply, "":
		return &DynamicApply{
			baseApply: &baseApply{client: client},
		}, nil
	case ApplyStrategyServerSideApply:
		return &ServerSideApply{
			baseApply:  &baseApply{client: client},
			ssaOptions: ssaOptions,
		}, nil
	default:
		return nil, fmt.Errorf("invalid apply strategy: unknown strategy %q", ssaOptions.Strategy)
	}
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

	return c
}

func updateChildren(ctx context.Context, client *dynamicclientset.ResourceClient, updateStrategy ChildUpdateStrategy, parent *unstructured.Unstructured, observed, desired map[string]*unstructured.Unstructured, ssaOptions *ApplyOptions) error {
	var errs []error

	applier, err := NewApplier(client, ssaOptions)
	if err != nil {
		return err
	}

	for name, obj := range desired {
		operation := &ApplyOperation{
			updateStrategy: updateStrategy,
			parent:         parent,
			observed:       observed[name],
			desired:        obj,
		}

		if err := applier.Apply(ctx, operation); err != nil {
			errs = append(errs, err)
		}
	}
	return utilerrors.NewAggregate(errs)
}

// cacheEntryMatches returns true if entry is for the observed child and the
// desired child of desiredHash, and the observed child did not change after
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

func (h *ServerSideApply) Apply(ctx context.Context, op *ApplyOperation) error {
	if op.observed != nil && op.observed.GetDeletionTimestamp() != nil {
		// in case the observed object is pending deletion we should simply wait for it to be deleted
		logging.Logger.Info("Not updating", "parent", op.parent, "child", op.desired, "reason", "Pending deletion of child object")
		return nil
	}

	h.claimOwnership(op)

	var data []byte
	var desiredHash uint64
	var err error
	op.desired, data, desiredHash, err = ssaApplyData(op.desired)
	if err != nil {
		return err
	}
	cacheKeyName := lastUpdateCacheKey(h.client, op.desired)
	method := op.updateStrategy.GetMethod(h.client.Group, h.client.Kind)

	storeState := func(obj *unstructured.Unstructured) {
		lastUpdatedCache.Set(cacheKeyName, method, desiredHash, obj.GetGeneration(), obj.GetResourceVersion(), obj.GetUID(), ownedFieldsHash(obj, h.ssaOptions.FieldManager))
		logging.Logger.Info("Cache updated", "name", cacheKeyName)
	}
	// storeNotApplied stores a cache entry after Metacontroller did not apply
	// the desired child. If the previous entry shows that the child already
	// has this desired child, the new entry keeps this information. A
	// rejected dry run does not change the child.
	// The new entry does not have liveMatch, because the live child can be
	// different from the desired child.
	storeNotApplied := func() {
		applied := desiredUnchangedSinceLastApply(lastUpdatedCache, cacheKeyName, op.observed, desiredHash)
		lastUpdatedCache.set(cacheKeyName, method, desiredHash, op.observed.GetGeneration(), op.observed.GetResourceVersion(), op.observed.GetUID(), ownedFieldsHash(op.observed, h.ssaOptions.FieldManager), applied, false)
		logging.Logger.Info("Cache updated", "name", cacheKeyName, "applied", applied)
	}

	if op.observed != nil {
		if op.observed.GetDeletionTimestamp() != nil {
			logging.Logger.Info("Not updating", "parent", op.parent, "child", op.desired, "reason", "Pending deletion of child object")
			return nil
		}

		// An entry from a sync with another update method does not stop
		// this sync. For example, an OnDelete sync does not update the
		// child. A rolling update must update it.
		lastUpdated, ok := lastUpdatedCache.Load(cacheKeyName)
		switch {
		case !ok:
			logging.Logger.Info("No cache entry found for observed object", "name", cacheKeyName)
		case lastUpdated.method == method && lastUpdatedCache.entryMatches(cacheKeyName, lastUpdated, op.observed, desiredHash, h.ssaOptions.FieldManager):
			// Cache is valid, no need to apply server-side apply since there are no changes detected, we can skip the update to avoid unnecessary API calls and potential conflicts
			logging.Logger.Info("Cache hit for observed object with no changes detected", "name", cacheKeyName)
			return nil
		default:
			logging.Logger.Info("Cache entry does not match the observed object, examining the child", "name", cacheKeyName,
				"cachedMethod", lastUpdated.method, "method", method,
				"cachedUID", lastUpdated.uid, "observedUID", op.observed.GetUID(),
				"desiredChanged", lastUpdated.hash != desiredHash,
				"cachedGeneration", lastUpdated.resourcegeneration, "observedGeneration", op.observed.GetGeneration(),
				"cachedResourceVersion", lastUpdated.resourceversion, "observedResourceVersion", op.observed.GetResourceVersion())
		}

		// Check the update strategy for this child kind.
		switch method {
		case v1alpha1.ChildUpdateOnDelete, "":
			defer storeNotApplied()
			return h.childUpdateOnDelete(ctx, op)
		case v1alpha1.ChildUpdateRecreate, v1alpha1.ChildUpdateRollingRecreate:
			// Dry-run requests examine if the child must change, and if the
			// API server accepts the desired child as a new object. A delete
			// and recreate can disturb some resources, for example Jobs and
			// Pods.
			unchanged := desiredUnchangedSinceLastApply(lastUpdatedCache, cacheKeyName, op.observed, desiredHash)
			decision, err := h.recreateDecision(ctx, op, unchanged)
			if err != nil {
				return err
			}
			switch decision {
			case ssaRecreateKeep:
				storeState(op.observed)
				return nil
			case ssaRecreateApply:
				patched, err := ssaApplyUnchanged(ctx, h.client, h.ssaOptions.FieldManager, op.observed, op.desired)
				switch {
				case err == nil:
					storeState(patched)
				case apierrors.IsBadRequest(err) || apierrors.IsForbidden(err) || apierrors.IsInvalid(err):
					// Admission can allow the dry run and reject the real
					// apply. For example, a ValidatingAdmissionPolicy can
					// allow only dry-run requests. It rejects with Invalid by
					// default. The update dry run passed, so the error does
					// not come from the desired child. The values of the
					// child already match the desired child. Thus keep the
					// child and store a cache entry from op.observed. A new
					// try gives the same result. Limit: Metacontroller does
					// not own the fields of the other field managers. Thus
					// the cache entry does not find a later change of such a
					// field.
					logging.Logger.Error(err, "Server-side apply in place was rejected by admission, keeping the child without taking ownership of its fields", "parent", op.parent, "child", op.desired)
					storeState(op.observed)
				default:
					return err
				}
				return nil
			case ssaRecreateKeepNotApplied:
				storeNotApplied()
				return nil
			case ssaRecreateDelete:
				// The UID and resourceVersion preconditions stop the delete if
				// another client changed the child after the dry run. The next
				// sync creates the child only from op.desired. The create dry run
				// examined this object before the delete. See
				// docs/src/api/apply.md.
				if err := deleteForSSARecreate(ctx, h.client, op); err != nil {
					return err
				}
				lastUpdatedCache.Delete(cacheKeyName) // we delete from the cache as we are recreating the object, so the previous generation and hash will no longer be valid
				return nil
			}
			return fmt.Errorf("unknown server-side apply recreate decision %d", decision)

		case v1alpha1.ChildUpdateInPlace, v1alpha1.ChildUpdateRollingInPlace:
			// check if observed object hast last applied annotation
			_, hasLastApplied := op.observed.GetAnnotations()[dynamicapply.LastAppliedAnnotation]
			if hasLastApplied {
				// if observed object has has last applied annotation we need to remove it
				// from the remote object to avoid conflicts
				annotationNameForJsonPatch := strings.ReplaceAll(strings.ReplaceAll(dynamicapply.LastAppliedAnnotation, "~", "~0"), "/", "~1")
				patch := fmt.Sprintf(`[{"op": "remove", "path": "/metadata/annotations/%s"}]`, annotationNameForJsonPatch)
				_, err := h.client.Namespace(op.desired.GetNamespace()).Patch(ctx, op.desired.GetName(), types.JSONPatchType, []byte(patch), metav1.PatchOptions{})
				if err != nil {
					if apierrors.IsNotFound(err) {
						// Swallow the error since there's no point retrying if the child is gone.
						logging.Logger.Info("Failed to remove last applied annotation, child object has been deleted", "parent", op.parent, "child", op.desired)
					} else {
						logging.Logger.Error(err, "Failed to remove last applied annotation from observed object", "parent", op.parent, "child", op.desired)
						return err
					}
					return nil
				}
			}
			// we intentionally fall through to the server-side apply below, which will update or create the object as needed
		default:
			return fmt.Errorf("invalid update strategy for %v: unknown method %q", h.client.Kind, method)
		}
	}

	// create or update the object using server-side apply
	patched, err := h.client.Namespace(op.desired.GetNamespace()).Patch(ctx, op.desired.GetName(), types.ApplyPatchType, data, metav1.PatchOptions{
		FieldManager: h.ssaOptions.FieldManager,
		Force:        ptr.To(true),
	})

	if err != nil {
		switch {
		case apierrors.IsConflict(err):
			// it is possible that the object was modified after this sync was started, ignore conflict since we will reconcile again
			logging.Logger.Info("Failed to apply server-side apply due to outdated resourceVersion", "parent", op.parent, "child", op.desired)
		default:
			logging.Logger.Error(err, "Failed to apply server-side apply", "parent", op.parent, "child", op.desired)
			return err
		}
		return nil
	}

	storeState(patched)
	return nil
}

func (h *baseApply) claimOwnership(op *ApplyOperation) {
	// We always claim everything we create or update.
	addControllerRef(op.parent, op.desired)
}

func (h *baseApply) childUpdateRecreate(ctx context.Context, op *ApplyOperation) error {
	// Delete the object (now) and recreate it (on the next sync).
	logging.Logger.Info("Deleting for update", "parent", op.parent, "child", op.desired, "reason", "Recreate update strategy selected")
	err := h.client.Namespace(op.desired.GetNamespace()).Delete(
		ctx,
		op.desired.GetName(),
		childDeleteOptions(op.observed.GetUID(), nil),
	)
	if err != nil {
		if apierrors.IsNotFound(err) {
			// Swallow the error since there's no point retrying if the child is gone.
			logging.Logger.Info("Failed to delete child, child object has been deleted", "parent", op.parent, "child", op.desired)
			return nil
		} else {
			return err
		}
	}

	return nil
}

func (h *baseApply) childUpdateOnDelete(ctx context.Context, op *ApplyOperation) error {
	// This means we don't try to update anything unless it gets deleted
	// by someone else (we won't delete it ourselves).
	logging.Logger.V(5).Info("Not updating", "parent", op.parent, "child", op.desired, "reason", "OnDelete update strategy selected")
	return nil
}

func (h *DynamicApply) Apply(ctx context.Context, op *ApplyOperation) error {
	if op.observed != nil {
		// Update
		newObj, err := ApplyUpdate(op.observed, op.desired)
		if err != nil {
			return err
		}

		// Attempt an update, if the 3-way merge resulted in any changes.
		if DeepEqual(newObj.UnstructuredContent(), op.observed.UnstructuredContent()) {
			// Nothing changed.
			return nil
		}

		if logging.Logger.V(5).Enabled() {
			mergePatch, err := JsonMergePatch(op.observed, newObj)
			if err != nil {
				logging.Logger.V(5).Error(err, "Cannot create merge patch to visualize diff")
			} else {
				rawMergePatch := json.RawMessage(mergePatch)
				logging.Logger.V(5).Info("Diff between observed and desired", "mergePatch", rawMergePatch)
			}
		}

		// Leave it alone if it's pending deletion.
		if op.observed.GetDeletionTimestamp() != nil {
			logging.Logger.Info("Not updating", "parent", op.parent, "child", op.desired, "reason", "Pending deletion of child object")
			return nil
		}

		// Check the update strategy for this child kind.
		switch method := op.updateStrategy.GetMethod(h.client.Group, h.client.Kind); method {
		case v1alpha1.ChildUpdateOnDelete, "":
			return h.childUpdateOnDelete(ctx, op)
		case v1alpha1.ChildUpdateRecreate, v1alpha1.ChildUpdateRollingRecreate:
			return h.childUpdateRecreate(ctx, op)
		case v1alpha1.ChildUpdateInPlace, v1alpha1.ChildUpdateRollingInPlace:
			// Update the object in-place.
			logging.Logger.Info("Updating", "parent", op.parent, "child", op.desired, "reason", "InPlace update strategy selected")
			if _, err := h.client.Namespace(op.desired.GetNamespace()).Update(ctx, newObj, metav1.UpdateOptions{}); err != nil {
				switch {
				case apierrors.IsNotFound(err):
					// Swallow the error since there's no point retrying if the child is gone.
					logging.Logger.Info("Failed to update child, child object has been deleted", "parent", op.parent, "child", op.desired)
				case apierrors.IsConflict(err):
					// it is possible that the object was modified after this sync was started, ignore conflict since we will reconcile again
					logging.Logger.Info("Failed to update child due to outdated resourceVersion", "parent", op.parent, "child", op.desired)
				default:
					return err
				}
			}
			return nil // end of InPlace update case
		default:
			return fmt.Errorf("invalid update strategy for %v: unknown method %q", h.client.Kind, method)
		}
	}

	// Create
	logging.Logger.Info("Creating", "parent", op.parent, "child", op.desired)

	// The controller should return a partial object containing only the
	// fields it cares about. We save this partial object so we can do
	// a 3-way merge upon update, in the style of "kubectl apply".
	//
	// Make sure this happens before we add anything else to the object.
	if err := dynamicapply.SetLastApplied(op.desired, sanitizeLastApplied(op.desired.UnstructuredContent())); err != nil {
		return err
	}

	h.claimOwnership(op)

	if _, err := h.client.Namespace(op.desired.GetNamespace()).Create(ctx, op.desired, metav1.CreateOptions{}); err != nil {
		if apierrors.IsAlreadyExists(err) {
			// Swallow the error since there's no point retrying if the child already exists
			logging.Logger.Info("Failed to create child, child object already exists", "parent", op.parent, "child", op.desired)
		} else {
			return err
		}
	}

	return nil
}
