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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
)

// ignoresStatusChanges returns true if the rules for gvr ignore status
// changes. See common.IgnoresStatusChanges.
//
// The CRD has a CEL rule that rejects ignoreStatusChanges with an update
// strategy that reads the child status. This function does the same check
// again, because the API server does not apply the CEL rule in all cases, for
// example with an old CRD. For such a rule, the function ignores the field.
// Then the rollout gets the status changes that it must have to continue.
// The function checks only the rules for gvr, thus it logs a message only for
// the resource of the handler that the message is about.
func (pc *parentController) ignoresStatusChanges(gvr schema.GroupVersionResource) bool {
	rules := make([]common.StatusChangeRule, 0, len(pc.cc.Spec.ChildResources))
	for _, rule := range pc.cc.Spec.ChildResources {
		if !common.RuleMatchesResource(rule.ResourceRule, gvr) {
			continue
		}
		ignore := rule.IgnoreStatusChanges
		if ignore != nil && *ignore && updateReadsChildStatus(rule.UpdateStrategy) {
			pc.logger.Info("Ignore ignoreStatusChanges, because the update strategy reads the child status",
				"apiVersion", rule.APIVersion, "resource", rule.Resource, "method", rule.UpdateStrategy.Method)
			ignore = nil
		}
		rules = append(rules, common.StatusChangeRule{
			Rule:                rule.ResourceRule,
			IgnoreStatusChanges: ignore,
		})
	}
	return common.IgnoresStatusChanges(gvr, rules)
}

// updateReadsChildStatus returns true if the update strategy reads the child
// status to continue a rollout. RollingInPlace reads it each time.
// RollingRecreate reads it only if it has status check conditions.
func updateReadsChildStatus(strategy *v1alpha1.CompositeControllerChildUpdateStrategy) bool {
	if strategy == nil {
		return false
	}
	switch strategy.Method {
	case v1alpha1.ChildUpdateRollingInPlace:
		return true
	case v1alpha1.ChildUpdateRollingRecreate:
		return len(strategy.StatusChecks.Conditions) > 0
	default:
		return false
	}
}

// hasKnownParent returns true if the controllerRef of child points to a parent
// of this controller. It returns false for an orphan child. It does not search
// for a parent that can adopt the child, because that search is expensive.
func (pc *parentController) hasKnownParent(child *unstructured.Unstructured) bool {
	controllerRef := metav1.GetControllerOf(child)
	return controllerRef != nil && pc.resolveControllerRef(child.GetNamespace(), controllerRef) != nil
}
