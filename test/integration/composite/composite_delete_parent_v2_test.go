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
	"encoding/json"
	"sync/atomic"
	"testing"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/util/retry"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	v2 "metacontroller/pkg/controller/composite/api/v2"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	"metacontroller/pkg/events"
	"metacontroller/test/integration/framework"
)

// deleteParentMarker is the spec field that tells the test hook to set
// deleteParent in the sync response.
const deleteParentMarker = "deleteMe"

// deleteParentTest has the objects of one deleteParent test.
type deleteParentTest struct {
	namespace      string
	labels         map[string]string
	parentCRD      *apiextensions.CustomResourceDefinition
	parentClient   *dynamicclientset.ResourceClient
	childCRD       *apiextensions.CustomResourceDefinition
	childClient    *dynamicclientset.ResourceClient
	finalizeCalled atomic.Bool
	// noChild tells the sync hook to return no child.
	noChild atomic.Bool
}

// setupDeleteParentTest creates a CompositeController with a v2 sync hook.
// The hook returns one child. If the parent has the marker in its spec, the
// hook also sets deleteParent. If withFinalize is true, the controller also
// has a finalize hook that returns finalized: true. ignoreStatusChanges sets
// the field of the same name in the parent rule. The name must be unique in
// the suite.
func setupDeleteParentTest(t *testing.T, f *framework.Fixture, name, kind string, withFinalize, ignoreStatusChanges bool) *deleteParentTest {
	t.Helper()
	tc := &deleteParentTest{namespace: name, labels: map[string]string{"test": name}}
	f.CreateNamespace(name)
	tc.parentCRD, tc.parentClient = f.CreateCRD(kind+"Parent", apiextensions.NamespaceScoped)
	tc.childCRD, tc.childClient = f.CreateCRD(kind+"Child", apiextensions.NamespaceScoped)

	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v2.CompositeHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		if req.Finalizing {
			tc.finalizeCalled.Store(true)
			// Metacontroller ignores deleteParent from the finalize hook.
			return json.Marshal(v2.CompositeHookResponse{Children: []*unstructured.Unstructured{}, Finalized: true, DeleteParent: true})
		}
		child := framework.UnstructuredCRD(tc.childCRD, req.Parent.GetName())
		child.SetLabels(tc.labels)
		marker, _, _ := unstructured.NestedBool(req.Parent.Object, "spec", deleteParentMarker)
		if tc.noChild.Load() {
			return json.Marshal(v2.CompositeHookResponse{Children: []*unstructured.Unstructured{}, DeleteParent: marker})
		}
		return json.Marshal(v2.CompositeHookResponse{
			Children:     []*unstructured.Unstructured{child},
			DeleteParent: marker,
		})
	})

	v2Version := v1alpha1.HookVersionV2
	hooks := &v1alpha1.CompositeControllerHooks{
		Sync: &v1alpha1.Hook{Webhook: &v1alpha1.Webhook{URL: &hook.URL}, Version: &v2Version},
	}
	if withFinalize {
		hooks.Finalize = &v1alpha1.Hook{Webhook: &v1alpha1.Webhook{URL: &hook.URL}, Version: &v2Version}
	}
	// Create the controller with all hooks at one time. An update after the
	// create can let the first sync run without the finalize hook.
	cc := &v1alpha1.CompositeController{
		ObjectMeta: metav1.ObjectMeta{Namespace: metav1.NamespaceDefault, Name: name},
		Spec: v1alpha1.CompositeControllerSpec{
			ResyncPeriodSeconds: ptr.To[int32](3600),
			ParentResource: v1alpha1.CompositeControllerParentResourceRule{
				ResourceRule:        *framework.CRDResourceRule(tc.parentCRD),
				IgnoreStatusChanges: ptr.To(ignoreStatusChanges),
			},
			ChildResources: []v1alpha1.CompositeControllerChildResourceRule{
				{ResourceRule: *framework.CRDResourceRule(tc.childCRD)},
			},
			Hooks: hooks,
		},
	}
	f.CreateControllerObject(cc)
	return tc
}

// createParent creates the parent. If deleteMe is true, the parent has the
// marker in its spec. ownerReferences can be nil.
func (tc *deleteParentTest) createParent(t *testing.T, deleteMe bool, ownerReferences []metav1.OwnerReference) {
	t.Helper()
	parent := framework.UnstructuredCRD(tc.parentCRD, tc.namespace)
	framework.SetMatchLabels(t, parent, tc.labels)
	if err := unstructured.SetNestedField(parent.Object, deleteMe, "spec", deleteParentMarker); err != nil {
		t.Fatal(err)
	}
	parent.SetOwnerReferences(ownerReferences)
	if _, err := tc.parentClient.Namespace(tc.namespace).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
}

func (tc *deleteParentTest) waitForParentGone(t *testing.T, f *framework.Fixture) {
	t.Helper()
	err := f.Wait(func() (bool, error) {
		_, err := tc.parentClient.Namespace(tc.namespace).Get(context.TODO(), tc.namespace, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
	if err != nil {
		t.Fatalf("parent is not gone: %v", err)
	}
}

func (tc *deleteParentTest) waitForChild(t *testing.T, f *framework.Fixture) {
	t.Helper()
	err := f.Wait(func() (bool, error) {
		_, err := tc.childClient.Namespace(tc.namespace).Get(context.TODO(), tc.namespace, metav1.GetOptions{})
		return err == nil, err
	})
	if err != nil {
		t.Fatalf("child was not created: %v", err)
	}
}

func (tc *deleteParentTest) requireNoChild(t *testing.T) {
	t.Helper()
	_, err := tc.childClient.Namespace(tc.namespace).Get(context.TODO(), tc.namespace, metav1.GetOptions{})
	if !apierrors.IsNotFound(err) {
		t.Fatalf("expected no child, got error: %v", err)
	}
}

// TestDeleteParent_whenHookSetsDeleteParent_deletesParentAndCreatesNoChild
// tests that Metacontroller deletes the parent and does not manage the
// children. The child is never created.
func TestDeleteParent_whenHookSetsDeleteParent_deletesParentAndCreatesNoChild(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	tc := setupDeleteParentTest(t, f, "cc-delete-parent", "CCDeleteParent", false, false)

	tc.createParent(t, true, nil)

	tc.waitForParentGone(t, f)
	if err := f.WaitForEvent(tc.namespace, events.ReasonParentDeleted); err != nil {
		t.Fatalf("no %s event: %v", events.ReasonParentDeleted, err)
	}
	tc.requireNoChild(t)
}

// TestDeleteParent_whenParentHasControllerReference_refusesDelete tests that
// Metacontroller does not delete a parent that another controller owns. It
// manages the children as normal.
func TestDeleteParent_whenParentHasControllerReference_refusesDelete(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	tc := setupDeleteParentTest(t, f, "cc-delete-parent-owned", "CCDeleteParentOwned", false, false)

	// The API server does not check that the owner exists.
	tc.createParent(t, true, []metav1.OwnerReference{{
		APIVersion: "v1", Kind: "ConfigMap", Name: "owner", UID: "11111111-1111-1111-1111-111111111111", Controller: ptr.To(true),
	}})

	if err := f.WaitForEvent(tc.namespace, events.ReasonParentDeleteRefused, "controller reference"); err != nil {
		t.Fatalf("no %s event: %v", events.ReasonParentDeleteRefused, err)
	}
	tc.waitForChild(t, f)
	if _, err := tc.parentClient.Namespace(tc.namespace).Get(context.TODO(), tc.namespace, metav1.GetOptions{}); err != nil {
		t.Fatalf("parent is gone: %v", err)
	}
}

// TestDeleteParent_whenControllerHasFinalizeHook_callsFinalizeHook tests that
// the finalize hook runs after the delete, and that the parent is gone after
// the hook returns finalized: true.
func TestDeleteParent_whenControllerHasFinalizeHook_callsFinalizeHook(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	tc := setupDeleteParentTest(t, f, "cc-delete-parent-finalize", "CCDeleteParentFinalize", true, false)

	tc.createParent(t, true, nil)

	tc.waitForParentGone(t, f)
	if !tc.finalizeCalled.Load() {
		t.Fatal("finalize hook was not called")
	}
	if err := f.WaitForEvent(tc.namespace, events.ReasonParentDeleted); err != nil {
		t.Fatalf("no %s event: %v", events.ReasonParentDeleted, err)
	}
}

// TestDeleteParent_whenControllerReferenceIsRemoved_deletesParent tests that
// Metacontroller syncs the parent again when only its owner references
// change, also with ignoreStatusChanges. Then the refused delete can occur.
func TestDeleteParent_whenControllerReferenceIsRemoved_deletesParent(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	tc := setupDeleteParentTest(t, f, "cc-delete-parent-released", "CCDeleteParentReleased", false, true)
	// Without a child, no child event can start a sync. Only the change of
	// the owner references can start it.
	tc.noChild.Store(true)

	tc.createParent(t, true, []metav1.OwnerReference{{
		APIVersion: "v1", Kind: "ConfigMap", Name: "owner", UID: "11111111-1111-1111-1111-111111111111", Controller: ptr.To(true),
	}})
	if err := f.WaitForEvent(tc.namespace, events.ReasonParentDeleteRefused, "controller reference"); err != nil {
		t.Fatalf("no %s event: %v", events.ReasonParentDeleteRefused, err)
	}

	// Remove the controller reference. This changes only the owner references.
	// Metacontroller can update the status at the same time, so try again on
	// a conflict.
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		parent, err := tc.parentClient.Namespace(tc.namespace).Get(context.TODO(), tc.namespace, metav1.GetOptions{})
		if err != nil {
			return err
		}
		parent.SetOwnerReferences(nil)
		_, err = tc.parentClient.Namespace(tc.namespace).Update(context.TODO(), parent, metav1.UpdateOptions{})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	tc.waitForParentGone(t, f)
}
