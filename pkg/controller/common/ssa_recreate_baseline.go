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
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	"metacontroller/pkg/logging"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
)

const (
	recreateBaselineAnnotation = "metacontroller.io/ssa-recreate-baseline"
	recreateBaselineVersion    = "v3"
	recreateDigestSize         = sha256.Size * 2
	recreateKeyEnv             = "METACONTROLLER_RECREATE_HMAC_KEY"
)

// All controllers in this process must use the same key.
var recreateKey = sync.OnceValues(loadRecreateKey)

func loadRecreateKey() ([]byte, error) {
	if value, ok := os.LookupEnv(recreateKeyEnv); ok {
		if len(value) < sha256.Size {
			return nil, fmt.Errorf("%s must contain at least %d bytes", recreateKeyEnv, sha256.Size)
		}
		return []byte(value), nil
	}
	key := make([]byte, sha256.Size)
	_, err := rand.Read(key)
	return key, err
}

func signRecreateBaseline(record string) string {
	key, err := recreateKey()
	if err != nil {
		return ""
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(record))
	return record + ":" + hex.EncodeToString(mac.Sum(nil))
}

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
	if !ok || owned == "" {
		return ""
	}
	return signRecreateBaseline(strings.Join([]string{recreateBaselineVersion, recreateBaselineScope(child.GetUID(), child.GetAPIVersion(), parent, manager),
		fingerprint(desired), owned}, ":"))
}

// recreateKeepReason returns the reason to keep the child after a different
// or invalid dry run. An empty string means the controller must check creation.
func recreateKeepReason(child, parent *unstructured.Unstructured, manager string, desired []byte, invalid, desiredUnchanged bool) string {
	fallback := ""
	if invalid && desiredUnchanged {
		fallback = "desiredUnchanged"
	}
	value := child.GetAnnotations()[recreateBaselineAnnotation]
	marker := strings.SplitN(value, ":", 5)
	if len(marker) != 5 || marker[0] != recreateBaselineVersion || marker[1] != recreateBaselineScope(child.GetUID(), child.GetAPIVersion(), parent, manager) ||
		len(marker[2]) != recreateDigestSize || len(marker[3]) != recreateDigestSize ||
		len(marker[4]) != recreateDigestSize {
		return fallback
	}
	record := strings.Join(marker[:4], ":")
	if !hmac.Equal([]byte(value), []byte(signRecreateBaseline(record))) || marker[2] != fingerprint(desired) {
		return ""
	}
	owned, ok := recreateOwnedProjection(child, manager)
	if !ok {
		return fallback
	}
	if owned == marker[3] {
		return "baselineMatch"
	}
	return ""
}

// writeRecreateBaseline retries resource version conflicts for the same UID.
func writeRecreateBaseline(ctx context.Context, client *dynamicclientset.ResourceClient, name string, uid, parentUID types.UID, live *unstructured.Unstructured, manager string, pending *pendingRecreateBaseline) (*unstructured.Unstructured, error) {
	var updated *unstructured.Unstructured
	write := func() error {
		baseline := pending.fingerprint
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
		changes := &unstructured.Unstructured{}
		changes.SetUID(live.GetUID())
		changes.SetResourceVersion(live.GetResourceVersion())
		changes.SetAnnotations(map[string]string{recreateBaselineAnnotation: baseline})
		patch, err := json.Marshal(changes.Object)
		if err != nil {
			return err
		}
		result, err := client.Patch(ctx, name, types.MergePatchType, patch, metav1.PatchOptions{
			FieldManager: "metacontroller-recreate-baseline",
		})
		if apierrors.IsConflict(err) {
			live = nil
		}
		if err == nil {
			if result.GetAnnotations()[recreateBaselineAnnotation] != baseline {
				return errors.New("API server did not store the server-side apply recreation baseline")
			}
			updated = result
		}
		return err
	}
	err := retry.RetryOnConflict(retry.DefaultRetry, write)
	if err != nil || updated == nil || updated == live || pending.corrected {
		return updated, err
	}

	// Admission can change an owned field when we add the annotation.
	// Correct the hash once. Keep any change that preceded the patch visible.
	marker := strings.SplitN(pending.fingerprint, ":", 5)
	if len(marker) != 5 {
		return updated, errors.New("invalid pending recreation baseline")
	}
	after, ok := recreateOwnedProjection(updated, manager)
	if !ok || after == "" || marker[3] == after {
		return updated, nil
	}
	before, ok := recreateOwnedProjection(live, manager)
	if !ok || before == "" || marker[3] != before {
		return updated, nil
	}
	marker[3] = after
	pending.fingerprint = signRecreateBaseline(strings.Join(marker[:4], ":"))
	pending.corrected = true
	live, updated = updated, nil
	err = retry.RetryOnConflict(retry.DefaultRetry, write)
	return updated, err
}

// pendingRecreateBaseline keeps the same fingerprint across retries.
type pendingRecreateBaseline struct {
	fingerprint string
	corrected   bool
	retries     int
}

func (h *ServerSideApply) persistNewRecreateBaseline(ctx context.Context, parent, created *unstructured.Unstructured, key, baseline string) error {
	if baseline == "" {
		return nil
	}
	client := h.client.Namespace(created.GetNamespace())
	pending := &pendingRecreateBaseline{fingerprint: baseline, retries: 3}
	_, err := writeRecreateBaseline(ctx, client, created.GetName(), created.GetUID(), parent.GetUID(), created, h.ssaOptions.FieldManager, pending)
	if err == nil {
		return nil
	}
	entry, ok := lastUpdatedCache.Load(key)
	if ok && entry.uid == created.GetUID() && entry.resourceversion == created.GetResourceVersion() && retryableBaselineError(err) {
		next := *entry
		next.pendingBaseline = pending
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
	if !strings.HasPrefix(pending.fingerprint, recreateBaselineVersion+":"+scope+":") {
		return false, nil
	}

	client := h.client.Namespace(op.desired.GetNamespace())
	updated, err := writeRecreateBaseline(ctx, client, op.desired.GetName(), entry.uid, op.parent.GetUID(), nil, h.ssaOptions.FieldManager, &pending)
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
