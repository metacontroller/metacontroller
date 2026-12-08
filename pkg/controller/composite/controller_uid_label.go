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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// controllerUIDLabel is the label key of the generated selector.
// Its value is the UID of the parent.
const controllerUIDLabel = "controller-uid"

// desiredChildLabels returns the labels of a desired child.
// If addUID is true and the child does not have the controller-uid label,
// it adds this label with the UID of the parent to the child.
// It does not change a value that the hook set.
// It returns an error if the labels of the child are not valid.
func desiredChildLabels(parent, child *unstructured.Unstructured, addUID bool) (map[string]string, error) {
	// We don't use GetLabels() because that swallows conversion errors.
	childLabels, _, err := unstructured.NestedStringMap(child.UnstructuredContent(), "metadata", "labels")
	if err != nil {
		return nil, err
	}
	if !addUID {
		return childLabels, nil
	}
	if _, ok := childLabels[controllerUIDLabel]; ok {
		return childLabels, nil
	}
	if childLabels == nil {
		childLabels = make(map[string]string, 1)
	}
	childLabels[controllerUIDLabel] = string(parent.GetUID())
	child.SetLabels(childLabels)
	return childLabels, nil
}

// addControllerUIDLabel adds the controller-uid label with the UID of the
// parent to each child that does not have this label. A child with labels
// that are not valid is not changed. The sync loop reports that error later.
func addControllerUIDLabel(parent *unstructured.Unstructured, children []*unstructured.Unstructured) {
	for _, child := range children {
		if child == nil {
			continue
		}
		_, _ = desiredChildLabels(parent, child, true)
	}
}
