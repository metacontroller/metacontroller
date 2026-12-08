/*
Copyright 2018 Google Inc.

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
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
	dynamicdiscovery "metacontroller/pkg/dynamic/discovery"
)

type decoratorSelector struct {
	labelSelectors      common.SyncMap[string, labels.Selector]
	annotationSelectors common.SyncMap[string, labels.Selector]
	// allowDeleteParent has the same keys as the selectors. A value is true
	// only if each resource rule with this key has allowDeleteParent: true.
	allowDeleteParent common.SyncMap[string, bool]
}

func newDecoratorSelector(resources *dynamicdiscovery.ResourceMap, dc *v1alpha1.DecoratorController) (*decoratorSelector, error) {
	ds := &decoratorSelector{}

	for _, parent := range dc.Spec.Resources {
		// Keep the map by Group and Kind. Ignore Version.
		resource := resources.Get(parent.APIVersion, parent.Resource)
		if resource == nil {
			return nil, fmt.Errorf("can't find resource %q in apiVersion %q", parent.Resource, parent.APIVersion)
		}
		key := selectorMapKey(resource.Group, resource.Kind)

		// Convert the label selector to the internal form.
		if parent.LabelSelector != nil {
			selector, err := metav1.LabelSelectorAsSelector(parent.LabelSelector)
			if err != nil {
				return nil, fmt.Errorf("can't convert label selector for parent resource %q in apiVersion %q: %w", parent.Resource, parent.APIVersion, err)
			}
			ds.labelSelectors.Store(key, selector)
		} else {
			// Add an explicit selector so we can tell the difference between
			// missing (not a type we care about) and empty (select everything).
			ds.labelSelectors.Store(key, labels.Everything())
		}

		// Convert the annotation selector to a label selector, then to internal form.
		if parent.AnnotationSelector != nil {
			labelSelector := &metav1.LabelSelector{
				MatchLabels:      parent.AnnotationSelector.MatchAnnotations,
				MatchExpressions: parent.AnnotationSelector.MatchExpressions,
			}
			selector, err := metav1.LabelSelectorAsSelector(labelSelector)
			if err != nil {
				return nil, fmt.Errorf("can't convert annotation selector for parent resource %q in apiVersion %q: %w", parent.Resource, parent.APIVersion, err)
			}
			ds.annotationSelectors.Store(key, selector)
		} else {
			// Add an explicit selector so we can tell the difference between
			// missing (not a type we care about) and empty (select everything).
			ds.annotationSelectors.Store(key, labels.Everything())
		}

		// The delete is allowed only if all rules with this key allow it.
		allow := parent.AllowDeleteParent != nil && *parent.AllowDeleteParent
		if existing, ok := ds.allowDeleteParent.Load(key); ok {
			allow = existing && allow
		}
		ds.allowDeleteParent.Store(key, allow)
	}

	return ds, nil
}

func (ds *decoratorSelector) Matches(obj *unstructured.Unstructured) bool {
	// Look up the label and annotation selectors for this object.
	// Use only Group and Kind. Ignore Version.
	apiGroup, _ := common.ParseAPIVersion(obj.GetAPIVersion())
	key := selectorMapKey(apiGroup, obj.GetKind())

	labelSelector, okL := ds.labelSelectors.Load(key)
	annotationSelector, okA := ds.annotationSelectors.Load(key)
	if !okL || !okA {
		// This object is not a kind we care about, so it doesn't match.
		return false
	}

	// It must match both selectors.
	return labelSelector.Matches(labels.Set(obj.GetLabels())) &&
		annotationSelector.Matches(labels.Set(obj.GetAnnotations()))
}

// AllowsDeleteParent tells if the resource rules of the object let the sync
// hook delete the object. It returns false for an object of a kind that no
// rule selects.
func (ds *decoratorSelector) AllowsDeleteParent(obj *unstructured.Unstructured) bool {
	apiGroup, _ := common.ParseAPIVersion(obj.GetAPIVersion())
	allow, _ := ds.allowDeleteParent.Load(selectorMapKey(apiGroup, obj.GetKind()))
	return allow
}

func selectorMapKey(apiGroup, kind string) string {
	return fmt.Sprintf("%s.%s", kind, apiGroup)
}
