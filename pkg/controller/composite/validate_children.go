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
	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
	"metacontroller/pkg/controller/common/api"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// warnInvalidChildren records a Warning event for each desired child that
// breaks a rule. The events are on the parent and on the CompositeController.
// Metacontroller still applies these children.
func (pc *parentController) warnInvalidChildren(parent *unstructured.Unstructured, desired api.ObjectMap) {
	declared := make([]v1alpha1.ResourceRule, 0, len(pc.cc.Spec.ChildResources))
	for _, child := range pc.cc.Spec.ChildResources {
		declared = append(declared, child.ResourceRule)
	}
	invalid := common.FindInvalidChildren(common.ClientsetKindLookup(pc.dynClient), parent, declared, desired)
	common.WarnInvalidChildren(pc.eventRecorder, pc.cc, parent, invalid)
}
