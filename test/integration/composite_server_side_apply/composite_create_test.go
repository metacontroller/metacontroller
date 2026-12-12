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

package composite_server_side_apply

import (
	"context"
	"encoding/json"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	v1 "k8s.io/api/core/v1"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	v2 "metacontroller/pkg/controller/composite/api/v2"
	"metacontroller/test/integration/framework"
)

// configMapResourceRule returns the rule for ConfigMap children.
func configMapResourceRule() *v1alpha1.ResourceRule {
	return &v1alpha1.ResourceRule{APIVersion: "v1", Resource: "configmaps"}
}

// desiredConfigMap returns the ConfigMap that the sync hook returns.
func desiredConfigMap(namespace, name string, data map[string]interface{}) *unstructured.Unstructured {
	cm := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"data":       data,
	}}
	cm.SetNamespace(namespace)
	cm.SetName(name)
	cm.SetLabels(map[string]string{"test": namespace})
	return cm
}

// startConfigMapController creates a parent CRD, a CompositeController, and a
// parent. The sync hook returns one ConfigMap child with the name of the
// namespace and the data that data gives. The update method of the child is
// InPlace. The function returns the number of hook calls.
func startConfigMapController(t *testing.T, f *framework.Fixture, namespace, kind string, data func() map[string]interface{}) *atomic.Int32 {
	t.Helper()
	calls := &atomic.Int32{}
	parentCRD, parentClient := f.CreateCRD(kind, apiextensions.NamespaceScoped)
	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v2.CompositeHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		calls.Add(1)
		return json.Marshal(v2.CompositeHookResponse{
			Children:           []*unstructured.Unstructured{desiredConfigMap(namespace, namespace, data())},
			ResyncAfterSeconds: 1,
		})
	})
	v2Version := v1alpha1.HookVersionV2
	cc := f.CreateCompositeController(namespace, hook.URL, "", framework.CRDResourceRule(parentCRD), configMapResourceRule(), nil)
	cc.Spec.Hooks.Sync.Version = &v2Version
	cc.Spec.ChildResources[0].UpdateStrategy = &v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateInPlace}
	if err := f.MetacontrollerClient().Update(context.TODO(), cc); err != nil {
		t.Fatal(err)
	}
	parent := framework.UnstructuredCRD(parentCRD, namespace)
	framework.SetMatchLabels(t, parent, map[string]string{"test": namespace})
	if _, err := parentClient.Namespace(namespace).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	return calls
}

// TestServerSideApply_whenObjectWithSameNameExists_doesNotChangeIt tests
// issue 1383. An object with the name of the desired child exists, and the
// parent does not own it. Metacontroller must not change this object and must
// not add an owner reference to it.
func TestServerSideApply_whenObjectWithSameNameExists_doesNotChangeIt(t *testing.T) {
	const namespace = "test-ssa-create-existing"
	f := framework.NewFixture(t)
	defer f.TearDown()
	f.CreateNamespace(namespace)

	configMaps := f.Clientset().CoreV1().ConfigMaps(namespace)
	existing, err := configMaps.Create(context.TODO(), &v1.ConfigMap{
		// The object does not match the label selector of the parent. Thus
		// Metacontroller does not adopt it.
		ObjectMeta: metav1.ObjectMeta{Name: namespace},
		Data:       map[string]string{"key": "other"},
	}, metav1.CreateOptions{FieldManager: "other-client"})
	if err != nil {
		t.Fatal(err)
	}

	calls := startConfigMapController(t, f, namespace, "TestSSACreateExistingParent", func() map[string]interface{} {
		return map[string]interface{}{"key": "desired"}
	})

	// Each sync calls the hook before it creates the child. After three
	// calls, Metacontroller completed at least two syncs.
	if err := f.Wait(func() (bool, error) { return calls.Load() >= 3, nil }); err != nil {
		t.Fatalf("the sync hook was not called: %v", err)
	}

	got, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.ResourceVersion != existing.ResourceVersion {
		t.Errorf("Metacontroller changed the existing object: resourceVersion %s, want %s", got.ResourceVersion, existing.ResourceVersion)
	}
	if len(got.OwnerReferences) != 0 {
		t.Errorf("Metacontroller added owner references to the existing object: %v", got.OwnerReferences)
	}
	if got.Data["key"] != "other" {
		t.Errorf("Metacontroller changed the data of the existing object: %v", got.Data)
	}
	for _, entry := range got.ManagedFields {
		if entry.Manager == fieldManager {
			t.Errorf("Metacontroller owns fields of the existing object: %+v", entry)
		}
	}
}

// TestServerSideApply_whenChildIsCreated_removesFieldThatHookRemoves tests
// the managed fields after the create of issue 1383. Metacontroller creates
// the child with a create request. The API server records the fields of this
// request with the Update operation. Metacontroller must move them to the
// Apply operation. Otherwise the next apply does not remove a field that the
// hook no longer returns.
func TestServerSideApply_whenChildIsCreated_removesFieldThatHookRemoves(t *testing.T) {
	const namespace = "test-ssa-create-managed-fields"
	f := framework.NewFixture(t)
	defer f.TearDown()
	f.CreateNamespace(namespace)

	var withRemoved atomic.Bool
	withRemoved.Store(true)
	startConfigMapController(t, f, namespace, "TestSSACreateManagedFieldsParent", func() map[string]interface{} {
		if withRemoved.Load() {
			return map[string]interface{}{"kept": "1", "removed": "2"}
		}
		return map[string]interface{}{"kept": "1"}
	})

	configMaps := f.Clientset().CoreV1().ConfigMaps(namespace)
	var created *v1.ConfigMap
	err := f.Wait(func() (bool, error) {
		got, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		created = got
		return err == nil, err
	})
	if err != nil {
		t.Fatalf("the child was not created: %v", err)
	}
	if len(created.OwnerReferences) != 1 {
		t.Errorf("expected 1 owner reference on the child, got %v", created.OwnerReferences)
	}

	// The create and the change of the managed fields are two requests. Wait
	// until the managed fields show only the Apply operation.
	var operations []metav1.ManagedFieldsOperationType
	err = f.Wait(func() (bool, error) {
		got, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		operations = nil
		for _, entry := range got.ManagedFields {
			if entry.Manager == fieldManager {
				operations = append(operations, entry.Operation)
			}
		}
		return reflect.DeepEqual(operations, []metav1.ManagedFieldsOperationType{metav1.ManagedFieldsOperationApply}), nil
	})
	if err != nil {
		t.Fatalf("expected one managedFields entry of %q with the Apply operation, got %v: %v", fieldManager, operations, err)
	}

	withRemoved.Store(false)
	var data map[string]string
	err = f.Wait(func() (bool, error) {
		got, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		data = got.Data
		_, ok := got.Data["removed"]
		return !ok, nil
	})
	if err != nil {
		t.Fatalf("Metacontroller did not remove the field that the hook removed, data %v: %v", data, err)
	}
	if data["kept"] != "1" {
		t.Errorf("expected the kept field, got data %v", data)
	}
	// A short time lets more syncs run. The child must stay the same.
	time.Sleep(2 * time.Second)
	got, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Data, map[string]string{"kept": "1"}) {
		t.Errorf("expected data %v, got %v", map[string]string{"kept": "1"}, got.Data)
	}
}
