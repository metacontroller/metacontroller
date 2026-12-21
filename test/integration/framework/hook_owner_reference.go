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

package framework

import (
	"context"
	"encoding/json"
	"sync/atomic"

	apiextensions "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
)

const hookOwnerReferenceChildName = "child"

// HookOwnerReferenceCase is the input for the tests of issue 1412. The
// composite and the decorator suites use the same test, with dynamic apply
// and with server-side apply.
type HookOwnerReferenceCase struct {
	// Namespace is the namespace of the parent and the child. Use a unique
	// value for each test.
	Namespace string
	// KindPrefix makes the CRD kinds unique for each test.
	KindPrefix string
	// Decorator tells the test to create a DecoratorController. Else the
	// test creates a CompositeController.
	Decorator bool
	// Controller is the value of the controller field of the owner
	// reference to the parent that the hook returns. Nil leaves the field
	// unset.
	Controller *bool
}

// RunHookOwnerReference tests issue 1412. The sync hook returns a child with
// an owner reference to the parent. The owner reference does not have
// controller set to true. Metacontroller must create the child with a
// controller reference to the parent. Then the informer shows the child, and
// the next sync request contains the child. Then the hook changes the child.
// The update must keep the controller reference.
func (f *Fixture) RunHookOwnerReference(tc HookOwnerReferenceCase) {
	t := f.t
	f.CreateNamespace(tc.Namespace)
	parentCRD, parentClient := f.CreateCRD(tc.KindPrefix+"Parent", apiextensions.NamespaceScoped)
	childCRD, childClient := f.CreateCRD(tc.KindPrefix+"Child", apiextensions.NamespaceScoped)
	children := childClient.Namespace(tc.Namespace)

	childrenField := "children"
	parentField := "parent"
	if tc.Decorator {
		childrenField = "attachments"
		parentField = "object"
	}
	// The composite controller claims only the children that match the
	// selector of the parent.
	selector := map[string]string{SelectorLabel: tc.Namespace}
	var desiredValue atomic.Value
	desiredValue.Store("old")
	// observedValue is the spec value of the child in the last sync request
	// that contains the child.
	var observedValue atomic.Value
	observedValue.Store("")
	var calls atomic.Int32
	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		defer calls.Add(1)
		var req map[string]json.RawMessage
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		var parent unstructured.Unstructured
		if err := json.Unmarshal(req[parentField], &parent.Object); err != nil {
			return nil, err
		}
		var observed map[string]map[string]*unstructured.Unstructured
		if err := json.Unmarshal(req[childrenField], &observed); err != nil {
			return nil, err
		}
		for _, group := range observed {
			if child, ok := group[hookOwnerReferenceChildName]; ok {
				value, _, _ := unstructured.NestedString(child.Object, "spec", "key")
				observedValue.Store(value)
			}
		}

		desired := UnstructuredCRD(childCRD, hookOwnerReferenceChildName)
		desired.SetLabels(selector)
		desired.SetOwnerReferences([]metav1.OwnerReference{{
			APIVersion: parent.GetAPIVersion(),
			Kind:       parent.GetKind(),
			Name:       parent.GetName(),
			UID:        parent.GetUID(),
			Controller: tc.Controller,
		}})
		desired.Object["spec"] = map[string]interface{}{"key": desiredValue.Load()}
		return json.Marshal(map[string]interface{}{
			childrenField:        []*unstructured.Unstructured{desired},
			"resyncAfterSeconds": 1,
		})
	})

	f.CreateControllerObject(newHookOwnerReferenceController(tc, hook.URL, *CRDResourceRule(parentCRD), *CRDResourceRule(childCRD)))

	parent := UnstructuredCRD(parentCRD, "parent")
	SetMatchLabels(t, parent, selector)
	parent, err := parentClient.Namespace(tc.Namespace).Create(context.TODO(), parent, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}

	// waitForChild waits until the child has the spec value, has a
	// controller reference to the parent, and the sync request contains the
	// child with the spec value.
	waitForChild := func(value string) {
		t.Helper()
		var refs []metav1.OwnerReference
		if err := f.Wait(func() (bool, error) {
			child, err := children.Get(context.TODO(), hookOwnerReferenceChildName, metav1.GetOptions{})
			if err != nil {
				return false, err
			}
			refs = child.GetOwnerReferences()
			got, _, _ := unstructured.NestedString(child.Object, "spec", "key")
			controller := metav1.GetControllerOf(child)
			return got == value && controller != nil && controller.UID == parent.GetUID() &&
				observedValue.Load() == value, nil
		}); err != nil {
			t.Fatalf("the sync request does not contain the child with the controller reference to the parent and the spec value %q: owner references %+v, observed spec value %q: %v", value, refs, observedValue.Load(), err)
		}
	}

	t.Logf("Waiting for the child with the controller reference...")
	waitForChild("old")

	t.Logf("Changing the desired child...")
	desiredValue.Store("new")
	waitForChild("new")

	// A CompositeController adopts a child without a controller reference.
	// Thus without the fix the child also gets a controller reference. But
	// then each sync removes the controller reference again, and the
	// adoption adds it again. The child must not change in later syncs.
	t.Logf("Checking that later syncs do not change the child...")
	before, err := children.Get(context.TODO(), hookOwnerReferenceChildName, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	callsBefore := calls.Load()
	if err := f.Wait(func() (bool, error) { return calls.Load() >= callsBefore+3, nil }); err != nil {
		t.Fatalf("the sync hook was not called again: %v", err)
	}
	after, err := children.Get(context.TODO(), hookOwnerReferenceChildName, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if after.GetResourceVersion() != before.GetResourceVersion() {
		t.Errorf("later syncs changed the child: resourceVersion %s, expected %s, owner references %+v", after.GetResourceVersion(), before.GetResourceVersion(), after.GetOwnerReferences())
	}
}

// newHookOwnerReferenceController returns the controller of
// RunHookOwnerReference. The update method of the child is InPlace.
func newHookOwnerReferenceController(tc HookOwnerReferenceCase, hookURL string, parentRule, childRule v1alpha1.ResourceRule) client.Object {
	meta := metav1.ObjectMeta{Namespace: metav1.NamespaceDefault, Name: tc.Namespace}
	hook := &v1alpha1.Hook{Webhook: &v1alpha1.Webhook{URL: &hookURL}}
	if tc.Decorator {
		return &v1alpha1.DecoratorController{
			ObjectMeta: meta,
			Spec: v1alpha1.DecoratorControllerSpec{
				ResyncPeriodSeconds: ptr.To[int32](3600),
				Resources:           []v1alpha1.DecoratorControllerResourceRule{{ResourceRule: parentRule}},
				Attachments: []v1alpha1.DecoratorControllerAttachmentRule{{
					ResourceRule:   childRule,
					UpdateStrategy: &v1alpha1.DecoratorControllerAttachmentUpdateStrategy{Method: v1alpha1.ChildUpdateInPlace},
				}},
				Hooks: &v1alpha1.DecoratorControllerHooks{Sync: hook},
			},
		}
	}
	return &v1alpha1.CompositeController{
		ObjectMeta: meta,
		Spec: v1alpha1.CompositeControllerSpec{
			ResyncPeriodSeconds: ptr.To[int32](3600),
			ParentResource:      v1alpha1.CompositeControllerParentResourceRule{ResourceRule: parentRule},
			ChildResources: []v1alpha1.CompositeControllerChildResourceRule{{
				ResourceRule:   childRule,
				UpdateStrategy: &v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateInPlace},
			}},
			Hooks: &v1alpha1.CompositeControllerHooks{Sync: hook},
		},
	}
}
