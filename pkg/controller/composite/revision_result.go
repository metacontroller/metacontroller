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
	v1 "metacontroller/pkg/controller/composite/api/v1"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// aggregateRevisionResults builds a single sync result from the hook responses
// of all parent revisions. The first item in parentRevisions is the latest
// revision.
func aggregateRevisionResults(parentRevisions []*parentRevision, children []*unstructured.Unstructured) *v1.CompositeHookResponse {
	latest := parentRevisions[0]
	// We take parent status, grace period, and deleteParent only from the
	// latest revision. Only the latest revision decides which children
	// Metacontroller deletes, and if Metacontroller deletes the parent.
	syncResult := &v1.CompositeHookResponse{
		Status:             latest.syncResult.Status,
		Children:           children,
		GracePeriodSeconds: latest.syncResult.GracePeriodSeconds,
		DeleteParent:       latest.syncResult.DeleteParent,
		UpdatedCondition:   latest.syncResult.UpdatedCondition,
	}

	// Aggregate `resyncAfterSeconds` from all revisions.
	// The smallest positive value wins.
	for _, pr := range parentRevisions {
		if resync := pr.syncResult.ResyncAfterSeconds; resync > 0 &&
			(syncResult.ResyncAfterSeconds == 0 || resync < syncResult.ResyncAfterSeconds) {
			syncResult.ResyncAfterSeconds = resync
		}
	}

	// Aggregate `finalized` from all revisions. We're finalized if all agree.
	syncResult.Finalized = true
	for _, pr := range parentRevisions {
		if !pr.syncResult.Finalized {
			syncResult.Finalized = false
			break
		}
	}

	return syncResult
}
