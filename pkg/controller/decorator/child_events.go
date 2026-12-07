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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"metacontroller/pkg/controller/common"
)

// ignoresStatusChanges returns true if the rules for gvr ignore status
// changes. See common.IgnoresStatusChanges.
func (c *decoratorController) ignoresStatusChanges(gvr schema.GroupVersionResource) bool {
	rules := make([]common.StatusChangeRule, 0, len(c.dc.Spec.Attachments))
	for _, rule := range c.dc.Spec.Attachments {
		rules = append(rules, common.StatusChangeRule{
			Rule:                rule.ResourceRule,
			IgnoreStatusChanges: rule.IgnoreStatusChanges,
		})
	}
	return common.IgnoresStatusChanges(gvr, rules)
}

// hasKnownParent returns true if the controllerRef of child points to a parent
// of this controller.
func (c *decoratorController) hasKnownParent(child *unstructured.Unstructured) bool {
	controllerRef := metav1.GetControllerOf(child)
	return controllerRef != nil && c.resolveControllerRef(child.GetNamespace(), controllerRef) != nil
}
