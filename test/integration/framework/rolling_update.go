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
	"fmt"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	v1 "metacontroller/pkg/controller/composite/api/v1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
)

// rollingUpdateChildSuffixes are the name suffixes of the children in the
// rolling update test. A rolling update moves one child for each sync, so the
// test needs more than one child.
var rollingUpdateChildSuffixes = []string{"a", "b", "c"}

// RollingUpdateCase is the input for RunCompositeRollingUpdate.
type RollingUpdateCase struct {
	// Namespace is the namespace of the parent and of the children. Use a
	// namespace that is unique for each test.
	Namespace string
	// KindPrefix is the prefix of the parent kind and the child kind. Use a
	// prefix that is unique for each test.
	KindPrefix string
	// Method is the update method of the children.
	Method v1alpha1.ChildUpdateMethod
	// GenerateSelector sets spec.generateSelector of the CompositeController.
	GenerateSelector bool
}

// RunCompositeRollingUpdate tests a rolling update of a CompositeController
// with namespaced children. The hook makes three children and copies
// spec.value of the parent to each child. The test changes spec.value of the
// parent and makes sure that Metacontroller updates all children and sets the
// condition Updated to True. It also compares the child UIDs. RollingRecreate
// must replace each child. RollingInPlace must keep each child.
func (f *Fixture) RunCompositeRollingUpdate(c RollingUpdateCase) {
	t := f.t
	t.Helper()
	namespace := c.Namespace
	labels := map[string]string{SelectorLabel: namespace}

	f.CreateNamespace(namespace)
	parentCRD, parentClient := f.CreateCRD(c.KindPrefix+"Parent", apiextensions.NamespaceScoped)
	childCRD, childClient := f.CreateCRD(c.KindPrefix+"Child", apiextensions.NamespaceScoped)
	parentClient = parentClient.Namespace(namespace)
	childClient = childClient.Namespace(namespace)

	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v1.CompositeHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		value, _, _ := unstructured.NestedString(req.Parent.Object, "spec", "value")
		children := make([]*unstructured.Unstructured, 0, len(rollingUpdateChildSuffixes))
		for _, suffix := range rollingUpdateChildSuffixes {
			child := UnstructuredCRD(childCRD, req.Parent.GetName()+"-"+suffix)
			child.SetLabels(labels)
			if err := unstructured.SetNestedField(child.Object, value, "spec", "value"); err != nil {
				return nil, err
			}
			children = append(children, child)
		}
		return json.Marshal(v1.CompositeHookResponse{Status: map[string]interface{}{}, Children: children})
	})

	f.createRollingUpdateController(namespace, hook.URL, parentCRD, childCRD, c)

	parent := UnstructuredCRD(parentCRD, namespace)
	// With a generated selector, Metacontroller ignores spec.selector. Do not
	// set it, so the test cannot pass with a selector from the parent.
	if !c.GenerateSelector {
		SetMatchLabels(t, parent, labels)
	}
	if err := unstructured.SetNestedField(parent.Object, "v1", "spec", "value"); err != nil {
		t.Fatal(err)
	}
	created, err := parentClient.Create(context.TODO(), parent, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("Waiting for the children with value v1...")
	f.waitForRollingUpdate(parentClient, childClient, namespace, "v1")
	if c.GenerateSelector {
		f.checkControllerUIDLabel(childClient, namespace, created.GetUID())
	}
	oldUIDs := f.childUIDs(childClient, namespace)

	t.Logf("Changing the parent spec to start a rolling update...")
	err = f.Wait(func() (bool, error) {
		live, err := parentClient.Get(context.TODO(), namespace, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		if err := unstructured.SetNestedField(live.Object, "v2", "spec", "value"); err != nil {
			return false, err
		}
		if _, err := parentClient.Update(context.TODO(), live, metav1.UpdateOptions{}); err != nil {
			return false, err
		}
		return true, nil
	})
	if err != nil {
		t.Fatalf("can't update parent: %v", err)
	}

	t.Logf("Waiting for all children with value v2...")
	f.waitForRollingUpdate(parentClient, childClient, namespace, "v2")
	if c.GenerateSelector {
		f.checkControllerUIDLabel(childClient, namespace, created.GetUID())
	}

	// The UID tells if the update method replaced the child or changed it in
	// place.
	newUIDs := f.childUIDs(childClient, namespace)
	for name, oldUID := range oldUIDs {
		replaced := newUIDs[name] != oldUID
		if c.Method == v1alpha1.ChildUpdateRollingRecreate && !replaced {
			t.Errorf("child %v has the same UID %v, but %v must replace it", name, oldUID, c.Method)
		}
		if c.Method == v1alpha1.ChildUpdateRollingInPlace && replaced {
			t.Errorf("child %v has a new UID %v, but %v must keep UID %v", name, newUIDs[name], c.Method, oldUID)
		}
	}
}

// controllerUIDLabel is the label key of the generated selector. It is the
// same key as in pkg/controller/composite. The test module cannot import that
// unexported constant.
const controllerUIDLabel = "controller-uid"

// checkControllerUIDLabel makes sure that each child has the controller-uid
// label with the UID of the parent. This proves that the controller used the
// generated selector.
func (f *Fixture) checkControllerUIDLabel(childClient *dynamicclientset.ResourceClient, parentName string, parentUID types.UID) {
	t := f.t
	t.Helper()
	for _, suffix := range rollingUpdateChildSuffixes {
		name := parentName + "-" + suffix
		child, err := childClient.Get(context.TODO(), name, metav1.GetOptions{})
		if err != nil {
			t.Fatalf("can't get child %v: %v", name, err)
		}
		if got := child.GetLabels()[controllerUIDLabel]; got != string(parentUID) {
			t.Errorf("child %v has label %v=%q, want %q", name, controllerUIDLabel, got, parentUID)
		}
	}
}

// childUIDs returns the UID of each child, by child name.
func (f *Fixture) childUIDs(childClient *dynamicclientset.ResourceClient, parentName string) map[string]types.UID {
	t := f.t
	t.Helper()
	uids := make(map[string]types.UID, len(rollingUpdateChildSuffixes))
	for _, suffix := range rollingUpdateChildSuffixes {
		name := parentName + "-" + suffix
		child, err := childClient.Get(context.TODO(), name, metav1.GetOptions{})
		if err != nil {
			t.Fatalf("can't get child %v: %v", name, err)
		}
		uids[name] = child.GetUID()
	}
	return uids
}

// createRollingUpdateController creates a CompositeController with the update
// method of the case. The controller has the method when Metacontroller
// starts it, so the test does not race with a restart of the controller.
func (f *Fixture) createRollingUpdateController(name, hookURL string, parentCRD, childCRD *apiextensions.CustomResourceDefinition, c RollingUpdateCase) {
	t := f.t
	t.Helper()
	cc := &v1alpha1.CompositeController{
		ObjectMeta: metav1.ObjectMeta{Namespace: metav1.NamespaceDefault, Name: name},
		Spec: v1alpha1.CompositeControllerSpec{
			// A long resync period makes sure that only changes start a sync.
			ResyncPeriodSeconds: ptr.To[int32](3600),
			GenerateSelector:    ptr.To(c.GenerateSelector),
			ParentResource:      v1alpha1.CompositeControllerParentResourceRule{ResourceRule: *CRDResourceRule(parentCRD)},
			ChildResources: []v1alpha1.CompositeControllerChildResourceRule{{
				ResourceRule:   *CRDResourceRule(childCRD),
				UpdateStrategy: &v1alpha1.CompositeControllerChildUpdateStrategy{Method: c.Method},
			}},
			Hooks: &v1alpha1.CompositeControllerHooks{
				Sync: &v1alpha1.Hook{Webhook: &v1alpha1.Webhook{URL: &hookURL}},
			},
		},
	}
	if err := f.metacontroller.Create(context.TODO(), cc); err != nil {
		t.Fatal(err)
	}
	f.deferTeardown(func() error {
		return f.metacontroller.Delete(context.TODO(), cc)
	})
}

// waitForRollingUpdate waits until all children have spec.value equal to
// want, and the parent has the condition Updated with status True.
func (f *Fixture) waitForRollingUpdate(parentClient, childClient *dynamicclientset.ResourceClient, parentName, want string) {
	t := f.t
	t.Helper()
	var last string
	err := f.Wait(func() (bool, error) {
		for _, suffix := range rollingUpdateChildSuffixes {
			child, err := childClient.Get(context.TODO(), parentName+"-"+suffix, metav1.GetOptions{})
			if apierrors.IsNotFound(err) {
				last = err.Error()
				return false, nil
			}
			if err != nil {
				return false, err
			}
			got, _, _ := unstructured.NestedString(child.Object, "spec", "value")
			if got != want {
				last = fmt.Sprintf("child %v has spec.value %q", child.GetName(), got)
				return false, nil
			}
		}
		live, err := parentClient.Get(context.TODO(), parentName, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		conditions, _, _ := unstructured.NestedSlice(live.Object, "status", "conditions")
		last = fmt.Sprintf("parent conditions: %v", conditions)
		for _, c := range conditions {
			condition, ok := c.(map[string]interface{})
			if ok && condition["type"] == "Updated" && condition["status"] == "True" {
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		t.Fatalf("rolling update to %q did not complete: %v, last state: %v", want, err, last)
	}
}
