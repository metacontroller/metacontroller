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
	"fmt"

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

// ssaCreateFieldManager returns the field manager of the create request in
// ssaCreate for the server-side apply field manager fieldManager.
func ssaCreateFieldManager(fieldManager string) string {
	return fieldManager + ssaCreateFieldManagerSuffix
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
// client changed the content of the child after the create.
func ssaCreate(ctx context.Context, client dynamic.ResourceInterface, fieldManager string, desired *unstructured.Unstructured) (*unstructured.Unstructured, bool, error) {
	created, err := client.Create(ctx, desired, metav1.CreateOptions{FieldManager: ssaCreateFieldManager(fieldManager)})
	if err != nil {
		return nil, false, err
	}
	owned, err := ssaTakeAppliedOwnership(ctx, client, fieldManager, created)
	if err != nil {
		return nil, false, err
	}
	return owned, sameContent(created, owned), nil
}

// ssaTakeAppliedOwnership moves the fields of the managedFields entry of the
// create field manager (see ssaCreateFieldManager) with the Update operation
// into the entry of fieldManager with the Apply operation. The JSON patch
// contains the resourceVersion of obj as a precondition. For a Conflict error,
// the function reads the object again and tries again. It does not change an
// object with a different UID, because another client deleted the child and
// created a new object with the same name.
//
// The function returns the last object that it read or patched. If the
// object does not have an Update entry of the create field manager, the
// function sends no request.
func ssaTakeAppliedOwnership(ctx context.Context, client dynamic.ResourceInterface, fieldManager string, obj *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	createManager := ssaCreateFieldManager(fieldManager)
	uid := obj.GetUID()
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
			return nil
		}
		if !apierrors.IsConflict(err) {
			return err
		}
		current, getErr := client.Get(ctx, obj.GetName(), metav1.GetOptions{})
		if getErr != nil {
			return getErr
		}
		if current.GetUID() != uid {
			return fmt.Errorf("can't change the managed fields of %v: the object has a different UID", describeObject(obj))
		}
		obj = current
		return err
	})
	if err != nil {
		logging.Logger.Error(err, "Failed to change the managed fields of the created child to the Apply operation", "child", describeObject(obj))
		return nil, fmt.Errorf("can't change the managed fields of %v to the Apply operation: %w", describeObject(obj), err)
	}
	return obj, nil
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
