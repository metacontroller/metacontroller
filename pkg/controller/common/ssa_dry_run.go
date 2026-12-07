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

package common

import (
	"context"
	"encoding/json"
	"fmt"

	dynamicclientset "metacontroller/pkg/dynamic/clientset"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
)

// ssaDryRunMatches sends desired as a server-side apply dry-run request. It
// returns true if the result is equal to observed. The result is the object
// that the API server writes after defaults and normalization.
//
// The request contains the resourceVersion of observed. The API server uses
// it as a precondition. If the object changed after we read it, the API
// server returns a Conflict error, and the function returns that error.
func ssaDryRunMatches(ctx context.Context, client *dynamicclientset.ResourceClient, fieldManager string, observed, desired *unstructured.Unstructured) (bool, error) {
	withPrecondition := desired.DeepCopy()
	withPrecondition.SetResourceVersion(observed.GetResourceVersion())
	data, err := json.Marshal(withPrecondition)
	if err != nil {
		return false, err
	}
	dryRunPatched, err := client.Namespace(observed.GetNamespace()).Patch(ctx, observed.GetName(), types.ApplyPatchType, data, metav1.PatchOptions{
		FieldManager: fieldManager,
		Force:        ptr.To(true),
		DryRun:       []string{metav1.DryRunAll},
	})
	if err != nil {
		return false, err
	}
	if observed.GetUID() != dryRunPatched.GetUID() {
		return false, fmt.Errorf("UID changed during dry run for server-side apply, expected UID %s but got UID %s", observed.GetUID(), dryRunPatched.GetUID())
	}
	return DeepEqual(sanitizeForSSACompare(dryRunPatched).UnstructuredContent(), sanitizeForSSACompare(observed).UnstructuredContent()), nil
}
