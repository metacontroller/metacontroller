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
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	controllerruntimezap "sigs.k8s.io/controller-runtime/pkg/log/zap"
)

const dataMarker = "marker-in-object-data"

func newUnstructuredSecret() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata": map[string]interface{}{
			"namespace": "default",
			"name":      "credentials",
			"uid":       "1234",
		},
		"data": map[string]interface{}{"password": dataMarker},
	}}
}

func TestRef_whenUnstructuredObject_returnsIdentityOnly(t *testing.T) {
	obj := newUnstructuredSecret()

	ref := Ref(obj)

	assert.Equal(t, ObjectRef{
		APIVersion: "v1",
		Kind:       "Secret",
		Namespace:  "default",
		Name:       "credentials",
		UID:        "1234",
	}, ref)
}

func TestRef_whenTypedObject_returnsIdentityOnly(t *testing.T) {
	obj := &corev1.Secret{
		TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "Secret"},
		ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "credentials", UID: "1234"},
		Data:       map[string][]byte{"password": []byte(dataMarker)},
	}

	ref := Ref(obj)

	assert.Equal(t, ObjectRef{
		APIVersion: "v1",
		Kind:       "Secret",
		Namespace:  "default",
		Name:       "credentials",
		UID:        "1234",
	}, ref)
}

func TestRef_whenObjectMetaOnly_returnsRefWithoutKind(t *testing.T) {
	obj := &metav1.ObjectMeta{Namespace: "default", Name: "credentials"}

	ref := Ref(obj)

	assert.Equal(t, ObjectRef{Namespace: "default", Name: "credentials"}, ref)
}

func TestRef_whenNilInterface_returnsEmptyRef(t *testing.T) {
	var obj metav1.Object

	ref := Ref(obj)

	assert.Equal(t, ObjectRef{}, ref)
}

func TestRef_whenNilPointer_returnsEmptyRef(t *testing.T) {
	var obj *unstructured.Unstructured

	ref := Ref(obj)

	assert.Equal(t, ObjectRef{}, ref)
}

func TestRef_whenDevelopmentLogger_doesNotWriteObjectData(t *testing.T) {
	var output bytes.Buffer
	InitLogging(&controllerruntimezap.Options{Development: true, DestWriter: &output})
	obj := newUnstructuredSecret()

	Logger.Info("Creating", "child", Ref(obj))

	assert.Contains(t, output.String(), `"kind":"Secret"`)
	assert.Contains(t, output.String(), `"name":"credentials"`)
	assert.NotContains(t, output.String(), dataMarker)
}

func TestInitLogging_whenDevelopmentAndFullObject_writesObjectData(t *testing.T) {
	var output bytes.Buffer
	InitLogging(&controllerruntimezap.Options{Development: true, DestWriter: &output})
	obj := newUnstructuredSecret()

	Logger.Info("Creating", "child", obj)

	// This test shows the problem that Ref prevents. If this test fails, the
	// logger no longer writes full objects.
	assert.Contains(t, output.String(), dataMarker)
}
