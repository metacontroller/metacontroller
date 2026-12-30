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
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	admissionv1 "k8s.io/api/admission/v1"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	v1 "k8s.io/api/core/v1"
	apiextensions "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	v2 "metacontroller/pkg/controller/composite/api/v2"
	"metacontroller/test/integration/framework"
)

// fieldManager is the field manager of the server-side apply requests of
// Metacontroller. TestMainWithServerSideApply sets it.
const fieldManager = "metacontroller"

// stableWindow is the time in which the test makes sure that the child does
// not change its UID. A sync after a change of the child takes some
// milliseconds.
const stableWindow = 5 * time.Second

// recreateWebhookCase describes a test of the Recreate update method with a
// mutating admission webhook.
type recreateWebhookCase struct {
	// name is the namespace, the Pod name, and the controller name.
	name string
	// parentKind is the kind of the parent CRD.
	parentKind string
	// createPatch is the JSON patch that the webhook gives for each CREATE.
	createPatch   string
	baselinePatch string
	// wantDryRunInvalid tells if a forced server-side apply dry-run of the
	// desired Pod gets an Invalid error.
	wantDryRunInvalid bool
	// wantContainers are the names of the containers that each Pod must have
	// after the webhook changes it.
	wantContainers []string
	// wantImage is the image of the main container after admission.
	wantImage string
}

// desiredWebhookTestPod returns the Pod that the sync hook returns. An empty
// workingDir means that the hook does not set the working directory. The
// working directory of a Pod container is immutable.
func desiredWebhookTestPod(namespace, name string, labels map[string]string, workingDir string) *unstructured.Unstructured {
	container := map[string]interface{}{
		"name":    "main",
		"image":   "busybox",
		"command": []interface{}{"sleep", "3600"},
	}
	if workingDir != "" {
		container["workingDir"] = workingDir
	}
	pod := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Pod",
		"spec": map[string]interface{}{
			"containers": []interface{}{container},
		},
	}}
	pod.SetNamespace(namespace)
	pod.SetName(name)
	pod.SetLabels(labels)
	return pod
}

// registerPodMutation waits for the API server to call the webhook.
func registerPodMutation(t *testing.T, f *framework.Fixture, namespace, patch, baselinePatch string) {
	t.Helper()
	operations := []admissionregistrationv1.OperationType{admissionregistrationv1.Create}
	if baselinePatch != "" {
		operations = append(operations, admissionregistrationv1.Update)
	}
	srv, caPEM := f.ServeWebhookTLS(func(body []byte) ([]byte, error) {
		review := admissionv1.AdmissionReview{}
		if err := json.Unmarshal(body, &review); err != nil {
			return nil, err
		}
		response := &admissionv1.AdmissionResponse{UID: review.Request.UID, Allowed: true}
		if review.Request.Operation == admissionv1.Create {
			response.Patch = []byte(patch)
		} else {
			var oldPod, newPod v1.Pod
			if err := json.Unmarshal(review.Request.OldObject.Raw, &oldPod); err != nil {
				return nil, err
			}
			if err := json.Unmarshal(review.Request.Object.Raw, &newPod); err != nil {
				return nil, err
			}
			const key = "metacontroller.io/ssa-recreate-baseline"
			if oldPod.Annotations[key] == "" && newPod.Annotations[key] != "" {
				response.Patch = []byte(baselinePatch)
			}
		}
		if len(response.Patch) > 0 {
			response.PatchType = ptr.To(admissionv1.PatchTypeJSONPatch)
		}
		review.Request = nil
		review.Response = response
		return json.Marshal(review)
	})

	config := &admissionregistrationv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: namespace},
		Webhooks: []admissionregistrationv1.MutatingWebhook{{
			Name: "pod-mutation.metacontroller.test",
			ClientConfig: admissionregistrationv1.WebhookClientConfig{
				URL:      ptr.To(srv.URL),
				CABundle: caPEM,
			},
			Rules: []admissionregistrationv1.RuleWithOperations{{
				Operations: operations,
				Rule: admissionregistrationv1.Rule{
					APIGroups:   []string{""},
					APIVersions: []string{"v1"},
					Resources:   []string{"pods"},
				},
			}},
			NamespaceSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{"kubernetes.io/metadata.name": namespace},
			},
			FailurePolicy:           ptr.To(admissionregistrationv1.Fail),
			SideEffects:             ptr.To(admissionregistrationv1.SideEffectClassNone),
			AdmissionReviewVersions: []string{"v1"},
		}},
	}
	configs := f.Clientset().AdmissionregistrationV1().MutatingWebhookConfigurations()
	if _, err := configs.Create(context.TODO(), config, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = configs.Delete(context.TODO(), config.Name, metav1.DeleteOptions{})
	})

	// The API server reads the configuration after a short delay. A create
	// dry-run shows when the webhook changes Pods.
	probe := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: "webhook-probe"},
		Spec:       v1.PodSpec{Containers: []v1.Container{{Name: "main", Image: "busybox", Command: []string{"sleep", "3600"}}}},
	}
	err := f.Wait(func() (bool, error) {
		created, err := f.Clientset().CoreV1().Pods(namespace).Create(context.TODO(), probe, metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}})
		if err != nil {
			return false, err
		}
		return created.Annotations["test.metacontroller.io/mutated"] == "true", nil
	})
	if err != nil {
		t.Fatalf("the API server does not call the webhook: %v", err)
	}
}

func runRecreateWebhookCase(t *testing.T, c recreateWebhookCase) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	labels := map[string]string{"test": c.name}
	f.CreateGracePeriodNamespace(c.name)
	registerPodMutation(t, f, c.name, c.createPatch, c.baselinePatch)
	pods := f.Clientset().CoreV1().Pods(c.name)
	var workingDir atomic.Pointer[string]
	workingDir.Store(ptr.To(""))
	parentCRD, parentClient := f.CreateCRD(c.parentKind, apiextensions.NamespaceScoped)
	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v2.CompositeHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		return json.Marshal(v2.CompositeHookResponse{
			Children:           []*unstructured.Unstructured{desiredWebhookTestPod(c.name, c.name, labels, *workingDir.Load())},
			ResyncAfterSeconds: 1,
		})
	})
	v2Version := v1alpha1.HookVersionV2
	cc := f.CreateCompositeController(c.name, hook.URL, "", framework.CRDResourceRule(parentCRD), framework.PodResourceRule(), nil)
	cc.Spec.Hooks.Sync.Version = &v2Version
	cc.Spec.ChildResources[0].UpdateStrategy = &v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRecreate}
	if err := f.MetacontrollerClient().Update(context.TODO(), cc); err != nil {
		t.Fatal(err)
	}
	parent := framework.UnstructuredCRD(parentCRD, c.name)
	framework.SetMatchLabels(t, parent, labels)
	if _, err := parentClient.Namespace(c.name).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	pod := waitForPod(t, f, c.name, func(pod *v1.Pod) bool {
		return pod.Annotations["metacontroller.io/ssa-recreate-baseline"] != ""
	})
	if pod.Annotations["test.metacontroller.io/mutated"] != "true" {
		t.Fatalf("the webhook did not change the Pod: %v", pod.Annotations)
	}
	requireContainers(t, pod, c.wantContainers)
	if c.wantImage != "" && pod.Spec.Containers[0].Image != c.wantImage {
		t.Fatalf("main container image = %q, want %q", pod.Spec.Containers[0].Image, c.wantImage)
	}
	uid := pod.UID
	for _, entry := range pod.ManagedFields {
		t.Logf("managedFields: manager=%q operation=%q fields=%s", entry.Manager, entry.Operation, entry.FieldsV1.String())
	}

	// Send the server-side apply dry-run that Metacontroller sends.
	desired := desiredWebhookTestPod(c.name, c.name, labels, "")
	desired.SetOwnerReferences(pod.OwnerReferences)
	if c.baselinePatch == "" {
		desired.SetResourceVersion(pod.ResourceVersion)
	} else {
		// The second annotation write can change the resource version.
		desired.SetUID(pod.UID)
	}
	data, err := json.Marshal(desired)
	if err != nil {
		t.Fatal(err)
	}
	_, dryRunErr := pods.Patch(context.TODO(), c.name, types.ApplyPatchType, data, metav1.PatchOptions{
		FieldManager: fieldManager,
		Force:        ptr.To(true),
		DryRun:       []string{metav1.DryRunAll},
	})
	t.Logf("forced server-side apply dry-run: %v (reason %q)", dryRunErr, apierrors.ReasonForError(dryRunErr))
	// Without an expected Invalid error, the dry-run must pass. Metacontroller
	// also keeps the child for other errors, for example Forbidden, so the UID
	// check below cannot find such an error.
	if c.wantDryRunInvalid && !apierrors.IsInvalid(dryRunErr) {
		t.Fatalf("expected an Invalid dry-run error, got %v", dryRunErr)
	}
	if !c.wantDryRunInvalid && dryRunErr != nil {
		t.Fatalf("expected no dry-run error, got %v", dryRunErr)
	}

	// The desired Pod does not change, so the Pod must stay after each change
	// of another field manager.
	for i := range 3 {
		changePodGeneration(t, f, c.name, 3600-int64(i))
		requireSameUID(t, f, c.name, uid)
	}

	// The hook changes an immutable field. Metacontroller must recreate the
	// Pod one time, and then keep the new Pod.
	workingDir.Store(ptr.To("/tmp"))
	pod = waitForPod(t, f, c.name, func(pod *v1.Pod) bool {
		return pod.UID != uid && pod.Spec.Containers[0].WorkingDir == "/tmp" &&
			pod.Annotations["metacontroller.io/ssa-recreate-baseline"] != ""
	})
	if pod.Annotations["test.metacontroller.io/mutated"] != "true" {
		t.Fatalf("the webhook did not change the new Pod: %v", pod.Annotations)
	}
	requireContainers(t, pod, c.wantContainers)
	if c.wantImage != "" && pod.Spec.Containers[0].Image != c.wantImage {
		t.Fatalf("replacement container image = %q, want %q", pod.Spec.Containers[0].Image, c.wantImage)
	}
	uid = pod.UID
	changePodGeneration(t, f, c.name, 1800)
	requireSameUID(t, f, c.name, uid)
}

// requireContainers makes sure that the Pod has exactly the containers with
// the names in want, in this order.
func requireContainers(t *testing.T, pod *v1.Pod, want []string) {
	t.Helper()
	got := make([]string, 0, len(pod.Spec.Containers))
	for _, container := range pod.Spec.Containers {
		got = append(got, container.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("expected the containers %v in Pod %s, got %v", want, pod.Name, got)
	}
}

// waitForPod waits until the Pod exists and match returns true for it.
func waitForPod(t *testing.T, f *framework.Fixture, namespace string, match func(*v1.Pod) bool) *v1.Pod {
	t.Helper()
	var pod *v1.Pod
	err := f.Wait(func() (bool, error) {
		got, err := f.Clientset().CoreV1().Pods(namespace).Get(context.TODO(), namespace, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		pod = got
		return match(got), nil
	})
	if err != nil {
		t.Fatalf("the expected Pod does not exist: %v", err)
	}
	return pod
}

// changePodGeneration changes the Pod with another field manager. The change
// increments the generation of the Pod. Then the cache of Metacontroller does
// not match, and the next sync examines the Pod again. A restart of
// Metacontroller has a similar effect, but it also clears the cache.
func changePodGeneration(t *testing.T, f *framework.Fixture, namespace string, activeDeadlineSeconds int64) {
	t.Helper()
	patch := fmt.Sprintf(`{"spec":{"activeDeadlineSeconds":%d}}`, activeDeadlineSeconds)
	changed, err := f.Clientset().CoreV1().Pods(namespace).Patch(context.TODO(), namespace, types.MergePatchType, []byte(patch), metav1.PatchOptions{FieldManager: "test-other-manager"})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Pod generation after the change: %d", changed.Generation)
}

// requireSameUID makes sure that the Pod keeps its UID for stableWindow.
func requireSameUID(t *testing.T, f *framework.Fixture, namespace string, uid types.UID) {
	t.Helper()
	// The poll context has no deadline. A deadline can stop a client request
	// at the end of the window. The condition ends the window.
	end := time.Now().Add(stableWindow)
	var changed string
	err := wait.PollUntilContextCancel(context.TODO(), 100*time.Millisecond, true, func(ctx context.Context) (bool, error) {
		pod, err := f.Clientset().CoreV1().Pods(namespace).Get(ctx, namespace, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			changed = "the Pod was deleted"
			return true, nil
		case err != nil:
			return false, err
		case pod.UID != uid:
			changed = fmt.Sprintf("the Pod has a new UID %s, want %s", pod.UID, uid)
			return true, nil
		}
		return time.Now().After(end), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if changed != "" {
		t.Fatalf("Metacontroller recreated the Pod, but the desired Pod did not change: %s", changed)
	}
}

// TestRecreate_whenWebhookAddsSidecarOnCreate_keepsChild tests issue 1376. A
// mutating webhook adds a container and an annotation to the Pod on CREATE.
// The API server does not give these fields to the field manager of
// Metacontroller. Thus a server-side apply without them keeps them. When the
// hook changes an immutable field, Metacontroller recreates the Pod one time.
func TestRecreate_whenWebhookAddsSidecarOnCreate_keepsChild(t *testing.T) {
	runRecreateWebhookCase(t, recreateWebhookCase{
		name:       "ssa-recreate-webhook-sidecar",
		parentKind: "SSARecreateWebhookSidecarParent",
		createPatch: `[
			{"op":"add","path":"/metadata/annotations","value":{"test.metacontroller.io/mutated":"true"}},
			{"op":"add","path":"/spec/containers/-","value":{"name":"sidecar","image":"busybox"}}
		]`,
		wantDryRunInvalid: false,
		wantContainers:    []string{"main", "sidecar"},
	})
}

// TestRecreate_whenWebhookChangesImmutableFieldOnCreate_keepsChild tests issue
// 1376. A mutating webhook changes the command of the container that the sync
// hook sets. The field manager of Metacontroller owns the command. Thus a
// forced server-side apply sets the command back, and the API server returns
// Invalid, because the Pod spec is immutable. The desired Pod does not change,
// so Metacontroller must not delete the Pod. When the hook changes an
// immutable field, Metacontroller recreates the Pod one time.
func TestRecreate_whenWebhookChangesImmutableFieldOnCreate_keepsChild(t *testing.T) {
	runRecreateWebhookCase(t, recreateWebhookCase{
		name:       "ssa-recreate-webhook-immutable",
		parentKind: "SSARecreateWebhookImmutableParent",
		createPatch: `[
			{"op":"add","path":"/metadata/annotations","value":{"test.metacontroller.io/mutated":"true"}},
			{"op":"replace","path":"/spec/containers/0/command","value":["sleep","7200"]}
		]`,
		wantDryRunInvalid: true,
		wantContainers:    []string{"main"},
	})
}

// TestRecreate_whenWebhookChangesMutableFieldOnCreate_keepsChild tests that
// a differing update dry run does not replace a Pod with the admitted image.
func TestRecreate_whenWebhookChangesMutableFieldOnCreate_keepsChild(t *testing.T) {
	runRecreateWebhookCase(t, recreateWebhookCase{
		name:       "ssa-recreate-webhook-mutable",
		parentKind: "SSARecreateWebhookMutableParent",
		createPatch: `[
			{"op":"add","path":"/metadata/annotations","value":{"test.metacontroller.io/mutated":"true"}},
			{"op":"replace","path":"/spec/containers/0/image","value":"busybox:1.36"}
		]`,
		wantContainers: []string{"main"},
		wantImage:      "busybox:1.36",
	})
}

func TestRecreate_whenWebhookChangesImageOnBaselineWrite_keepsChild(t *testing.T) {
	runRecreateWebhookCase(t, recreateWebhookCase{
		name:           "ssa-recreate-webhook-update",
		parentKind:     "SSARecreateWebhookUpdateParent",
		createPatch:    `[{"op":"add","path":"/metadata/annotations","value":{"test.metacontroller.io/mutated":"true"}}]`,
		baselinePatch:  `[{"op":"replace","path":"/spec/containers/0/image","value":"busybox:1.36"}]`,
		wantContainers: []string{"main"},
		wantImage:      "busybox:1.36",
	})
}
