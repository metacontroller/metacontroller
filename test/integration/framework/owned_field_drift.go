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
	"testing"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
)

const (
	ownedFieldDriftChildName = "child"
	// ownedFieldDriftLabel is the label that the hook sets and that another
	// client changes.
	ownedFieldDriftLabel   = "app"
	ownedFieldDriftDesired = "desired"
	ownedFieldDriftOther   = "other"
	// ownedFieldDriftManager is the field manager of the other client.
	ownedFieldDriftManager = "test-other-manager"
	// ssaFieldManager is the field manager that TestMainWithServerSideApply
	// sets.
	ssaFieldManager = "metacontroller"
)

// OwnedFieldDriftCase is the input for the tests of issue 1393. The composite
// and the decorator suites with server-side apply use the same tests.
type OwnedFieldDriftCase struct {
	// Namespace is the namespace of the parent and the child. Use a unique
	// value for each test.
	Namespace string
	// KindPrefix makes the CRD kinds unique for each test.
	KindPrefix string
	// ChildrenField is the JSON field of the children in the hook response:
	// "children" (composite) or "attachments" (decorator).
	ChildrenField string
	// Method is the update method of the child rule.
	Method v1alpha1.ChildUpdateMethod
	// LabelFromOtherClientFirst tells the test to set the label on the child
	// with another client before the hook returns the label. Then the label
	// already has the desired value when Metacontroller applies it.
	LabelFromOtherClientFirst bool
	// NewController returns the controller that the test creates. The child
	// rule must use method as its update method.
	NewController func(hookURL string, parentRule, childRule v1alpha1.ResourceRule, method v1alpha1.ChildUpdateMethod) client.Object
}

// RunOwnedFieldDrift tests issue 1393. The hook returns a child with a label.
// Then another client changes this label. The label change does not change
// the generation of the child. Metacontroller must apply the desired child
// again and set the label back to the hook value. The InPlace method must
// keep the child. The Recreate methods must replace the child.
//
// If LabelFromOtherClientFirst is true, another client sets the label to the
// desired value before the hook returns the label. The test then waits until
// the field manager of Metacontroller owns the label. Only then can
// Metacontroller find a later change of the label.
func (f *Fixture) RunOwnedFieldDrift(tc OwnedFieldDriftCase) {
	t := f.t
	f.CreateNamespace(tc.Namespace)
	parentCRD, parentClient := f.CreateCRD(tc.KindPrefix+"Parent", apiextensions.NamespaceScoped)
	childCRD, childClient := f.CreateCRD(tc.KindPrefix+"Child", apiextensions.NamespaceScoped)
	children := childClient.Namespace(tc.Namespace)

	// The composite controller claims only the children that match the
	// selector of the parent.
	selector := map[string]string{SelectorLabel: tc.Namespace}
	var hookSetsLabel atomic.Bool
	hookSetsLabel.Store(!tc.LabelFromOtherClientFirst)
	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		desired := UnstructuredCRD(childCRD, ownedFieldDriftChildName)
		labels := map[string]string{SelectorLabel: tc.Namespace}
		if hookSetsLabel.Load() {
			labels[ownedFieldDriftLabel] = ownedFieldDriftDesired
		}
		desired.SetLabels(labels)
		desired.Object["spec"] = map[string]interface{}{"key": "value"}
		return json.Marshal(map[string]interface{}{
			tc.ChildrenField:     []*unstructured.Unstructured{desired},
			"resyncAfterSeconds": 1,
		})
	})

	controller := tc.NewController(hook.URL, *CRDResourceRule(parentCRD), *CRDResourceRule(childCRD), tc.Method)
	if err := f.metacontroller.Create(context.Background(), controller); err != nil {
		t.Fatal(err)
	}
	f.deferTeardown(func() error {
		return f.metacontroller.Delete(context.Background(), controller)
	})

	parent := UnstructuredCRD(parentCRD, "parent")
	SetMatchLabels(t, parent, selector)
	if _, err := parentClient.Namespace(tc.Namespace).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	t.Logf("Waiting for the child...")
	var originalUID types.UID
	if err := f.Wait(func() (bool, error) {
		child, err := children.Get(context.TODO(), ownedFieldDriftChildName, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		originalUID = child.GetUID()
		return true, nil
	}); err != nil {
		t.Fatalf("the child does not exist: %v", err)
	}

	if tc.LabelFromOtherClientFirst {
		t.Logf("Setting the label with another client before the hook returns it...")
		if err := f.Wait(func() (bool, error) {
			return setLabel(t, children, ownedFieldDriftChildName, originalUID, ownedFieldDriftDesired)
		}); err != nil {
			t.Fatal(err)
		}
		hookSetsLabel.Store(true)
	}

	t.Logf("Waiting until the field manager of Metacontroller owns the label...")
	if err := f.Wait(func() (bool, error) {
		child, err := children.Get(context.TODO(), ownedFieldDriftChildName, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		if child.GetUID() != originalUID {
			// Metacontroller must take ownership of the label in place. A
			// new child also has the label and the ownership, so stop the
			// test here.
			t.Fatalf("Metacontroller replaced the child: UID %s, expected UID %s", child.GetUID(), originalUID)
		}
		return child.GetLabels()[ownedFieldDriftLabel] == ownedFieldDriftDesired && ownsLabel(child, ownedFieldDriftLabel), nil
	}); err != nil {
		t.Fatalf("the field manager %q does not own the label %q on the original child: %v", ssaFieldManager, ownedFieldDriftLabel, err)
	}

	// setLabel stops the test if the child does not have the original UID.
	// Thus the drift starts on the original child.
	t.Logf("Changing the label with another client...")
	if err := f.Wait(func() (bool, error) {
		return setLabel(t, children, ownedFieldDriftChildName, originalUID, ownedFieldDriftOther)
	}); err != nil {
		t.Fatal(err)
	}

	// The update dry run sets the label back, so its result is different from
	// the child. The InPlace method applies the desired child to the same
	// child. The Recreate methods delete the child and create a new child.
	// The update of the other client does not change the UID. Thus for the
	// Recreate methods, the test waits for a new UID.
	recreate := tc.Method == v1alpha1.ChildUpdateRecreate || tc.Method == v1alpha1.ChildUpdateRollingRecreate
	t.Logf("Waiting until Metacontroller sets the label back...")
	if err := f.Wait(func() (bool, error) {
		child, err := children.Get(context.TODO(), ownedFieldDriftChildName, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			// The Recreate method can delete the child before it creates it again.
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if child.GetLabels()[ownedFieldDriftLabel] != ownedFieldDriftDesired {
			return false, nil
		}
		if recreate {
			// The original child with the desired label shows an in-place
			// apply. The Recreate methods must not do this, so wait for a
			// new child.
			return child.GetUID() != originalUID, nil
		}
		if child.GetUID() != originalUID {
			t.Fatalf("Metacontroller replaced the child: UID %s, expected UID %s", child.GetUID(), originalUID)
		}
		return true, nil
	}); err != nil {
		t.Fatalf("Metacontroller did not set the label %q back to %q: %v", ownedFieldDriftLabel, ownedFieldDriftDesired, err)
	}
}

// setLabel sets the test label of an object to value with an update of
// another field manager. It returns an error if the update fails. Then f.Wait
// tries again. The object must have the UID uid. Else the test stops, because
// Metacontroller replaced the original child.
func setLabel(t *testing.T, objects labelClient, name string, uid types.UID, value string) (bool, error) {
	object, err := objects.Get(context.TODO(), name, metav1.GetOptions{})
	if err != nil {
		return false, err
	}
	if object.GetUID() != uid {
		t.Fatalf("Metacontroller replaced the child: UID %s, expected UID %s", object.GetUID(), uid)
	}
	labels := object.GetLabels()
	if labels == nil {
		labels = map[string]string{}
	}
	labels[ownedFieldDriftLabel] = value
	object.SetLabels(labels)
	if _, err := objects.Update(context.TODO(), object, metav1.UpdateOptions{FieldManager: ownedFieldDriftManager}); err != nil {
		return false, err
	}
	return true, nil
}

// ownsLabel returns true if the server-side apply managedFields entry of
// Metacontroller contains the label in f:metadata.f:labels.
func ownsLabel(obj *unstructured.Unstructured, label string) bool {
	for _, entry := range obj.GetManagedFields() {
		if entry.Manager == ssaFieldManager && entry.Operation == metav1.ManagedFieldsOperationApply &&
			entry.Subresource == "" && entry.FieldsV1 != nil {
			var fields struct {
				Metadata struct {
					Labels map[string]json.RawMessage `json:"f:labels"`
				} `json:"f:metadata"`
			}
			if err := json.Unmarshal(entry.FieldsV1.GetRawBytes(), &fields); err != nil {
				return false
			}
			_, ok := fields.Metadata.Labels["f:"+label]
			return ok
		}
	}
	return false
}
