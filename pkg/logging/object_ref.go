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

package logging

import (
	"reflect"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
)

// ObjectRef identifies a Kubernetes object in a log entry. It does not contain
// the spec, the status, or the data of the object.
type ObjectRef struct {
	APIVersion string    `json:"apiVersion,omitempty"`
	Kind       string    `json:"kind,omitempty"`
	Namespace  string    `json:"namespace,omitempty"`
	Name       string    `json:"name,omitempty"`
	UID        types.UID `json:"uid,omitempty"`
}

// Ref returns a reference to obj for a log entry.
//
// Do not give a full object to the logger. In development mode, the logger
// writes all the fields of the object. Then the log can contain the data of a
// Secret. Give the result of Ref to the logger instead.
//
// Ref returns an empty ObjectRef if obj is nil.
func Ref(obj metav1.Object) ObjectRef {
	if obj == nil {
		return ObjectRef{}
	}
	if v := reflect.ValueOf(obj); v.Kind() == reflect.Pointer && v.IsNil() {
		return ObjectRef{}
	}
	ref := ObjectRef{
		Namespace: obj.GetNamespace(),
		Name:      obj.GetName(),
		UID:       obj.GetUID(),
	}
	if typed, ok := obj.(interface{ GetObjectKind() schema.ObjectKind }); ok {
		ref.APIVersion, ref.Kind = typed.GetObjectKind().GroupVersionKind().ToAPIVersionAndKind()
	}
	return ref
}
