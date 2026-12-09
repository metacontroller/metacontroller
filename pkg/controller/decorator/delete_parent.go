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
	"context"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/klog/v2"

	"metacontroller/pkg/controller/common"
	v1 "metacontroller/pkg/controller/decorator/api/v1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	"metacontroller/pkg/events"
)

// handleDeleteParent deletes the parent if the sync hook set deleteParent
// and the resource rule of the parent has allowDeleteParent: true.
// If handled is true, the caller must stop the sync and return err. Then
// Metacontroller does not apply the attachments of the response and does not
// update the parent labels, annotations, status, or finalizers.
// If the delete is not allowed, handleDeleteParent records a Warning event
// and returns handled=false. Then the caller continues the normal sync.
func (c *decoratorController) handleDeleteParent(ctx context.Context, parentClient *dynamicclientset.ResourceClient, parent *unstructured.Unstructured, syncResult *v1.DecoratorHookResponse) (handled bool, err error) {
	if !syncResult.DeleteParent || parent.GetDeletionTimestamp() != nil {
		return false, nil
	}
	if allowed, refuseReason := common.CheckDeleteParent(parent, c.parentSelector.AllowsDeleteParent(parent)); !allowed {
		c.eventRecorder.Eventf(parent, corev1.EventTypeWarning, events.ReasonParentDeleteRefused,
			"Sync hook set deleteParent, but Metacontroller did not delete the parent: %s", refuseReason)
		return false, nil
	}
	deleted, err := common.DeleteParent(ctx, parentClient, parent)
	switch {
	case err != nil:
		return true, err
	case deleted:
		c.logger.V(2).Info("Sent the delete request for the parent because the sync hook set deleteParent", "kind", parent.GetKind(), "object", klog.KObj(parent))
		c.eventRecorder.Event(parent, corev1.EventTypeNormal, events.ReasonParentDeleted, "Sent the delete request for the parent because the sync hook set deleteParent. A finalizer can keep the parent for some time")
	default:
		c.logger.V(4).Info("Parent was already deleted", "kind", parent.GetKind(), "object", klog.KObj(parent))
	}
	return true, nil
}
