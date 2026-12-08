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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	dynamicclientset "metacontroller/pkg/dynamic/clientset"
)

// ErrParentDeleteConflict shows that the parent changed after the hook call.
// The caller syncs the parent again with backoff.
var ErrParentDeleteConflict = errors.New("parent changed before delete")

// CheckDeleteParent tells if Metacontroller can delete the parent.
// allowedByController is always true for the composite. For the
// decorator, it is the value of allowDeleteParent.
// If the delete is not allowed, refuseReason gives the cause.
func CheckDeleteParent(parent *unstructured.Unstructured, allowedByController bool) (allowed bool, refuseReason string) {
	if owner := metav1.GetControllerOf(parent); owner != nil {
		return false, fmt.Sprintf("the parent has a controller reference to %v %v. Metacontroller does not delete a parent that another controller owns", owner.Kind, owner.Name)
	}
	if !allowedByController {
		return false, "the resource rule of the parent does not have allowDeleteParent: true"
	}
	return true, ""
}

// DeleteParent sends the delete with the UID and resourceVersion
// preconditions and background propagation. deleted is true when the API
// server accepts the delete request. The parent can still exist after that,
// for example when a finalizer keeps it. It returns
// (false, ErrParentDeleteConflict) for a Conflict and (false, nil) for
// NotFound.
func DeleteParent(ctx context.Context, client *dynamicclientset.ResourceClient, parent *unstructured.Unstructured) (deleted bool, err error) {
	uid := parent.GetUID()
	resourceVersion := parent.GetResourceVersion()
	propagation := metav1.DeletePropagationBackground
	options := metav1.DeleteOptions{
		Preconditions:     &metav1.Preconditions{UID: &uid, ResourceVersion: &resourceVersion},
		PropagationPolicy: &propagation,
	}
	err = client.Namespace(parent.GetNamespace()).Delete(ctx, parent.GetName(), options)
	switch {
	case err == nil:
		return true, nil
	case apierrors.IsNotFound(err):
		return false, nil
	case apierrors.IsConflict(err):
		return false, ErrParentDeleteConflict
	default:
		return false, fmt.Errorf("can't delete %v %v/%v: %w", parent.GetKind(), parent.GetNamespace(), parent.GetName(), err)
	}
}
