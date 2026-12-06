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
	"crypto/sha1" // #nosec
	"encoding/hex"
	"fmt"
	"testing"

	v1 "metacontroller/pkg/controller/composite/api/v1"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/json"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	"metacontroller/test/integration/framework"
)

const revisionSyncAnnotation = "test/sync"

// TestControllerRevision_whenParentHasSelectorAndNoTemplate_keepsRevisionOwned
// tests a rolling update with generateSelector: false. The parent has
// spec.selector.matchLabels and no spec.template. Metacontroller must give the
// ControllerRevision labels that match the parent selector. If it does not,
// the next sync releases the revision and fails with "already exists".
func TestControllerRevision_whenParentHasSelectorAndNoTemplate_keepsRevisionOwned(t *testing.T) {
	ns := "test-revision-selector-labels"
	labels := map[string]string{framework.SelectorLabel: ns}

	f := framework.NewFixture(t)
	defer f.TearDown()

	f.CreateNamespace(ns)
	parentCRD, parentClient := f.CreateCRD("TestRevisionSelectorParent", apiextensions.NamespaceScoped)
	childCRD, childClient := f.CreateCRD("TestRevisionSelectorChild", apiextensions.NamespaceScoped)

	hookURL := serveRevisionTestHook(f, childCRD, labels)

	childRule := framework.CRDResourceRule(childCRD)
	f.CreateCompositeController(ns, hookURL, "", framework.CRDResourceRule(parentCRD), childRule, nil)
	setRollingRecreate(t, f, ns)

	parent := framework.UnstructuredCRD(parentCRD, ns)
	framework.SetMatchLabels(t, parent, labels)
	parent.SetAnnotations(map[string]string{revisionSyncAnnotation: "1"})
	created, err := parentClient.Namespace(ns).Create(context.TODO(), parent, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("Waiting for the first sync...")
	waitForStatusSync(t, f, parentClient.Namespace(ns), ns, "1")
	if _, err := childClient.Namespace(ns).Get(context.TODO(), ns, metav1.GetOptions{}); err != nil {
		t.Fatalf("didn't find expected child: %v", err)
	}
	t.Logf("Waiting for the ControllerRevision...")
	if err := f.Wait(func() (bool, error) {
		return len(listRevisions(t, f, ns)) > 0, nil
	}); err != nil {
		t.Fatalf("didn't find a ControllerRevision: %v", err)
	}

	t.Logf("Starting a new sync with the same parent revision...")
	err = f.Wait(func() (bool, error) {
		live, err := parentClient.Namespace(ns).Get(context.TODO(), ns, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		live.SetAnnotations(map[string]string{revisionSyncAnnotation: "2"})
		_, err = parentClient.Namespace(ns).Update(context.TODO(), live, metav1.UpdateOptions{})
		return err == nil, nil
	})
	if err != nil {
		t.Fatalf("can't update parent: %v", err)
	}
	waitForStatusSync(t, f, parentClient.Namespace(ns), ns, "2")

	revisions := listRevisions(t, f, ns)
	if len(revisions) != 1 {
		t.Fatalf("got %d ControllerRevisions, want 1", len(revisions))
	}
	if !isAdopted(&revisions[0], created.GetUID(), ns) {
		t.Errorf("ControllerRevision %v is not owned by the parent or has wrong labels: %v", revisions[0].Name, revisions[0].ObjectMeta)
	}
}

// TestControllerRevision_whenOrphanWithOldLabelsExists_adoptsIt tests the
// upgrade from a version that gave the ControllerRevision only the labels of
// spec.template. Such a revision has no owner and does not match the parent
// selector. Metacontroller must adopt it and give it the correct labels.
func TestControllerRevision_whenOrphanWithOldLabelsExists_adoptsIt(t *testing.T) {
	ns := "test-revision-adopt-orphan"
	labels := map[string]string{framework.SelectorLabel: ns}

	f := framework.NewFixture(t)
	defer f.TearDown()

	f.CreateNamespace(ns)
	parentCRD, parentClient := f.CreateCRD("TestRevisionOrphanParent", apiextensions.NamespaceScoped)
	childCRD, _ := f.CreateCRD("TestRevisionOrphanChild", apiextensions.NamespaceScoped)
	hookURL := serveRevisionTestHook(f, childCRD, labels)

	// Create the parent before the controller, so that no sync runs yet.
	parent := framework.UnstructuredCRD(parentCRD, ns)
	framework.SetMatchLabels(t, parent, labels)
	created, err := parentClient.Namespace(ns).Create(context.TODO(), parent, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}

	// Make the orphan as an older version did: same name, only the labels of
	// the parent resource, no owner.
	patch, err := json.Marshal(map[string]interface{}{"spec": created.Object["spec"]})
	if err != nil {
		t.Fatal(err)
	}
	hasher := sha1.New() // #nosec
	hasher.Write([]byte(created.GetUID()))
	hasher.Write(patch)
	orphan := &v1alpha1.ControllerRevision{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s.%s-%s", parentCRD.Spec.Names.Plural, parentCRD.Spec.Group, hex.EncodeToString(hasher.Sum(nil))),
			Namespace: ns,
			Labels: map[string]string{
				"metacontroller.k8s.io/apiGroup": parentCRD.Spec.Group,
				"metacontroller.k8s.io/resource": parentCRD.Spec.Names.Plural,
			},
		},
		ParentPatch: runtime.RawExtension{Raw: patch},
	}
	if err := f.MetacontrollerClient().Create(context.TODO(), orphan); err != nil {
		t.Fatal(err)
	}

	f.CreateCompositeController(ns, hookURL, "", framework.CRDResourceRule(parentCRD), framework.CRDResourceRule(childCRD), nil)
	setRollingRecreate(t, f, ns)

	t.Logf("Waiting for Metacontroller to adopt the orphan...")
	err = f.Wait(func() (bool, error) {
		revisions := listRevisions(t, f, ns)
		return len(revisions) == 1 && revisions[0].Name == orphan.Name && isAdopted(&revisions[0], created.GetUID(), ns), nil
	})
	if err != nil {
		t.Fatalf("orphaned ControllerRevision %v was not adopted: %v", orphan.Name, err)
	}
}

// serveRevisionTestHook serves a sync hook that makes one child. The hook
// copies the sync annotation of the parent to the parent status.
// Metacontroller writes the status only when the full sync is successful.
func serveRevisionTestHook(f *framework.Fixture, childCRD *apiextensions.CustomResourceDefinition, labels map[string]string) string {
	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v1.CompositeHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		child := framework.UnstructuredCRD(childCRD, req.Parent.GetName())
		child.SetLabels(labels)
		resp := v1.CompositeHookResponse{
			Status:   map[string]interface{}{"sync": req.Parent.GetAnnotations()[revisionSyncAnnotation]},
			Children: []*unstructured.Unstructured{child},
		}
		return json.Marshal(resp)
	})
	return hook.URL
}

// listRevisions returns the ControllerRevisions in the namespace.
func listRevisions(t *testing.T, f *framework.Fixture, ns string) []v1alpha1.ControllerRevision {
	t.Helper()
	revisions := &v1alpha1.ControllerRevisionList{}
	if err := f.MetacontrollerClient().List(context.TODO(), revisions, client.InNamespace(ns)); err != nil {
		t.Fatal(err)
	}
	return revisions.Items
}

// isAdopted returns true if the parent with parentUID controls the revision
// and the revision has the selector label of the test.
func isAdopted(revision *v1alpha1.ControllerRevision, parentUID types.UID, selectorValue string) bool {
	ref := metav1.GetControllerOf(revision)
	return ref != nil && ref.UID == parentUID && revision.Labels[framework.SelectorLabel] == selectorValue
}

// setRollingRecreate sets the RollingRecreate update strategy on the child
// resource of the CompositeController.
func setRollingRecreate(t *testing.T, f *framework.Fixture, name string) {
	t.Helper()
	err := f.Wait(func() (bool, error) {
		cc := &v1alpha1.CompositeController{}
		if err := f.MetacontrollerClient().Get(context.TODO(), client.ObjectKey{Namespace: metav1.NamespaceDefault, Name: name}, cc); err != nil {
			return false, err
		}
		cc.Spec.ChildResources[0].UpdateStrategy = &v1alpha1.CompositeControllerChildUpdateStrategy{
			Method: v1alpha1.ChildUpdateRollingRecreate,
		}
		return f.MetacontrollerClient().Update(context.TODO(), cc) == nil, nil
	})
	if err != nil {
		t.Fatalf("can't set update strategy: %v", err)
	}
}

// waitForStatusSync waits until status.sync of the parent is want.
func waitForStatusSync(t *testing.T, f *framework.Fixture, parentClient *dynamicclientset.ResourceClient, name, want string) {
	t.Helper()
	err := f.Wait(func() (bool, error) {
		live, err := parentClient.Get(context.TODO(), name, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		got, _, _ := unstructured.NestedString(live.Object, "status", "sync")
		return got == want, nil
	})
	if err != nil {
		t.Fatalf("status.sync is not %q: %v", want, err)
	}
}
