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

package composite

import (
	"context"
	"testing"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"metacontroller/test/integration/framework"
)

// TestCreateDryRun_whenObjectExists_validatesBeforeExistenceCheck examines
// the API server behavior that the server-side apply recreate uses. A create
// dry-run of an object with the name of an existing object returns
// AlreadyExists only if the object is valid. If the object is not valid, the
// API server returns Invalid.
func TestCreateDryRun_whenObjectExists_validatesBeforeExistenceCheck(t *testing.T) {
	ns := "test-create-dry-run"
	name := "child"
	f := framework.NewFixture(t)
	defer f.TearDown()
	f.CreateNamespace(ns)
	_, client := f.CreateCRDWithSchema("CreateDryRunChild", apiextensions.NamespaceScoped, &apiextensions.JSONSchemaProps{
		Type: "object",
		Properties: map[string]apiextensions.JSONSchemaProps{
			"spec": {
				Type:     "object",
				Required: []string{"key"},
				Properties: map[string]apiextensions.JSONSchemaProps{
					"key": {
						Type: "string",
						Enum: []apiextensions.JSON{{Raw: []byte(`"a"`)}, {Raw: []byte(`"b"`)}},
					},
				},
			},
		},
	})
	newChild := func(spec map[string]interface{}) *unstructured.Unstructured {
		child := framework.UnstructuredJSON(framework.APIVersion, "CreateDryRunChild", name, `{}`)
		child.SetNamespace(ns)
		child.Object["spec"] = spec
		return child
	}
	if _, err := client.Namespace(ns).Create(context.TODO(), newChild(map[string]interface{}{"key": "a"}), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	dryRun := metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}, FieldManager: "metacontroller"}

	_, validErr := client.Namespace(ns).Create(context.TODO(), newChild(map[string]interface{}{"key": "b"}), dryRun)
	_, enumErr := client.Namespace(ns).Create(context.TODO(), newChild(map[string]interface{}{"key": "c"}), dryRun)
	_, requiredErr := client.Namespace(ns).Create(context.TODO(), newChild(map[string]interface{}{}), dryRun)

	if !apierrors.IsAlreadyExists(validErr) {
		t.Errorf("expected AlreadyExists for a valid object, got %v (reason %q)", validErr, apierrors.ReasonForError(validErr))
	}
	if !apierrors.IsInvalid(enumErr) {
		t.Errorf("expected Invalid for a value that is not in the enum, got %v (reason %q)", enumErr, apierrors.ReasonForError(enumErr))
	}
	if !apierrors.IsInvalid(requiredErr) {
		t.Errorf("expected Invalid for a missing required field, got %v (reason %q)", requiredErr, apierrors.ReasonForError(requiredErr))
	}
	t.Logf("valid: %v; enum: %v; required: %v", validErr, enumErr, requiredErr)
}
