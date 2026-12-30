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
	"errors"
	"fmt"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/logging"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/util/csaupgrade"
	"k8s.io/client-go/util/retry"
)

// ssaCreateFieldManagerSuffix is the suffix of the field manager of the
// create request in ssaCreate. The field manager of the create request is
// different from the server-side apply field manager. Thus the Update entry
// of the create shows that the move to the Apply entry is not complete. The
// Update entries of dynamic apply do not have this field manager.
const ssaCreateFieldManagerSuffix = "-create"

// maxFieldManagerLength is the maximum length of a field manager name. The
// API server rejects a request with a longer name.
const maxFieldManagerLength = 128

// Validate returns an error if the options cannot work. With server-side
// apply, the field manager must not be empty. The create field manager (see
// ssaCreateFieldManager) must not be longer than maxFieldManagerLength,
// because the API server rejects such a request.
func (o *ApplyOptions) Validate() error {
	if o.Strategy != ApplyStrategyServerSideApply {
		return nil
	}
	if o.FieldManager == "" {
		return errors.New("the server-side apply field manager must not be empty")
	}
	if maxLength := maxFieldManagerLength - len(ssaCreateFieldManagerSuffix); len(o.FieldManager) > maxLength {
		return fmt.Errorf("the server-side apply field manager %q is too long: it has %d bytes, the maximum is %d, because the create field manager %q must have %d bytes or less", o.FieldManager, len(o.FieldManager), maxLength, ssaCreateFieldManager(o.FieldManager), maxFieldManagerLength)
	}
	return nil
}

// ssaCreateFieldManager returns the field manager of the create request in
// ssaCreate. It is fieldManager with the suffix "-create".
func ssaCreateFieldManager(fieldManager string) string {
	return fieldManager + ssaCreateFieldManagerSuffix
}

// validateDesiredName returns an error if desired has no name. The children
// maps use the name as the key. A name that the API server makes from
// metadata.generateName does not match the desired child. Thus each sync
// creates one more child.
func validateDesiredName(desired *unstructured.Unstructured) error {
	if desired.GetName() != "" {
		return nil
	}
	return fmt.Errorf("can't create or update %v child in namespace %q: server-side apply needs metadata.name, metadata.generateName is not supported", desired.GetKind(), desired.GetNamespace())
}

// ssaCreate creates a child that Metacontroller does not observe (issue
// 1383). It sends a create request, not a server-side apply patch. A forced
// apply patch changes an object with the same name that the parent does not
// own, and adds the owner reference. A create request gets AlreadyExists for
// such an object, and the object does not change. The function returns this
// AlreadyExists error.
//
// The API server records the fields of a create request in a managedFields
// entry with the Update operation. Server-side apply does not remove a field
// that another entry also owns. Thus the function then moves the fields of
// this entry into the Apply entry of fieldManager. Then the next apply can
// remove a field that the desired child no longer has. See
// ssaTakeAppliedOwnership.
//
// The create request uses the field manager from ssaCreateFieldManager. If
// the move fails, the child keeps the Update entry of this field manager. The
// next sync observes the child and does the move again.
//
// The function returns the child and liveMatch. liveMatch is false if another
// client changed the content of the child after the create. If the create
// succeeds but the move fails, the function returns the created child and the
// error.
func ssaCreate(ctx context.Context, client dynamic.ResourceInterface, fieldManager string, desired *unstructured.Unstructured) (*unstructured.Unstructured, bool, error) {
	created, err := client.Create(ctx, desired, metav1.CreateOptions{FieldManager: ssaCreateFieldManager(fieldManager)})
	if err != nil {
		return nil, false, err
	}
	owned, err := ssaTakeAppliedOwnership(ctx, client, fieldManager, created)
	if err != nil {
		return created, false, err
	}
	return owned, sameContent(created, owned), nil
}

// createChild creates the desired child of op with ssaCreate and stores the
// cache entry for the result. ServerSideApply.Apply calls it if the informer
// does not show the child. storeState stores the entry of a child that
// matches the desired child.
func (h *ServerSideApply) createChild(ctx context.Context, op *ApplyOperation, cacheKeyName string, method v1alpha1.ChildUpdateMethod, desiredHash uint64, desiredData []byte, storeState func(*unstructured.Unstructured)) error {
	created, liveMatch, err := ssaCreate(ctx, h.client.Namespace(op.desired.GetNamespace()), h.ssaOptions.FieldManager, op.desired)
	if created == nil {
		if apierrors.IsAlreadyExists(err) {
			// Swallow the error since there's no point retrying if the child
			// already exists.
			logging.Logger.Info("Failed to create child, child object already exists", "parent", describeObject(op.parent), "child", describeObject(op.desired))
			return nil
		}
		return err
	}
	if err != nil || !liveMatch {
		// The move of the managed fields failed, or another client changed
		// the child after the create. The entry has noMatchGeneration and
		// no resourceVersion, so it does not match a child. The entry keeps
		// applied, so the rule of issue 1376 can keep a Recreate child. See
		// desiredUnchangedSinceLastApply.
		lastUpdatedCache.set(cacheKeyName, method, desiredHash, noMatchGeneration, "", created.GetUID(), ownedFieldsHash(created, h.ssaOptions.FieldManager), true, false)
		return err
	}
	storeState(created)
	if !isRecreateMethod(method) {
		return nil
	}
	baseline := recreateBaseline(created, op.parent, h.ssaOptions.FieldManager, desiredData)
	return h.persistNewRecreateBaseline(ctx, op.parent, created, cacheKeyName, baseline)
}

// recoverManagedFieldsMove moves the managed fields of the create if an
// earlier move failed. Then the observed child still has the Update entry of
// the create field manager. The function returns the observed child after
// the move.
//
// The function returns nil if another client released, deleted, or replaced
// the child. Then the caller must not change the child in this sync.
//
// If the move fails again for another reason, the function logs the error and
// returns the observed child without a change. The sync then updates the
// child. Cost: a field that the hook removes stays on the child until a later
// move succeeds. The OnDelete method does not change an observed child, so
// the function does not move the fields. See recoversManagedFieldsMove.
func (h *ServerSideApply) recoverManagedFieldsMove(ctx context.Context, op *ApplyOperation, method v1alpha1.ChildUpdateMethod) *unstructured.Unstructured {
	if !recoversManagedFieldsMove(method) || !hasUpdateEntry(op.observed, ssaCreateFieldManager(h.ssaOptions.FieldManager)) {
		return op.observed
	}
	logging.Logger.Info("Moving the managed fields of the create to the Apply operation", "parent", describeObject(op.parent), "child", describeObject(op.observed))
	owned, err := ssaTakeAppliedOwnership(ctx, h.client.Namespace(op.observed.GetNamespace()), h.ssaOptions.FieldManager, op.observed)
	if errors.Is(err, errChildLost) {
		logging.Logger.Info("Not updating", "parent", describeObject(op.parent), "child", describeObject(op.observed), "reason", err.Error())
		return nil
	}
	if err != nil {
		logging.Logger.Error(err, "Failed to move the managed fields of the create, updating the child without the move", "parent", describeObject(op.parent), "child", describeObject(op.observed))
		return op.observed
	}
	return owned
}

// recoversManagedFieldsMove returns true if ServerSideApply.Apply moves the
// managed fields of an observed child after a failed move. The OnDelete
// method does not change an observed child, so it does not move the fields.
// Apply also uses OnDelete for an empty method. A later sync with another
// update method does the move.
func recoversManagedFieldsMove(method v1alpha1.ChildUpdateMethod) bool {
	return method != v1alpha1.ChildUpdateOnDelete && method != ""
}

// ssaTakeAppliedOwnership moves the fields of one managedFields entry into
// another entry. The source entry is the entry of the create field manager
// (see ssaCreateFieldManager) with the Update operation. The target entry is
// the entry of fieldManager with the Apply operation. The JSON patch contains
// the resourceVersion of obj as a precondition. For a Conflict error, the
// function reads the object again and tries again. If the new object is not
// the same live child (see checkSameChild), the function stops and returns
// errChildLost. It also examines the object that the patch returns, because a
// mutating admission can change the controller reference.
//
// The function returns the last object that it read or patched. If the
// object does not have an Update entry of the create field manager, the
// function sends no request. The function does not log an error. The caller
// logs it.
func ssaTakeAppliedOwnership(ctx context.Context, client dynamic.ResourceInterface, fieldManager string, obj *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	createManager := ssaCreateFieldManager(fieldManager)
	original := obj
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if !hasUpdateEntry(obj, createManager) {
			return nil
		}
		patch, err := csaupgrade.UpgradeManagedFieldsPatch(obj, sets.New(createManager), fieldManager)
		if err != nil {
			return err
		}
		if patch == nil {
			return nil
		}
		patched, err := client.Patch(ctx, obj.GetName(), types.JSONPatchType, patch, metav1.PatchOptions{FieldManager: fieldManager})
		if err == nil {
			obj = patched
			return checkSameChild(original, patched)
		}
		if !apierrors.IsConflict(err) {
			return err
		}
		current, getErr := client.Get(ctx, obj.GetName(), metav1.GetOptions{})
		if getErr != nil {
			return getErr
		}
		if checkErr := checkSameChild(original, current); checkErr != nil {
			return checkErr
		}
		obj = current
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("can't change the managed fields of %v to the Apply operation: %w", describeObject(obj), err)
	}
	return obj, nil
}

// errChildLost is the base error of checkSameChild. Use errors.Is to find it.
var errChildLost = errors.New("another client released, deleted, or replaced the child")

// checkSameChild returns errChildLost if current is not the live child that
// original shows. Then current has a different UID, a different controller,
// or a deletionTimestamp. The function compares the controller with the
// controller of original and not with the parent, because a mutating
// admission can change the controller reference of the create. The desired
// child always has a controller reference to the parent. See addControllerRef
// and issue 1412. The API server rejects a child with two controller
// references.
func checkSameChild(original, current *unstructured.Unstructured) error {
	switch {
	case current.GetUID() != original.GetUID():
		return fmt.Errorf("%w: the UID changed to %q", errChildLost, current.GetUID())
	case controllerUID(current) != controllerUID(original):
		return fmt.Errorf("%w: the UID of the controller changed to %q", errChildLost, controllerUID(current))
	case current.GetDeletionTimestamp() != nil:
		return fmt.Errorf("%w: the child has a deletionTimestamp", errChildLost)
	}
	return nil
}

// controllerUID returns the UID of the controller reference of obj. It
// returns an empty UID if obj has no controller reference.
func controllerUID(obj *unstructured.Unstructured) types.UID {
	if ref := metav1.GetControllerOfNoCopy(obj); ref != nil {
		return ref.UID
	}
	return ""
}

// sameContent returns true if a and b have the same content. The function
// ignores the system fields of metadata, for example managedFields and
// resourceVersion, and status.
func sameContent(a, b *unstructured.Unstructured) bool {
	a, b = a.DeepCopy(), b.DeepCopy()
	removeSystemFieldsAndStatus(a)
	removeSystemFieldsAndStatus(b)
	return DeepEqual(a.UnstructuredContent(), b.UnstructuredContent())
}

// hasUpdateEntry returns true if obj has a managedFields entry of
// fieldManager with the Update operation for the main resource.
func hasUpdateEntry(obj *unstructured.Unstructured, fieldManager string) bool {
	for _, entry := range obj.GetManagedFields() {
		if entry.Manager == fieldManager && entry.Operation == metav1.ManagedFieldsOperationUpdate && entry.Subresource == "" {
			return true
		}
	}
	return false
}
