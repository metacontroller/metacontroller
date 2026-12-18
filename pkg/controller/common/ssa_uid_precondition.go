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
	"encoding/json"
	"strings"

	dynamicapply "metacontroller/pkg/dynamic/apply"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
)

// The informer can show an old child. Another client can delete this child
// and create a different object with the same name. A patch without a
// precondition then changes the different object, and a forced server-side
// apply also adds the controller reference of the parent (issue 1383). The
// UID of the observed child is the precondition. A resourceVersion
// precondition also stops this patch. But it also stops a patch after each
// status change of the child, so it causes many Conflict errors.
//
// ssaApplyPatchForObserved returns the server-side apply patch of desired
// with the UID of observed. The API server rejects the patch if the object
// with this name has a different UID. It also rejects the patch if no object
// has this name, so the patch does not create the child again. The API
// server does not record metadata.uid in managedFields. Thus the UID does
// not change the owned fields.
func ssaApplyPatchForObserved(desired, observed *unstructured.Unstructured) ([]byte, error) {
	withUID := desired.DeepCopy()
	withUID.SetUID(observed.GetUID())
	return json.Marshal(withUID)
}

// removeLastAppliedPatch returns a JSON patch that removes the last-applied
// annotation of dynamic apply. The first operation tests the UID, so the API
// server rejects the patch for an object with a different UID.
func removeLastAppliedPatch(uid types.UID) ([]byte, error) {
	annotation := strings.ReplaceAll(strings.ReplaceAll(dynamicapply.LastAppliedAnnotation, "~", "~0"), "/", "~1")
	return json.Marshal([]map[string]interface{}{
		{"op": "test", "path": "/metadata/uid", "value": string(uid)},
		{"op": "remove", "path": "/metadata/annotations/" + annotation},
	})
}
