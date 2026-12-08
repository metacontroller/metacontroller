/*
Copyright 2019 Google Inc.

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

package framework

import (
	"context"
	"fmt"
	"strings"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/json"

	dynamicclientset "metacontroller/pkg/dynamic/clientset"
)

const (
	// APIGroup is the group used for CRDs created as part of the test.
	APIGroup = "test.metacontroller"
	// APIVersion is the group-version used for CRDs created as part of the test.
	APIVersion = APIGroup + "/v1"
)

// SelectorLabel is the label key that the tests use in the selector of a
// parent object.
const SelectorLabel = "test"

// SetMatchLabels sets spec.selector.matchLabels of obj. It stops the test if
// the operation fails.
func SetMatchLabels(t testing.TB, obj *unstructured.Unstructured, labels map[string]string) {
	t.Helper()
	if err := unstructured.SetNestedStringMap(obj.Object, labels, "spec", "selector", "matchLabels"); err != nil {
		t.Fatal(err)
	}
}

// CreateCRD generates a quick-and-dirty CRD for use in tests,
// and installs it in the test environment's API server.
func (f *Fixture) CreateCRD(kind string, scope apiextensionsv1.ResourceScope) (*apiextensionsv1.CustomResourceDefinition, *dynamicclientset.ResourceClient) {
	return f.createCRD(kind, scope, true, nil)
}

// CreateCRDWithSchema creates a CRD with the given OpenAPI schema. The API
// server validates each object of the CRD against this schema.
func (f *Fixture) CreateCRDWithSchema(kind string, scope apiextensionsv1.ResourceScope, schema *apiextensionsv1.JSONSchemaProps) (*apiextensionsv1.CustomResourceDefinition, *dynamicclientset.ResourceClient) {
	return f.createCRD(kind, scope, true, schema)
}

// CreateCRDWithoutStatusSubresource generates a quick-and-dirty CRD for use in tests, but without 'Status' subresource
// and installs it in the test environment's API server.
func (f *Fixture) CreateCRDWithoutStatusSubresource(kind string, scope apiextensionsv1.ResourceScope) (*apiextensionsv1.CustomResourceDefinition, *dynamicclientset.ResourceClient) {
	return f.createCRD(kind, scope, false, nil)
}

func (f *Fixture) createCRD(kind string, scope apiextensionsv1.ResourceScope, withSubresourceStatus bool, schema *apiextensionsv1.JSONSchemaProps) (*apiextensionsv1.CustomResourceDefinition, *dynamicclientset.ResourceClient) {
	singular := strings.ToLower(kind)
	plural := singular + "s"
	if schema == nil {
		xPreserveUnknownFields := true
		schema = &apiextensionsv1.JSONSchemaProps{
			XPreserveUnknownFields: &xPreserveUnknownFields,
		}
	}
	var subresources *apiextensionsv1.CustomResourceSubresources
	if withSubresourceStatus {
		subresources = &apiextensionsv1.CustomResourceSubresources{
			Status: &apiextensionsv1.CustomResourceSubresourceStatus{},
		}
	} else {
		subresources = nil
	}
	crd := &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{
			Name: fmt.Sprintf("%s.%s", plural, APIGroup),
		},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: APIGroup,
			Scope: scope,
			Names: apiextensionsv1.CustomResourceDefinitionNames{
				Singular: singular,
				Plural:   plural,
				Kind:     kind,
			},
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
				{
					Name:    "v1",
					Served:  true,
					Storage: true,
					Schema: &apiextensionsv1.CustomResourceValidation{
						OpenAPIV3Schema: schema,
					},
					Subresources: subresources,
				},
			},
		},
	}
	crd, err := f.apiextensions.CustomResourceDefinitions().Create(context.TODO(), crd, metav1.CreateOptions{})
	if err != nil {
		f.t.Fatal(err)
	}
	f.deferTeardown(func() error {
		return f.apiextensions.CustomResourceDefinitions().Delete(context.TODO(), crd.Name, metav1.DeleteOptions{})
	})

	f.t.Logf("Waiting for %v CRD to appear in API server discovery info...", kind)
	err = f.Wait(func() (bool, error) {
		return resourceMap.Get(APIVersion, plural) != nil, nil
	})
	if err != nil {
		f.t.Fatal(err)
	}

	client, err := f.dynamic.Resource(APIVersion, plural)
	if err != nil {
		f.t.Fatal(err)
	}

	f.t.Logf("Waiting for %v CRD client List() to succeed...", kind)
	err = f.Wait(func() (bool, error) {
		_, err := client.List(context.TODO(), metav1.ListOptions{})
		return err == nil, err
	})
	if err != nil {
		f.t.Fatal(err)
	}

	return crd, client
}

// UnstructuredCRD creates a new Unstructured object for the given CRD.
func UnstructuredCRD(crd *apiextensionsv1.CustomResourceDefinition, name string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion(crd.Spec.Group + "/" + crd.Spec.Versions[0].Name)
	obj.SetKind(crd.Spec.Names.Kind)
	obj.SetName(name)
	return obj
}

// UnstructuredJSON creates a new Unstructured object from the given JSON.
// It panics on a decode error because it's meant for use with hard-coded test
// data.
func UnstructuredJSON(apiVersion, kind, name, jsonStr string) *unstructured.Unstructured {
	obj := map[string]interface{}{}
	if err := json.Unmarshal([]byte(jsonStr), &obj); err != nil {
		panic(err)
	}
	u := &unstructured.Unstructured{Object: obj}
	u.SetAPIVersion(apiVersion)
	u.SetKind(kind)
	u.SetName(name)
	return u
}
