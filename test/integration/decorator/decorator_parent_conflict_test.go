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
	"sync/atomic"
	"testing"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/json"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	v1 "metacontroller/pkg/controller/decorator/api/v1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	"metacontroller/test/integration/framework"
)

// statusWriter is the value of .status.writer that the test writes to the
// parent in the first sync hook call.
const statusWriter = "other-client"

// TestParentUpdateConflict_whenStatusChangeIsIgnored_createsChildAtRetry tests
// that a parent update conflict does not stop the child management until the
// next resync. The first sync hook call changes only the status of the parent.
// The controller ignores this status change, so it does not get a new event.
// The parent update of the first sync then fails with a Conflict error. The
// controller must sync the parent again with backoff and create the child.
// The hook asks for the child only in a sync that sees the new status.
// The resync period of the controller is 3600 seconds. Thus the child cannot
// come from a resync.
func TestParentUpdateConflict_whenStatusChangeIsIgnored_createsChildAtRetry(t *testing.T) {
	ns := "test-parent-update-conflict"
	labels := map[string]string{"test": "test-parent-update-conflict"}
	childName := "test-parent-update-conflict-child"

	f := framework.NewFixture(t)
	defer f.TearDown()

	f.CreateNamespace(ns)
	parentCRD, parentClient := f.CreateCRD("ParentUpdateConflictParent", apiextensions.NamespaceScoped)
	childCRD, childClient := f.CreateCRD("ParentUpdateConflictChild", apiextensions.NamespaceScoped)

	// statusWrite is the result of the status write in the first hook call.
	type statusWrite struct {
		oldResourceVersion string
		newResourceVersion string
		err                error
	}
	statusWrites := make(chan statusWrite, 1)
	var hookCalls atomic.Int32
	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v1.DecoratorHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		if hookCalls.Add(1) == 1 {
			// Change only the status of the parent while the sync runs. This
			// makes the resourceVersion of the parent in the sync old.
			newResourceVersion, err := writeParentStatus(parentClient.Namespace(ns), req.Object.GetName())
			statusWrites <- statusWrite{
				oldResourceVersion: req.Object.GetResourceVersion(),
				newResourceVersion: newResourceVersion,
				err:                err,
			}
			if err != nil {
				return nil, err
			}
		}
		resp := v1.DecoratorHookResponse{
			// A changed label makes the controller update the parent.
			Labels: map[string]*string{"synced": ptr.To("true")},
		}
		// Ask for the child only when the request has the status from the
		// first hook call. Thus only a new sync with the new parent can
		// create the child. An event of the child cannot start this sync.
		writer, _, _ := unstructured.NestedString(req.Object.Object, "status", "writer")
		if writer == statusWriter {
			resp.Attachments = []*unstructured.Unstructured{framework.UnstructuredCRD(childCRD, childName)}
		}
		return json.Marshal(resp)
	})

	parentRule := v1alpha1.DecoratorControllerResourceRule{
		ResourceRule:        *framework.CRDResourceRule(parentCRD),
		IgnoreStatusChanges: ptr.To(true),
	}
	f.CreateDecoratorControllerWithResourceRule("parent-update-conflict", hook.URL, "", parentRule, framework.CRDResourceRule(childCRD), nil)

	parent := framework.UnstructuredCRD(parentCRD, "test-parent-update-conflict")
	framework.SetMatchLabels(t, parent, labels)
	if _, err := parentClient.Namespace(ns).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	t.Logf("Waiting for the child object after the parent update conflict...")
	err := f.Wait(func() (bool, error) {
		_, err := childClient.Namespace(ns).Get(context.TODO(), childName, metav1.GetOptions{})
		return err == nil, err
	})
	if err != nil {
		t.Errorf("didn't find expected child: %v", err)
	}
	if got := hookCalls.Load(); got < 2 {
		t.Errorf("sync hook calls = %d, want at least 2", got)
	}
	// Make sure that the status write of the first hook call succeeded and
	// changed the resourceVersion. If not, the retry can come from the hook
	// error and not from the parent update conflict.
	select {
	case write := <-statusWrites:
		if write.err != nil {
			t.Fatalf("status write in the first hook call failed: %v", write.err)
		}
		if write.newResourceVersion == write.oldResourceVersion {
			t.Errorf("status write did not change the resourceVersion %q", write.oldResourceVersion)
		}
	default:
		t.Fatal("the first hook call did not write the parent status")
	}
}

// writeParentStatus changes only the status of the parent. It returns the new
// resourceVersion of the parent.
func writeParentStatus(client *dynamicclientset.ResourceClient, name string) (string, error) {
	parent, err := client.Get(context.TODO(), name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	if err := unstructured.SetNestedField(parent.Object, statusWriter, "status", "writer"); err != nil {
		return "", err
	}
	result, err := client.UpdateStatus(context.TODO(), parent, metav1.UpdateOptions{})
	if err != nil {
		return "", err
	}
	return result.GetResourceVersion(), nil
}
