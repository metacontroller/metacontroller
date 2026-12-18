/*
 *
 * Copyright 2026. Metacontroller authors.
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 * https://www.apache.org/licenses/LICENSE-2.0
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 * /
 */

package v1

import (
	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common/api"
	v1 "metacontroller/pkg/controller/common/api/v1"
	v2 "metacontroller/pkg/controller/common/api/v2"
	"metacontroller/pkg/controller/composite/api/common"
	dynamicobject "metacontroller/pkg/dynamic/object"
	"metacontroller/pkg/logging"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// CompositeHookRequest is the object sent as JSON to the sync and finalize hooks.
type CompositeHookRequest struct {
	Controller *v1alpha1.CompositeController `json:"controller"`
	Parent     *unstructured.Unstructured    `json:"parent"`
	Children   v1.RelativeObjectMap          `json:"children"`
	Related    v1.RelativeObjectMap          `json:"related"`
	Finalizing bool                          `json:"finalizing"`
}

// CompositeHookResponse is the expected format of the JSON response from the sync and finalize hooks.
type CompositeHookResponse struct {
	Status   map[string]interface{}       `json:"status"`
	Children []*unstructured.Unstructured `json:"children"`

	ResyncAfterSeconds float64 `json:"resyncAfterSeconds"`

	// GracePeriodSeconds is the grace period for each child that this response
	// deletes. Nil means the default grace period of the object.
	GracePeriodSeconds *int64 `json:"gracePeriodSeconds,omitempty"`

	// Finalized is only used by the finalize hook.
	Finalized bool `json:"finalized"`

	// DeleteParent asks Metacontroller to delete the parent. Metacontroller
	// uses it only from the sync hook. Metacontroller refuses the request if
	// the parent has a controller reference.
	DeleteParent bool `json:"deleteParent,omitempty"`

	// UpdatedCondition is the condition Updated that the rollout sets in
	// Status. The hook cannot set it. The status update uses it to compare
	// the condition with the live parent.
	UpdatedCondition *RolloutCondition `json:"-"`
}

// RolloutCondition is the condition Updated that the rollout sets, and the
// hook status before the rollout changed it.
type RolloutCondition struct {
	// Condition is the condition that the rollout sets.
	Condition *dynamicobject.StatusCondition
	// HookStatus is a copy of the status in the hook response before the
	// rollout set the condition. It is not nil.
	HookStatus map[string]interface{}
}

type requestBuilder struct {
	controller *v1alpha1.CompositeController
	parent     *unstructured.Unstructured
	children   api.ObjectMap
	related    api.ObjectMap
	finalizing bool
}

func NewRequestBuilder() common.WebhookRequestBuilder {
	return &requestBuilder{}
}

func (r *requestBuilder) WithController(controller *v1alpha1.CompositeController) common.WebhookRequestBuilder {
	r.controller = controller
	return r
}

func (r *requestBuilder) WithParent(parent *unstructured.Unstructured) common.WebhookRequestBuilder {
	r.parent = parent
	return r
}

func (r *requestBuilder) WithChildren(children api.ObjectMap) common.WebhookRequestBuilder {
	r.children = children
	return r
}

func (r *requestBuilder) WithRelatedObjects(related api.ObjectMap) common.WebhookRequestBuilder {
	r.related = related
	return r
}

func (r *requestBuilder) IsFinalizing() common.WebhookRequestBuilder {
	r.finalizing = true
	return r
}

func (r *requestBuilder) Build() api.WebhookRequest {
	// Convert to RelativeObjectMap for v1 API compatibility
	childrenRelative := r.toRelativeObjectMap(r.children, "children")
	relatedRelative := r.toRelativeObjectMap(r.related, "related")

	return &CompositeHookRequest{
		Controller: r.controller,
		Parent:     r.parent,
		Children:   childrenRelative,
		Related:    relatedRelative,
		Finalizing: r.finalizing,
	}
}

// toRelativeObjectMap safely converts an ObjectMap to RelativeObjectMap with validation
func (r *requestBuilder) toRelativeObjectMap(objMap api.ObjectMap, fieldName string) v1.RelativeObjectMap {
	if objMap == nil {
		return make(v1.RelativeObjectMap)
	}

	// Validate parent context exists for relative naming
	if r.parent == nil {
		// Log warning but continue with empty map rather than panicking
		logging.Logger.V(1).Info("Composite v1 requestBuilder: parent context is nil when converting field to RelativeObjectMap; returning empty map", "field", fieldName)
		// This maintains backward compatibility while highlighting the issue
		return make(v1.RelativeObjectMap)
	}

	// Handle conversion from different ObjectMap types
	switch typed := objMap.(type) {
	case v1.RelativeObjectMap:
		// Already in correct format
		return typed
	case v2.UniformObjectMap:
		// Use efficient direct conversion
		return typed.Convert(r.parent)
	default:
		// Fallback for any other ObjectMap implementation
		// This preserves extensibility while providing safe conversion
		return v1.MakeRelativeObjectMap(r.parent, objMap.List())
	}
}

func (r *CompositeHookRequest) GetRootObject() *unstructured.Unstructured {
	return r.Parent
}
