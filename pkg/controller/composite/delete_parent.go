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

// deleteParentDecision is the result of the checks for deleteParent.
type deleteParentDecision int

const (
	// deleteParentIgnored: the sync hook did not set deleteParent, or the
	// parent already has a deletionTimestamp.
	deleteParentIgnored deleteParentDecision = iota
	// deleteParentRefused: the sync hook set deleteParent, but a check does
	// not allow the delete.
	deleteParentRefused
	// deleteParentAllowed: Metacontroller sends the delete request.
	deleteParentAllowed
)

// decideDeleteParent tells what Metacontroller does with deleteParent. It has
// no side effects. If the decision is deleteParentRefused, refuseReason gives
// the cause. syncRevisions and handleDeleteParent both use this function, so
// that they always make the same decision.
func decideDeleteParent(parent *unstructured.Unstructured, syncResult *v1.CompositeHookResponse) (decision deleteParentDecision, refuseReason string) {
	if !syncResult.DeleteParent || parent.GetDeletionTimestamp() != nil {
		return deleteParentIgnored, ""
	}
	if allowed, reason := common.CheckDeleteParent(parent, true); !allowed {
		return deleteParentRefused, reason
	}
	return deleteParentAllowed, ""
}

// handleDeleteParent deletes the parent if the sync hook set deleteParent.
// If handled is true, the caller must stop the sync and return err. Then
// Metacontroller does not apply the children of the response and does not
// update the parent.
// If the delete is not allowed, handleDeleteParent records a Warning event
// and returns handled=false. Then the caller continues the normal sync.
func (pc *parentController) handleDeleteParent(ctx context.Context, parent *unstructured.Unstructured, syncResult *v1.CompositeHookResponse) (handled bool, err error) {
	switch decision, refuseReason := decideDeleteParent(parent, syncResult); decision {
	case deleteParentIgnored:
		return false, nil
	case deleteParentRefused:
		pc.eventRecorder.Eventf(parent, corev1.EventTypeWarning, events.ReasonParentDeleteRefused,
			"Sync hook set deleteParent, but Metacontroller did not delete the parent: %s", refuseReason)
		return false, nil
	case deleteParentAllowed:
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
