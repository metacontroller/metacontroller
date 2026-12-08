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
	"reflect"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// SkipParentUpdate returns true if a parent with ignoreStatusChanges: true
// does not need a sync for this update.
//
// The parent needs a sync if its generation, labels, annotations, or owner
// references changed, or if it has a deletion timestamp. The owner references
// are in the list because they can change the result of deleteParent.
//
// A resync event gives the same pointer for old and cur. The function does not
// skip it, so that periodic syncs continue.
func SkipParentUpdate(old, cur interface{}) bool {
	parentOld, ok := old.(*unstructured.Unstructured)
	if !ok {
		return false
	}
	parentCur, ok := cur.(*unstructured.Unstructured)
	if !ok {
		return false
	}
	return parentOld != parentCur &&
		parentOld.GetGeneration() == parentCur.GetGeneration() &&
		reflect.DeepEqual(parentOld.GetLabels(), parentCur.GetLabels()) &&
		reflect.DeepEqual(parentOld.GetAnnotations(), parentCur.GetAnnotations()) &&
		reflect.DeepEqual(parentOld.GetOwnerReferences(), parentCur.GetOwnerReferences()) &&
		parentCur.GetDeletionTimestamp() == nil
}
