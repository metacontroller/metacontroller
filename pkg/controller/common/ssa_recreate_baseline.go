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

package common

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	"metacontroller/pkg/logging"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"k8s.io/utils/ptr"
)

const (
	recreateBaselineAnnotation = "metacontroller.io/ssa-recreate-baseline"
	recreateDigestSize         = sha256.Size * 2
)

func stripRecreateBaseline(obj *unstructured.Unstructured) {
	annotations := obj.GetAnnotations()
	if _, ok := annotations[recreateBaselineAnnotation]; !ok {
		return
	}
	delete(annotations, recreateBaselineAnnotation)
	if len(annotations) == 0 {
		annotations = nil
	}
	obj.SetAnnotations(annotations)
}

// recreateBaselineScope binds a baseline to the child, parent and apply manager.
func recreateBaselineScope(uid types.UID, apiVersion string, parent *unstructured.Unstructured, manager string) string {
	scope, _ := json.Marshal([]string{string(uid), apiVersion, string(parent.GetUID()), manager})
	return fingerprint(scope)
}

func fingerprint(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func recreateBaseline(child, parent *unstructured.Unstructured, manager string, desired []byte) string {
	if child.GetUID() == "" || child.GetResourceVersion() == "" || parent.GetUID() == "" {
		return ""
	}
	owned, ok := recreateOwnedProjection(child, manager)
	if !ok || owned.fields == "" {
		return ""
	}
	return strings.Join([]string{"v1", recreateBaselineScope(child.GetUID(), child.GetAPIVersion(), parent, manager),
		fingerprint(desired), owned.fields, owned.collectionDigests()}, ":")
}

// keepAfterRecreateDryRun is called only when an update dry run differs or
// returns Invalid. Creation evidence takes precedence over the legacy cache.
func keepAfterRecreateDryRun(child, parent *unstructured.Unstructured, manager string, desired []byte, invalid, desiredUnchanged bool) bool {
	marker := strings.SplitN(child.GetAnnotations()[recreateBaselineAnnotation], ":", 5)
	if len(marker) != 5 || marker[0] != "v1" || marker[1] != recreateBaselineScope(child.GetUID(), child.GetAPIVersion(), parent, manager) ||
		len(marker[2]) != recreateDigestSize || len(marker[3]) != recreateDigestSize ||
		len(marker[4]) > maxRecreateCollectionDigests*recreateDigestSize || len(marker[4])%recreateDigestSize != 0 ||
		!validHex(marker[2]) || !validHex(marker[3]) || !validHex(marker[4]) {
		return invalid && desiredUnchanged
	}
	if marker[2] != fingerprint(desired) {
		return false
	}
	owned, ok := recreateOwnedProjection(child, manager)
	if !ok {
		return invalid && desiredUnchanged
	}
	return owned.matches(marker[3], marker[4])
}

func validHex(digest string) bool {
	_, err := hex.DecodeString(digest)
	return err == nil
}

// writeRecreateBaseline retries resource version conflicts for the same UID.
// Each attempt writes the fingerprint from the original creation response.
func writeRecreateBaseline(ctx context.Context, client *dynamicclientset.ResourceClient, name string, uid, parentUID types.UID, live *unstructured.Unstructured, baseline string) (*unstructured.Unstructured, error) {
	var updated *unstructured.Unstructured
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if live == nil {
			var err error
			live, err = client.Get(ctx, name, metav1.GetOptions{})
			if err != nil {
				return err
			}
		}
		owner := metav1.GetControllerOfNoCopy(live)
		if live.GetUID() != uid || live.GetDeletionTimestamp() != nil || owner == nil || owner.UID != parentUID {
			return nil
		}
		if live.GetAnnotations()[recreateBaselineAnnotation] == baseline {
			updated = live
			return nil
		}
		if live.GetResourceVersion() == "" {
			return errors.New("child has no resource version")
		}
		patch, err := json.Marshal(struct {
			Metadata metav1.ObjectMeta `json:"metadata"`
		}{Metadata: metav1.ObjectMeta{
			UID: live.GetUID(), ResourceVersion: live.GetResourceVersion(),
			Annotations: map[string]string{recreateBaselineAnnotation: baseline},
		}})
		if err != nil {
			return err
		}
		result, err := client.Patch(ctx, name, types.MergePatchType, patch, metav1.PatchOptions{
			FieldManager: "metacontroller-recreate-baseline",
		})
		live = nil
		if err == nil {
			if result.GetAnnotations()[recreateBaselineAnnotation] != baseline {
				return errors.New("API server did not store the server-side apply recreation baseline")
			}
			updated = result
		}
		return err
	})
	return updated, err
}

// applyChild uses SSA for both create and update. Only a confirmed create
// can establish the baseline for a Recreate or RollingRecreate child.
func (h *ServerSideApply) applyChild(ctx context.Context, op *ApplyOperation, data []byte, method v1alpha1.ChildUpdateMethod) (*unstructured.Unstructured, string, error) {
	client := h.client.Namespace(op.desired.GetNamespace())
	options := metav1.PatchOptions{FieldManager: h.ssaOptions.FieldManager, Force: ptr.To(true)}
	if op.observed != nil || !isRecreateMethod(method) {
		child, err := client.Patch(ctx, op.desired.GetName(), types.ApplyPatchType, data, options)
		return child, "", err
	}
	child, created, err := client.PatchWithCreateResult(ctx, op.desired.GetName(), data, options)
	var baseline string
	if created {
		baseline = recreateBaseline(child, op.parent, options.FieldManager, data)
	}
	return child, baseline, err
}

// pendingRecreateBaseline keeps only the original fingerprint. The cache
// ties it to the child UID and drops it when the entry is replaced or deleted.
type pendingRecreateBaseline struct {
	fingerprint string
	retries     int
}

func (h *ServerSideApply) persistNewRecreateBaseline(ctx context.Context, parent, created *unstructured.Unstructured, key, baseline string) error {
	if baseline == "" {
		return nil
	}
	client := h.client.Namespace(created.GetNamespace())
	_, err := writeRecreateBaseline(ctx, client, created.GetName(), created.GetUID(), parent.GetUID(), created, baseline)
	if err == nil {
		return nil
	}
	entry, ok := lastUpdatedCache.Load(key)
	if ok && entry.uid == created.GetUID() && entry.resourceversion == created.GetResourceVersion() && retryableBaselineError(err) {
		next := *entry
		next.pendingBaseline = &pendingRecreateBaseline{fingerprint: baseline, retries: 3}
		if lastUpdatedCache.swapEntry(key, entry, &next) {
			return fmt.Errorf("store server-side apply recreation baseline: %w", err)
		}
	}
	logRecreateBaselineFailure(err, created)
	return nil
}

// retryRecreateBaseline returns true if the caller must wait for the informer
// to observe the child again. A direct API read cannot replace the observed
// object that the controller checked for ownership and selector matches.
func (h *ServerSideApply) retryRecreateBaseline(ctx context.Context, op *ApplyOperation, key string, method v1alpha1.ChildUpdateMethod) (bool, error) {
	if !isRecreateMethod(method) {
		return false, nil
	}
	entry, ok := lastUpdatedCache.Load(key)
	if !ok || entry.pendingBaseline == nil || (op.observed != nil && op.observed.GetUID() != entry.uid) {
		return false, nil
	}
	pending := *entry.pendingBaseline
	scope := recreateBaselineScope(entry.uid, op.desired.GetAPIVersion(), op.parent, h.ssaOptions.FieldManager)
	if !strings.HasPrefix(pending.fingerprint, "v1:"+scope+":") {
		return false, nil
	}

	client := h.client.Namespace(op.desired.GetNamespace())
	updated, err := writeRecreateBaseline(ctx, client, op.desired.GetName(), entry.uid, op.parent.GetUID(), nil, pending.fingerprint)
	next := *entry
	if err != nil && retryableBaselineError(err) && pending.retries > 1 {
		pending.retries--
		next.pendingBaseline = &pending
		if lastUpdatedCache.swapEntry(key, entry, &next) {
			return true, fmt.Errorf("retry server-side apply recreation baseline: %w", err)
		}
		return true, nil
	}
	next.pendingBaseline = nil
	lastUpdatedCache.swapEntry(key, entry, &next)
	if apierrors.IsNotFound(err) && op.observed == nil {
		// The child disappeared while the annotation was pending. This
		// reconcile can create the desired child.
		return false, nil
	}
	if err != nil {
		logRecreateBaselineFailure(err, op.desired)
		return op.observed == nil, nil
	}
	return updated == nil || op.observed == nil || updated.GetResourceVersion() != op.observed.GetResourceVersion(), nil
}

func retryableBaselineError(err error) bool {
	var networkError net.Error
	return apierrors.IsConflict(err) || apierrors.IsInternalError(err) || apierrors.IsTimeout(err) ||
		apierrors.IsServerTimeout(err) || apierrors.IsServiceUnavailable(err) || apierrors.IsTooManyRequests(err) ||
		errors.As(err, &networkError)
}

func logRecreateBaselineFailure(err error, obj *unstructured.Unstructured) {
	logging.Logger.Error(err, "Could not store the server-side apply recreation baseline",
		"namespace", obj.GetNamespace(), "name", obj.GetName(), "kind", obj.GetKind())
}
