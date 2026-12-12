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

// ssaCreate creates a child that Metacontroller does not observe (issue
// 1383). It sends a create request, not a server-side apply patch. A forced
// apply patch changes an object with the same name that the parent does not
// own, and adds the owner reference. A create request gets AlreadyExists for
// such an object, and the object does not change. The function returns this
// AlreadyExists error.
//
// The API server records the fields of a create request in a managedFields
// entry with the Update operation. Server-side apply does not remove a field
// that another entry also owns, also if this entry has the same manager. Thus
// the function then moves the fields of this entry into an entry with the
// Apply operation. Then the next apply can remove a field that the desired
// child no longer has. See ssaTakeAppliedOwnership.
func ssaCreate(ctx context.Context, client dynamic.ResourceInterface, fieldManager string, desired *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	created, err := client.Create(ctx, desired, metav1.CreateOptions{FieldManager: fieldManager})
	if err != nil {
		return nil, err
	}
	return ssaTakeAppliedOwnership(ctx, client, fieldManager, created)
}

// ssaTakeAppliedOwnership changes the managedFields entry of fieldManager with
// the Update operation to an entry with the Apply operation. The JSON patch
// contains the resourceVersion of obj as a precondition. For a Conflict error,
// the function reads the object again and tries again. It does not change an
// object with a different UID, because another client deleted the child and
// created a new object with the same name.
//
// The function returns the last object that it read or patched. If the
// object does not have an Update entry of fieldManager, the function sends no
// request.
func ssaTakeAppliedOwnership(ctx context.Context, client dynamic.ResourceInterface, fieldManager string, obj *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	uid := obj.GetUID()
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if !hasUpdateEntry(obj, fieldManager) {
			return nil
		}
		patch, err := csaupgrade.UpgradeManagedFieldsPatch(obj, sets.New(fieldManager), fieldManager)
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
		logging.Logger.Error(err, "Failed to change the managed fields of the created child to the Apply operation", "child", obj)
		return nil, fmt.Errorf("can't change the managed fields of %v to the Apply operation: %w", describeObject(obj), err)
	}
	return obj, nil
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
