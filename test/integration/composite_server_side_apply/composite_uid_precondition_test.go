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
	"testing"

	v1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"

	"metacontroller/test/integration/framework"
)

// ServerSideApply.Apply puts the UID of the observed child into its patches.
// This test examines the behavior of the API server that Apply uses. Another
// client deletes the child and creates a different object with the same
// name. The API server must reject both patches with the old UID, and the
// different object must not change. A patch with the correct UID must
// succeed. After the delete, a patch with the UID must not create the object
// again, also with a resourceVersion.
func TestServerSideApply_whenObjectIsReplaced_rejectsPatchWithOldUID(t *testing.T) {
	const namespace = "test-ssa-uid-precondition"
	const annotation = "metacontroller.k8s.io/last-applied-configuration"
	f := framework.NewFixture(t)
	defer f.TearDown()
	f.CreateNamespace(namespace)
	configMaps := f.Clientset().CoreV1().ConfigMaps(namespace)

	old, err := configMaps.Create(context.TODO(), &v1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: namespace},
		Data:       map[string]string{"key": "old"},
	}, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := configMaps.Delete(context.TODO(), namespace, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	other, err := configMaps.Create(context.TODO(), &v1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: namespace, Annotations: map[string]string{annotation: "{}"}},
		Data:       map[string]string{"key": "other"},
	}, metav1.CreateOptions{FieldManager: "other-client"})
	if err != nil {
		t.Fatal(err)
	}

	applyPatch := func(uid types.UID, resourceVersion string) error {
		metadata := map[string]interface{}{"name": namespace, "namespace": namespace, "uid": string(uid)}
		if resourceVersion != "" {
			metadata["resourceVersion"] = resourceVersion
		}
		patch, err := json.Marshal(map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "ConfigMap",
			"metadata":   metadata,
			"data":       map[string]interface{}{"key": "desired"},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = configMaps.Patch(context.TODO(), namespace, types.ApplyPatchType, patch, metav1.PatchOptions{FieldManager: fieldManager, Force: ptr.To(true)})
		return err
	}
	jsonPatch := func(uid types.UID) error {
		patch, err := json.Marshal([]map[string]interface{}{
			{"op": "test", "path": "/metadata/uid", "value": string(uid)},
			{"op": "remove", "path": "/metadata/annotations/metacontroller.k8s.io~1last-applied-configuration"},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = configMaps.Patch(context.TODO(), namespace, types.JSONPatchType, patch, metav1.PatchOptions{})
		return err
	}

	if err := jsonPatch(old.GetUID()); !apierrors.IsInvalid(err) {
		t.Errorf("expected Invalid for the JSON patch with the old UID, got %v", err)
	}
	if err := applyPatch(old.GetUID(), ""); !apierrors.IsInvalid(err) {
		t.Errorf("expected Invalid for the server-side apply patch with the old UID, got %v", err)
	}
	got, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["key"] != "other" || got.Annotations[annotation] != "{}" || got.ResourceVersion != other.ResourceVersion {
		t.Errorf("expected no change of the other object, got data %v, annotations %v, resourceVersion %s (was %s)", got.Data, got.Annotations, got.ResourceVersion, other.ResourceVersion)
	}

	if err := jsonPatch(other.GetUID()); err != nil {
		t.Errorf("expected that the JSON patch with the correct UID succeeds, got %v", err)
	}
	current, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := applyPatch(other.GetUID(), current.ResourceVersion); err != nil {
		t.Errorf("expected that the server-side apply patch with the correct UID and resourceVersion succeeds, got %v", err)
	}
	deletedVersion, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if err := configMaps.Delete(context.TODO(), namespace, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	// The Recreate methods also send the resourceVersion. The API server
	// ignores it for a create, so only the UID stops the create.
	for name, resourceVersion := range map[string]string{"without resourceVersion": "", "with resourceVersion": deletedVersion.ResourceVersion} {
		if err := applyPatch(other.GetUID(), resourceVersion); !apierrors.IsConflict(err) {
			t.Errorf("expected Conflict for the server-side apply patch %s after the delete, got %v", name, err)
		}
		if _, err := configMaps.Get(context.TODO(), namespace, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
			t.Errorf("expected that the patch %s did not create the object again, got %v", name, err)
		}
	}
}
