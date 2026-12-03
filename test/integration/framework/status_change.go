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
	"sync"
	"time"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
)

const (
	statusChangeChildName = "child"
	statusChangeValue     = "changed"
	statusChangeBarrier   = "status-change-test/barrier"
	// statusChangeSettleTime is the time that the test waits after the status
	// change before it adds the barrier label. If the status change starts a
	// sync, that sync must occur before the label update. Without this wait,
	// the work queue can merge the two syncs into one, and the test cannot
	// find the bug.
	statusChangeSettleTime = 2 * time.Second
)

// ChildStatusChangeCase is the input for the tests of ignoreStatusChanges on
// child rules. The composite and the decorator suites use the same tests.
type ChildStatusChangeCase struct {
	// Namespace is the namespace of the parent and the child. Use a unique
	// value for each test.
	Namespace string
	// KindPrefix makes the CRD kinds unique for each test.
	KindPrefix string
	// IgnoreStatusChanges is the value of ignoreStatusChanges in the child rule.
	IgnoreStatusChanges bool
	// ChildrenField is the JSON field of the children in the hook request and
	// response: "children" (composite) or "attachments" (decorator).
	ChildrenField string
	// NewController returns the controller that the test creates. The parent
	// rule must set ignoreStatusChanges to true. Then the status writes of
	// Metacontroller to the parent do not cause hook calls.
	NewController func(hookURL string, parentRule, childRule v1alpha1.ResourceRule, ignoreStatusChanges bool) client.Object
}

// childObservation is what one hook call saw of the child.
type childObservation struct {
	status     string
	hasBarrier bool
}

type observations struct {
	sync.Mutex
	items []childObservation
}

func (o *observations) add(item childObservation) {
	o.Lock()
	defer o.Unlock()
	o.items = append(o.items, item)
}

func (o *observations) find(match func(childObservation) bool) bool {
	o.Lock()
	defer o.Unlock()
	for _, item := range o.items {
		if match(item) {
			return true
		}
	}
	return false
}

// RunChildStatusChange creates a parent and a child. Then it changes only the
// status of the child.
//
// If IgnoreStatusChanges is false, the test waits for a hook call that sees
// the new status.
//
// If IgnoreStatusChanges is true, the test cannot wait for a call that does
// not occur. Thus, it adds a label to the same child after the status change.
// The informer gives the two updates in this order. Between the two updates,
// the test waits for statusChangeSettleTime. The test waits for a hook
// call that sees the label. Then it makes sure that no hook call saw the new
// status without the label.
func (f *Fixture) RunChildStatusChange(tc ChildStatusChangeCase) {
	t := f.t
	f.CreateNamespace(tc.Namespace)
	parentCRD, parentClient := f.CreateCRD(tc.KindPrefix+"Parent", apiextensions.NamespaceScoped)
	childCRD, childClient := f.CreateCRD(tc.KindPrefix+"Child", apiextensions.NamespaceScoped)

	// The composite controller claims only the children that match the
	// selector of the parent.
	selector := map[string]string{"test": tc.Namespace}
	seen := &observations{}
	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		request := map[string]interface{}{}
		if err := json.Unmarshal(body, &request); err != nil {
			return nil, err
		}
		if child := findChild(request[tc.ChildrenField], statusChangeChildName); child != nil {
			status, _, _ := unstructured.NestedString(child.Object, "status", "value")
			_, hasBarrier := child.GetLabels()[statusChangeBarrier]
			seen.add(childObservation{status: status, hasBarrier: hasBarrier})
		}
		desired := UnstructuredCRD(childCRD, statusChangeChildName)
		desired.SetLabels(selector)
		return json.Marshal(map[string]interface{}{tc.ChildrenField: []*unstructured.Unstructured{desired}})
	})

	controller := tc.NewController(hook.URL, *CRDResourceRule(parentCRD), *CRDResourceRule(childCRD), tc.IgnoreStatusChanges)
	if err := f.metacontroller.Create(context.Background(), controller); err != nil {
		t.Fatal(err)
	}
	f.deferTeardown(func() error {
		return f.metacontroller.Delete(context.Background(), controller)
	})

	parent := UnstructuredCRD(parentCRD, "parent")
	unstructured.SetNestedStringMap(parent.Object, selector, "spec", "selector", "matchLabels")
	if _, err := parentClient.Namespace(tc.Namespace).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	t.Logf("Waiting for the hook to see the child...")
	err := f.Wait(func() (bool, error) {
		return seen.find(func(o childObservation) bool { return true }), nil
	})
	if err != nil {
		t.Fatalf("the hook did not see the child: %v", err)
	}

	t.Logf("Changing only the status of the child...")
	child, err := childClient.Namespace(tc.Namespace).Get(context.TODO(), statusChangeChildName, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(child.Object, statusChangeValue, "status", "value"); err != nil {
		t.Fatal(err)
	}
	if _, err := childClient.Namespace(tc.Namespace).UpdateStatus(context.TODO(), child, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}

	if !tc.IgnoreStatusChanges {
		t.Logf("Waiting for a hook call that sees the new status...")
		err = f.Wait(func() (bool, error) {
			return seen.find(func(o childObservation) bool { return o.status == statusChangeValue }), nil
		})
		if err != nil {
			t.Fatalf("no hook call saw the new status of the child: %v", err)
		}
		return
	}

	t.Logf("Waiting for a sync that the status change can start...")
	time.Sleep(statusChangeSettleTime)

	t.Logf("Adding the barrier label to the child...")
	err = f.Wait(func() (bool, error) {
		return addLabel(childClient.Namespace(tc.Namespace), statusChangeChildName, statusChangeBarrier)
	})
	if err != nil {
		t.Fatal(err)
	}
	err = f.Wait(func() (bool, error) {
		return seen.find(func(o childObservation) bool { return o.hasBarrier }), nil
	})
	if err != nil {
		t.Fatalf("no hook call saw the barrier label: %v", err)
	}
	if seen.find(func(o childObservation) bool { return o.status == statusChangeValue && !o.hasBarrier }) {
		t.Fatalf("a hook call saw the status change before the barrier label: the status change caused a sync")
	}
}

// labelClient is the part of a namespaced resource client that addLabel uses.
type labelClient interface {
	Get(ctx context.Context, name string, options metav1.GetOptions, subresources ...string) (*unstructured.Unstructured, error)
	Update(ctx context.Context, obj *unstructured.Unstructured, options metav1.UpdateOptions, subresources ...string) (*unstructured.Unstructured, error)
}

// addLabel adds a label to an object. It returns an error if the update fails.
// Then f.Wait tries again.
func addLabel(objects labelClient, name, label string) (bool, error) {
	object, err := objects.Get(context.TODO(), name, metav1.GetOptions{})
	if err != nil {
		return false, err
	}
	labels := object.GetLabels()
	if labels == nil {
		labels = map[string]string{}
	}
	labels[label] = "true"
	object.SetLabels(labels)
	if _, err := objects.Update(context.TODO(), object, metav1.UpdateOptions{}); err != nil {
		return false, err
	}
	return true, nil
}

// findChild finds the child with this name in the children of a hook request.
// The children are a map from "<Kind>.<apiVersion>" to a map from the name to
// the object.
func findChild(children interface{}, name string) *unstructured.Unstructured {
	byType, ok := children.(map[string]interface{})
	if !ok {
		return nil
	}
	for _, byName := range byType {
		objects, ok := byName.(map[string]interface{})
		if !ok {
			continue
		}
		object, ok := objects[name].(map[string]interface{})
		if !ok {
			continue
		}
		return &unstructured.Unstructured{Object: object}
	}
	return nil
}

// RunChildStatusChangeValidation makes sure that the API server rejects or
// accepts a controller. Use it for the CEL rule of ignoreStatusChanges. The
// request is a dry run, thus the API server does not keep the controller.
func (f *Fixture) RunChildStatusChangeValidation(controller client.Object, wantRejected bool) {
	err := f.metacontroller.Create(context.Background(), controller, client.DryRunAll)
	switch {
	case wantRejected && err == nil:
		f.t.Fatalf("the API server accepted the controller %s, but it must reject it", controller.GetName())
	case wantRejected && !apierrors.IsInvalid(err):
		f.t.Fatalf("the API server rejected the controller %s, but not because of validation: %v", controller.GetName(), err)
	case !wantRejected && err != nil:
		f.t.Fatalf("the API server rejected the controller %s: %v", controller.GetName(), err)
	}
	if wantRejected {
		f.t.Logf("The API server rejected the controller, as expected: %v", err)
	}
}
