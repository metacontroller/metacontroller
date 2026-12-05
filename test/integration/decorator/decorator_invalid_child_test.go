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

package decorator

import (
	"context"
	"testing"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/json"

	"metacontroller/pkg/controller/common"
	v1 "metacontroller/pkg/controller/decorator/api/v1"
	"metacontroller/pkg/events"
	"metacontroller/test/integration/framework"
)

// TestInvalidChild_whenHookReturnsInvalidChildren_recordsWarningsAndAppliesChildren
// examines that Metacontroller records an InvalidChild event for a child in
// another namespace and for a child of a resource that the spec does not
// declare. Metacontroller must still apply the attachments.
func TestInvalidChild_whenHookReturnsInvalidChildren_recordsWarningsAndAppliesChildren(t *testing.T) {
	ns := "test-decorator-invalid-child"
	otherNs := "test-decorator-invalid-child-other"
	labels := map[string]string{"test": ns}

	f := framework.NewFixture(t)
	defer f.TearDown()

	f.CreateNamespace(ns)
	f.CreateNamespace(otherNs)
	parentCRD, parentClient := f.CreateCRD("DecoratorInvalidChildParent", apiextensions.NamespaceScoped)
	childCRD, childClient := f.CreateCRD("DecoratorInvalidChildChild", apiextensions.NamespaceScoped)

	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v1.DecoratorHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		valid := framework.UnstructuredCRD(childCRD, "valid")
		valid.SetLabels(labels)
		otherNamespace := framework.UnstructuredCRD(childCRD, "other-namespace")
		otherNamespace.SetNamespace(otherNs)
		otherNamespace.SetLabels(labels)
		undeclared := &unstructured.Unstructured{}
		undeclared.SetAPIVersion("v1")
		undeclared.SetKind("ConfigMap")
		undeclared.SetName("undeclared")
		undeclared.SetLabels(labels)
		resp := v1.DecoratorHookResponse{
			Attachments: []*unstructured.Unstructured{valid, otherNamespace, undeclared},
		}
		return json.Marshal(resp)
	})

	f.CreateDecoratorController(ns, hook.URL, "", framework.CRDResourceRule(parentCRD), framework.CRDResourceRule(childCRD), nil)

	parent := framework.UnstructuredCRD(parentCRD, ns)
	if err := unstructured.SetNestedStringMap(parent.Object, labels, "spec", "selector", "matchLabels"); err != nil {
		t.Fatal(err)
	}
	if _, err := parentClient.Namespace(ns).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	err := f.WaitForEvent(ns, events.ReasonInvalidChild,
		otherNs+"/other-namespace", "is not the parent namespace", common.InvalidChildFutureNote)
	if err != nil {
		t.Errorf("didn't find the event for the child in another namespace: %v", err)
	}
	err = f.WaitForEvent(ns, events.ReasonInvalidChild,
		ns+"/undeclared", "does not declare resource \"configmaps\"", common.InvalidChildFutureNote)
	if err != nil {
		t.Errorf("didn't find the event for the undeclared child: %v", err)
	}
	// The controller object is cluster-scoped. The event recorder puts its
	// events in the namespace "default".
	err = f.WaitForEvent("default", events.ReasonInvalidChild,
		"Parent ", "DecoratorInvalidChildParent "+ns+"/"+ns+": ", otherNs+"/other-namespace", common.InvalidChildFutureNote)
	if err != nil {
		t.Errorf("didn't find the event on the controller object: %v", err)
	}
	err = f.Wait(func() (bool, error) {
		_, err := childClient.Namespace(ns).Get(context.TODO(), "valid", metav1.GetOptions{})
		return err == nil, err
	})
	if err != nil {
		t.Errorf("didn't find the valid child: %v", err)
	}
	err = f.Wait(func() (bool, error) {
		_, err := f.Clientset().CoreV1().ConfigMaps(ns).Get(context.TODO(), "undeclared", metav1.GetOptions{})
		return err == nil, err
	})
	if err != nil {
		t.Errorf("didn't find the undeclared child: %v", err)
	}
}
