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
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	v1 "k8s.io/api/core/v1"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	v2 "metacontroller/pkg/controller/composite/api/v2"
	"metacontroller/test/integration/framework"
)

// createFieldManager is the field manager of the create requests of
// Metacontroller for server-side apply.
const createFieldManager = fieldManager + "-create"

// eventWindow is the time in which waitForSyncsWithoutChildError reads the
// events again. eventPollInterval is the time between two reads.
const (
	eventWindow       = 2 * time.Second
	eventPollInterval = 200 * time.Millisecond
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
// namespace and the data that data gives. If data returns nil, the hook
// returns an error. Then the sync stops before Metacontroller changes a child. The update method of the child is
// InPlace. The function returns the number of hook calls and the parent.
func startConfigMapController(t *testing.T, f *framework.Fixture, namespace, kind string, data func() map[string]interface{}) (*atomic.Int32, *unstructured.Unstructured) {
	t.Helper()
	calls := &atomic.Int32{}
	parentCRD, parentClient := f.CreateCRD(kind, apiextensions.NamespaceScoped)
	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v2.CompositeHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		defer calls.Add(1)
		d := data()
		if d == nil {
			return nil, errors.New("the test stops the sync")
		}
		return json.Marshal(v2.CompositeHookResponse{
			Children:           []*unstructured.Unstructured{desiredConfigMap(namespace, namespace, d)},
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
	created, err := parentClient.Namespace(namespace).Create(context.TODO(), parent, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return calls, created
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

	calls, _ := startConfigMapController(t, f, namespace, "TestSSACreateExistingParent", func() map[string]interface{} {
		return map[string]interface{}{"key": "desired"}
	})

	// Wait for the first sync. Then wait for more syncs that try to create
	// the child and get AlreadyExists. AlreadyExists is not a child error.
	if err := f.Wait(func() (bool, error) { return calls.Load() >= 1, nil }); err != nil {
		t.Fatalf("the sync hook was not called: %v", err)
	}
	waitForSyncsWithoutChildError(t, f, namespace, calls)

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

// metacontrollerEntries returns the managedFields entries of the field
// manager of Metacontroller and of its create field manager, as
// "manager/operation".
func metacontrollerEntries(cm *v1.ConfigMap) []string {
	var entries []string
	for _, entry := range cm.ManagedFields {
		if entry.Manager == fieldManager || entry.Manager == createFieldManager {
			entries = append(entries, entry.Manager+"/"+string(entry.Operation))
		}
	}
	return entries
}

// waitForOnlyApplyEntry waits until the child has only the Apply entry of
// Metacontroller.
func waitForOnlyApplyEntry(t *testing.T, f *framework.Fixture, namespace string) {
	t.Helper()
	want := []string{fieldManager + "/Apply"}
	var entries []string
	err := f.Wait(func() (bool, error) {
		got, err := f.Clientset().CoreV1().ConfigMaps(namespace).Get(context.TODO(), namespace, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		entries = metacontrollerEntries(got)
		return reflect.DeepEqual(entries, want), nil
	})
	if err != nil {
		t.Fatalf("expected the managedFields entries %v, got %v: %v", want, entries, err)
	}
}

// waitForSyncsWithoutChildError waits for more syncs. Then it makes sure that
// no sync failed with a child error. A sync calls the hook before it manages
// the children. Three more hook calls show that at least two more syncs
// completed. If a sync fails to manage the children, Metacontroller records a
// SyncError event on the parent. The event recorder writes the events in the
// background. Thus the function reads the events again during eventWindow.
func waitForSyncsWithoutChildError(t *testing.T, f *framework.Fixture, namespace string, calls *atomic.Int32) {
	t.Helper()
	callsBefore := calls.Load()
	if err := f.Wait(func() (bool, error) { return calls.Load() >= callsBefore+3, nil }); err != nil {
		t.Fatalf("no more syncs: %v", err)
	}
	// Read the events a few times in a short window. The event recorder can
	// write the event of the last sync after the first read.
	deadline := time.Now().Add(eventWindow)
	for {
		events, err := f.Clientset().CoreV1().Events(namespace).List(context.TODO(), metav1.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events.Items {
			if e.Reason == "SyncError" && strings.Contains(e.Message, "can't reconcile children") {
				t.Fatalf("a sync failed to manage the children: %s", e.Message)
			}
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(eventPollInterval)
	}
}

// waitForRemovedField waits until the child does not have the "removed" key.
// Then it waits for more syncs without a child error and makes sure that the
// data of the child is {"kept": "1"}.
func waitForRemovedField(t *testing.T, f *framework.Fixture, namespace string, calls *atomic.Int32) {
	t.Helper()
	configMaps := f.Clientset().CoreV1().ConfigMaps(namespace)
	var data map[string]string
	err := f.Wait(func() (bool, error) {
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
	waitForSyncsWithoutChildError(t, f, namespace, calls)
	got, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"kept": "1"}; !reflect.DeepEqual(got.Data, want) {
		t.Errorf("expected data %v, got %v", want, got.Data)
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
	calls, _ := startConfigMapController(t, f, namespace, "TestSSACreateManagedFieldsParent", func() map[string]interface{} {
		if withRemoved.Load() {
			return map[string]interface{}{"kept": "1", "removed": "2"}
		}
		return map[string]interface{}{"kept": "1"}
	})

	var created *v1.ConfigMap
	err := f.Wait(func() (bool, error) {
		got, err := f.Clientset().CoreV1().ConfigMaps(namespace).Get(context.TODO(), namespace, metav1.GetOptions{})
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

	// The create and the change of the managed fields are two requests.
	waitForOnlyApplyEntry(t, f, namespace)

	withRemoved.Store(false)
	waitForRemovedField(t, f, namespace, calls)
}

// TestServerSideApply_whenOwnershipPatchFailedAfterCreate_movesFieldsOnNextSync
// tests the recovery after a failed move of the managed fields. The test
// makes the state after such a failure. In this state, the parent owns the
// child. The child has only the Update entry of the create field manager. The
// sync hook fails until the test made this state. Then the next sync must
// move the fields to the Apply entry and remove the field that the hook no
// longer returns.
func TestServerSideApply_whenOwnershipPatchFailedAfterCreate_movesFieldsOnNextSync(t *testing.T) {
	const namespace = "test-ssa-create-recovery"
	f := framework.NewFixture(t)
	defer f.TearDown()
	f.CreateNamespace(namespace)

	var hookReturnsChild atomic.Bool
	calls, parent := startConfigMapController(t, f, namespace, "TestSSACreateRecoveryParent", func() map[string]interface{} {
		if !hookReturnsChild.Load() {
			return nil
		}
		return map[string]interface{}{"kept": "1"}
	})
	if err := f.Wait(func() (bool, error) { return calls.Load() >= 1, nil }); err != nil {
		t.Fatalf("the sync hook was not called: %v", err)
	}

	controllerRef := metav1.OwnerReference{
		APIVersion:         parent.GetAPIVersion(),
		Kind:               parent.GetKind(),
		Name:               parent.GetName(),
		UID:                parent.GetUID(),
		Controller:         ptr.To(true),
		BlockOwnerDeletion: ptr.To(true),
	}
	child := &v1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:            namespace,
			Labels:          map[string]string{"test": namespace},
			OwnerReferences: []metav1.OwnerReference{controllerRef},
		},
		Data: map[string]string{"kept": "1", "removed": "2"},
	}
	configMaps := f.Clientset().CoreV1().ConfigMaps(namespace)
	created, err := configMaps.Create(context.TODO(), child, metav1.CreateOptions{FieldManager: createFieldManager})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := metacontrollerEntries(created), []string{createFieldManager + "/Update"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("expected the managedFields entries %v after the create, got %v", want, got)
	}

	hookReturnsChild.Store(true)
	waitForRemovedField(t, f, namespace, calls)
	waitForOnlyApplyEntry(t, f, namespace)
}
