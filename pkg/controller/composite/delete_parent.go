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
	"context"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/klog/v2"

	"metacontroller/pkg/controller/common"
	v1 "metacontroller/pkg/controller/composite/api/v1"
	"metacontroller/pkg/events"
)

// handleDeleteParent deletes the parent if the sync hook set deleteParent.
// If handled is true, the caller must stop the sync and return err. Then
// Metacontroller does not apply the children of the response and does not
// update the parent.
// If the delete is not allowed, handleDeleteParent records a Warning event
// and returns handled=false. Then the caller continues the normal sync.
func (pc *parentController) handleDeleteParent(ctx context.Context, parent *unstructured.Unstructured, syncResult *v1.CompositeHookResponse) (handled bool, err error) {
	if !syncResult.DeleteParent || parent.GetDeletionTimestamp() != nil {
		return false, nil
	}
	if allowed, refuseReason := common.CheckDeleteParent(parent, true); !allowed {
		pc.eventRecorder.Eventf(parent, corev1.EventTypeWarning, events.ReasonParentDeleteRefused,
			"Sync hook set deleteParent, but Metacontroller did not delete the parent: %s", refuseReason)
		return false, nil
	}
	deleted, err := common.DeleteParent(ctx, pc.parentClient, parent)
	switch {
	case err != nil:
		return true, err
	case deleted:
		pc.logger.V(2).Info("Sent the delete request for the parent because the sync hook set deleteParent", "parent_kind", pc.parentResource.Kind, "object", klog.KObj(parent))
		pc.eventRecorder.Event(parent, corev1.EventTypeNormal, events.ReasonParentDeleted, "Sent the delete request for the parent because the sync hook set deleteParent. A finalizer can keep the parent for some time")
	default:
		pc.logger.V(4).Info("Parent was already deleted", "parent_kind", pc.parentResource.Kind, "object", klog.KObj(parent))
	}
	return true, nil
}

// deleteParentRequested tells if the sync hook set deleteParent and the
// checks allow the delete. It uses the same checks as handleDeleteParent, but
// it does not record events. syncRevisions calls it before the rollout
// changes and saves the claims of the revisions.
func deleteParentRequested(parent *unstructured.Unstructured, syncResult *v1.CompositeHookResponse) bool {
	if !syncResult.DeleteParent || parent.GetDeletionTimestamp() != nil {
		return false
	}
	allowed, _ := common.CheckDeleteParent(parent, true)
	return allowed
}
