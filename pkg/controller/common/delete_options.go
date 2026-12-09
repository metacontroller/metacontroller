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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
)

// ValidateGracePeriodSeconds returns an error if the grace period from a hook
// response is negative. Nil means that the hook did not set a grace period.
func ValidateGracePeriodSeconds(gracePeriodSeconds *int64) error {
	if gracePeriodSeconds != nil && *gracePeriodSeconds < 0 {
		return fmt.Errorf("invalid gracePeriodSeconds %d: the value must not be negative", *gracePeriodSeconds)
	}
	return nil
}

// childDeleteOptions returns the options for the first delete of a child.
// It sets the UID precondition and background propagation. It sets the grace
// period only if the value is not nil.
func childDeleteOptions(uid types.UID, gracePeriodSeconds *int64) metav1.DeleteOptions {
	// Explicitly request deletion propagation, which is what users expect,
	// since some objects default to orphaning for backwards compatibility.
	propagation := metav1.DeletePropagationBackground
	return metav1.DeleteOptions{
		Preconditions:      &metav1.Preconditions{UID: &uid},
		PropagationPolicy:  &propagation,
		GracePeriodSeconds: gracePeriodSeconds,
	}
}

// ssaRecreateDeleteOptions returns the options for the delete of a child for a
// server-side apply recreate. It adds the resourceVersion precondition to the
// options of childDeleteOptions. If another client changes the child after the
// dry run, the API server returns a Conflict error and does not delete it.
func ssaRecreateDeleteOptions(obj *unstructured.Unstructured) metav1.DeleteOptions {
	options := childDeleteOptions(obj.GetUID(), nil)
	resourceVersion := obj.GetResourceVersion()
	options.Preconditions.ResourceVersion = &resourceVersion
	return options
}

// shortenDeleteOptions returns the options for a second delete of a child that
// is pending deletion. The second delete makes the grace period shorter.
// It returns false if the grace period is nil, or if it is not shorter than
// the grace period of the child.
//
// The options have no propagation policy. An explicit policy removes the
// orphan and foreground finalizers that another client set on the child.
func shortenDeleteOptions(obj *unstructured.Unstructured, gracePeriodSeconds *int64) (metav1.DeleteOptions, bool) {
	current := obj.GetDeletionGracePeriodSeconds()
	if gracePeriodSeconds == nil || current == nil || *gracePeriodSeconds >= *current {
		return metav1.DeleteOptions{}, false
	}
	uid := obj.GetUID()
	return metav1.DeleteOptions{
		Preconditions:      &metav1.Preconditions{UID: &uid},
		GracePeriodSeconds: gracePeriodSeconds,
	}, true
}

// removedChildDeleteOptions returns the options for the delete of a child that
// the hook response does not contain. It returns false if Metacontroller must
// not send a delete.
func removedChildDeleteOptions(obj *unstructured.Unstructured, gracePeriodSeconds *int64) (metav1.DeleteOptions, bool) {
	if obj.GetDeletionTimestamp() == nil {
		return childDeleteOptions(obj.GetUID(), gracePeriodSeconds), true
	}
	return shortenDeleteOptions(obj, gracePeriodSeconds)
}
