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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	testutils "metacontroller/pkg/internal/testutils/common"
	testclientset "metacontroller/pkg/internal/testutils/dynamic/clientset"
	testdiscovery "metacontroller/pkg/internal/testutils/dynamic/discovery"
	"metacontroller/pkg/logging"

	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
)

type recreateTestTransport func(*http.Request) (*http.Response, error)

func (f recreateTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func recreateResponse(t *testing.T, status int, obj any) (*http.Response, error) {
	t.Helper()
	data, err := json.Marshal(obj)
	require.NoError(t, err)
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(data)),
	}, nil
}

func recreateTestHTTPClient(t *testing.T, transport recreateTestTransport) *dynamicclientset.ResourceClient {
	t.Helper()
	logging.InitLogging(&zap.Options{})
	resources := testdiscovery.NewFakeResourceMap(testclientset.NewFakeClientsetWithResources(testutils.NewDefaultAPIResourceList()))
	clients, err := dynamicclientset.New(&rest.Config{Host: "https://api.example.test", Transport: transport}, resources)
	require.NoError(t, err)
	client, err := clients.Kind(testutils.TestAPIVersion, testutils.TestKind)
	require.NoError(t, err)
	return client
}

func recreateWebhookChild(t *testing.T, parent *unstructured.Unstructured, name string) (desired, admitted *unstructured.Unstructured) {
	t.Helper()
	desired = newDesiredChild(name, "value")
	main := map[string]any{"name": "main", "image": "desired", "command": []any{"sleep", "10"}}
	require.NoError(t, unstructured.SetNestedSlice(desired.Object, []any{main}, "spec", "containers"))
	require.NoError(t, unstructured.SetNestedField(desired.Object, int64(100), "spec", "activeDeadlineSeconds"))
	admitted = newObservedChild(parent, desired, 1)
	main["image"] = "admitted"
	main["command"] = []any{"sleep", "20"}
	sidecar := map[string]any{"name": "sidecar", "image": "unowned"}
	require.NoError(t, unstructured.SetNestedSlice(admitted.Object, []any{main, sidecar}, "spec", "containers"))
	withOwnedFields(admitted, `{"f:spec":{"f:containers":{"k:{\"name\":\"main\"}":{".":{},"f:name":{},"f:image":{},"f:command":{}}},"f:activeDeadlineSeconds":{}}}`)
	fields := admitted.GetManagedFields()
	fields[0].APIVersion = admitted.GetAPIVersion()
	admitted.SetManagedFields(fields)
	return desired, admitted
}

func TestRecreateDecision_whenKeepingChild_logsDryRunResultAndReason(t *testing.T) {
	for _, test := range []struct {
		result string
		reason string
	}{
		{"different", "baselineMatch"},
		{"invalid", "baselineMatch"},
		{"invalid", "desiredUnchanged"},
	} {
		t.Run(test.result+"/"+test.reason, func(t *testing.T) {
			f := newSSATestFixture(t)
			parent := newTestParent()
			desired, live := recreateWebhookChild(t, parent, "log-reason")
			addControllerRef(parent, desired)
			_, data, _, err := ssaApplyData(desired)
			require.NoError(t, err)
			if test.reason == "baselineMatch" {
				marker := recreateBaseline(live, parent, ssaTestOptions.FieldManager, data)
				require.NotEmpty(t, marker)
				live.SetAnnotations(map[string]string{recreateBaselineAnnotation: marker})
			}
			f.patchResult = func() (*unstructured.Unstructured, error) {
				if test.result == "invalid" {
					return nil, newInvalid(live.GetName(), "private-value")
				}
				changed := live.DeepCopy()
				changed.SetLabels(map[string]string{"change": "private-value"})
				return changed, nil
			}
			logger, messages := recordLogs(0)
			previous := logging.Logger
			logging.Logger = logger
			t.Cleanup(func() { logging.Logger = previous })
			h := &ServerSideApply{baseApply: &baseApply{client: f.client}, ssaOptions: ssaTestOptions}
			op := &ApplyOperation{parent: parent, observed: live, desired: desired}

			decision, err := h.recreateDecision(context.Background(), op, data, true)

			require.NoError(t, err)
			require.Equal(t, ssaRecreateKeep, decision)
			require.Len(t, *messages, 1)
			require.Contains(t, (*messages)[0], `"dryRunResult"="`+test.result+`"`)
			require.Contains(t, (*messages)[0], `"reason"="`+test.reason+`"`)
			require.NotContains(t, (*messages)[0], "private-value")
		})
	}
}

func TestRecreateBaseline_whenCreationIsConfirmed_usesAdmittedValuesAfterCacheMiss(t *testing.T) {
	for _, test := range []struct {
		name          string
		dryRunErr     bool
		mutateOnWrite bool
	}{
		{name: "mutable"},
		{name: "update", mutateOnWrite: true},
		{name: "immutable", dryRunErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := newTestParent()
			desired, live := recreateWebhookChild(t, parent, "baseline-"+test.name)
			wantWrites := 1
			if test.mutateOnWrite {
				wantWrites++
			}
			var dryRuns, createDryRuns, deletes, writes int
			client := recreateTestHTTPClient(t, func(req *http.Request) (*http.Response, error) {
				switch req.Method {
				case http.MethodPatch:
					if req.Header.Get("Content-Type") == string(types.MergePatchType) {
						writes++
						body := &unstructured.Unstructured{}
						require.NoError(t, json.NewDecoder(req.Body).Decode(&body.Object))
						require.Len(t, body.Object["metadata"], 3)
						require.Equal(t, live.GetUID(), body.GetUID())
						require.Equal(t, live.GetResourceVersion(), body.GetResourceVersion())
						require.NotEmpty(t, body.GetAnnotations()[recreateBaselineAnnotation])
						if test.mutateOnWrite && writes == 1 {
							require.NoError(t, unstructured.SetNestedField(live.Object, int64(90), "spec", "activeDeadlineSeconds"))
							live.SetResourceVersion("10")
						}
						live.SetAnnotations(body.GetAnnotations())
						return recreateResponse(t, http.StatusOK, live)
					}
					body := &unstructured.Unstructured{}
					require.NoError(t, json.NewDecoder(req.Body).Decode(&body.Object))
					require.NotContains(t, body.GetAnnotations(), recreateBaselineAnnotation)
					require.Equal(t, metav1.DryRunAll, req.URL.Query().Get("dryRun"))
					dryRuns++
					if test.dryRunErr {
						return recreateResponse(t, http.StatusUnprocessableEntity, newInvalid(live.GetName(), "immutable").(apierrors.APIStatus).Status())
					}
					changed := live.DeepCopy()
					containers, _, err := unstructured.NestedSlice(changed.Object, "spec", "containers")
					require.NoError(t, err)
					containers[0].(map[string]any)["image"] = "desired"
					require.NoError(t, unstructured.SetNestedSlice(changed.Object, containers, "spec", "containers"))
					return recreateResponse(t, http.StatusOK, changed)
				case http.MethodPost:
					if req.URL.Query().Get("dryRun") == "" {
						require.Zero(t, writes)
						return recreateResponse(t, http.StatusCreated, live)
					}
					createDryRuns++
					require.Equal(t, metav1.DryRunAll, req.URL.Query().Get("dryRun"))
					return recreateResponse(t, http.StatusConflict, newAlreadyExists(live.GetName()).(apierrors.APIStatus).Status())
				case http.MethodDelete:
					deletes++
					options := metav1.DeleteOptions{}
					require.NoError(t, json.NewDecoder(req.Body).Decode(&options))
					require.NotNil(t, options.Preconditions)
					require.Equal(t, live.GetUID(), *options.Preconditions.UID)
					require.Equal(t, live.GetResourceVersion(), *options.Preconditions.ResourceVersion)
					return recreateResponse(t, http.StatusOK, &metav1.Status{Status: metav1.StatusSuccess})
				default:
					t.Fatalf("unexpected request %s", req.Method)
					return nil, nil
				}
			})
			cleanupCacheEntry(t, client, desired)
			f := &ssaTestFixture{client: client}
			desired.SetAnnotations(map[string]string{recreateBaselineAnnotation: "from-hook"})
			require.NoError(t, applyRecreate(t, f, parent, nil, desired))
			require.Equal(t, wantWrites, writes)

			live.SetGeneration(2)
			live.SetResourceVersion("11")
			containers, _, err := unstructured.NestedSlice(live.Object, "spec", "containers")
			require.NoError(t, err)
			containers[1].(map[string]any)["image"] = "external-sidecar"
			require.NoError(t, unstructured.SetNestedSlice(live.Object, containers, "spec", "containers"))
			live.SetLabels(map[string]string{"unowned": "changed"})
			live.Object["status"] = map[string]any{"phase": "Running"}
			lastUpdatedCache.Delete(lastUpdateCacheKey(client, desired))
			upToDate, err := ChildIsUpToDate(context.Background(), client, ssaTestOptions, v1alpha1.ChildUpdateRollingRecreate, parent, live, desired, true)
			require.NoError(t, err)
			require.True(t, upToDate)
			require.NoError(t, applyRecreate(t, f, parent, live.DeepCopy(), desired.DeepCopy()))
			require.Equal(t, 2, dryRuns)
			require.Zero(t, createDryRuns)
			require.Zero(t, deletes)

			t.Run("external change", func(t *testing.T) {
				require.NoError(t, unstructured.SetNestedField(live.Object, int64(50), "spec", "activeDeadlineSeconds"))
				live.SetResourceVersion("12")
				live.SetGeneration(3)
				upToDate, err := ChildIsUpToDate(context.Background(), client, ssaTestOptions, v1alpha1.ChildUpdateRollingRecreate, parent, live, desired, true)
				if test.dryRunErr {
					require.True(t, apierrors.IsInvalid(err))
				} else {
					require.NoError(t, err)
				}
				require.False(t, upToDate)
				require.NoError(t, applyRecreate(t, f, parent, live.DeepCopy(), desired.DeepCopy()))
				require.Equal(t, 1, createDryRuns)
				require.Equal(t, 1, deletes)
				require.Equal(t, wantWrites, writes)
			})

			t.Run("changed desired", func(t *testing.T) {
				require.NoError(t, unstructured.SetNestedField(live.Object, int64(100), "spec", "activeDeadlineSeconds"))
				live.SetResourceVersion("13")
				live.SetGeneration(4)
				revised := desired.DeepCopy()
				require.NoError(t, unstructured.SetNestedField(revised.Object, "revised", "spec", "key"))
				require.NoError(t, applyRecreate(t, f, parent, live.DeepCopy(), revised))
				require.Equal(t, 2, createDryRuns)
				require.Equal(t, 2, deletes)
				require.Equal(t, wantWrites, writes)
			})
		})
	}
}

func TestRecreateBaseline_whenChildAlreadyExists_doesNotStoreBaseline(t *testing.T) {
	parent := newTestParent()
	desired, _ := recreateWebhookChild(t, parent, "baseline-existing")
	requests := 0
	client := recreateTestHTTPClient(t, func(req *http.Request) (*http.Response, error) {
		requests++
		require.Equal(t, http.MethodPost, req.Method)
		return recreateResponse(t, http.StatusConflict, newAlreadyExists(desired.GetName()).(apierrors.APIStatus).Status())
	})
	cleanupCacheEntry(t, client, desired)

	require.NoError(t, applyRecreate(t, &ssaTestFixture{client: client}, parent, nil, desired))

	require.Equal(t, 1, requests)
}

func TestRecreateBaseline_whenAnnotationWriteConflicts_preservesOriginalBaseline(t *testing.T) {
	parent := newTestParent()
	desired, created := recreateWebhookChild(t, parent, "baseline-conflict")
	live := created.DeepCopy()
	live.SetResourceVersion("11")
	require.NoError(t, unstructured.SetNestedField(live.Object, int64(50), "spec", "activeDeadlineSeconds"))
	var writes int
	var baseline string
	client := recreateTestHTTPClient(t, func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodGet {
			require.Equal(t, 1, writes)
			return recreateResponse(t, http.StatusOK, live)
		}
		switch req.Method {
		case http.MethodPost:
			require.Zero(t, writes)
			return recreateResponse(t, http.StatusCreated, created)
		case http.MethodPatch:
			require.Equal(t, string(types.MergePatchType), req.Header.Get("Content-Type"))
			writes++
			body := &unstructured.Unstructured{}
			require.NoError(t, json.NewDecoder(req.Body).Decode(&body.Object))
			require.Equal(t, created.GetUID(), body.GetUID())
			if writes == 1 {
				require.Equal(t, created.GetResourceVersion(), body.GetResourceVersion())
				baseline = body.GetAnnotations()[recreateBaselineAnnotation]
				require.NotEmpty(t, baseline)
				conflict := apierrors.NewConflict(schema.GroupResource{Group: testutils.TestGroup, Resource: testutils.TestResource}, live.GetName(), errors.New("resource version changed"))
				return recreateResponse(t, http.StatusConflict, conflict.ErrStatus)
			}
			require.Equal(t, live.GetResourceVersion(), body.GetResourceVersion())
			require.Equal(t, baseline, body.GetAnnotations()[recreateBaselineAnnotation])
			live.SetAnnotations(body.GetAnnotations())
			return recreateResponse(t, http.StatusOK, live)
		default:
			t.Fatal("unexpected patch type")
			return nil, nil
		}
	})
	cleanupCacheEntry(t, client, desired)

	require.NoError(t, applyRecreate(t, &ssaTestFixture{client: client}, parent, nil, desired))

	require.Equal(t, 2, writes)
	addControllerRef(parent, desired)
	_, data, _, err := ssaApplyData(desired)
	require.NoError(t, err)
	require.Empty(t, recreateKeepReason(live, parent, ssaTestOptions.FieldManager, data, true, true))
}

func TestLoadRecreateKey_whenConfigured_requiresAtLeast32Bytes(t *testing.T) {
	t.Setenv(recreateKeyEnv, "short")
	_, err := loadRecreateKey()
	require.ErrorContains(t, err, recreateKeyEnv)

	value := strings.Repeat("a", 32)
	t.Setenv(recreateKeyEnv, value)
	key, err := loadRecreateKey()
	require.NoError(t, err)
	require.Equal(t, []byte(value), key)
}

func TestRecreateBaseline_whenChildWriterChangesOwnedHash_requiresReplacement(t *testing.T) {
	parent := newTestParent()
	desired, live := recreateWebhookChild(t, parent, "baseline-writer")
	addControllerRef(parent, desired)
	_, data, _, err := ssaApplyData(desired)
	require.NoError(t, err)
	manager := ssaTestOptions.FieldManager
	marker := strings.Split(recreateBaseline(live, parent, manager, data), ":")
	require.NoError(t, unstructured.SetNestedField(live.Object, int64(50), "spec", "activeDeadlineSeconds"))
	owned, ok := recreateOwnedProjection(live, manager)
	require.True(t, ok)
	require.NotEqual(t, marker[3], owned)
	marker[3] = owned
	live.SetAnnotations(map[string]string{recreateBaselineAnnotation: strings.Join(marker, ":")})

	require.Empty(t, recreateKeepReason(live, parent, manager, data, false, true))
	require.Empty(t, recreateKeepReason(live, parent, manager, data, true, true))
}

func TestRecreateBaseline_whenAnnotationIsUnusable_usesLegacyInvalidFallback(t *testing.T) {
	parent := newTestParent()
	desired, live := recreateWebhookChild(t, parent, "baseline-legacy")
	addControllerRef(parent, desired)
	_, data, _, err := ssaApplyData(desired)
	require.NoError(t, err)
	baseline := recreateBaseline(live, parent, ssaTestOptions.FieldManager, data)
	require.NotEmpty(t, baseline)
	for _, marker := range []string{"", "unsupported", "v1" + baseline[2:] + ":", baseline + "invalid"} {
		live.SetAnnotations(map[string]string{recreateBaselineAnnotation: marker})
		require.Equal(t, "desiredUnchanged", recreateKeepReason(live, parent, ssaTestOptions.FieldManager, data, true, true))
		require.Empty(t, recreateKeepReason(live, parent, ssaTestOptions.FieldManager, data, true, false))
		require.Empty(t, recreateKeepReason(live, parent, ssaTestOptions.FieldManager, data, false, true))
	}

	replacement := live.DeepCopy()
	replacement.SetUID("different-child")
	replacement.SetAnnotations(map[string]string{recreateBaselineAnnotation: baseline})
	require.Empty(t, recreateKeepReason(replacement, parent, ssaTestOptions.FieldManager, data, false, false))
	require.Equal(t, "desiredUnchanged", recreateKeepReason(replacement, parent, ssaTestOptions.FieldManager, data, true, true))
}

func TestRecreateBaseline_whenChildHasManyCollections_detectsDrift(t *testing.T) {
	parent := newTestParent()
	desired, child := recreateWebhookChild(t, parent, "many-collections")
	fields := managedFieldTree{}
	for i := range 65 {
		name := "list" + strconv.Itoa(i)
		fields["f:"+name] = managedFieldTree{}
		require.NoError(t, unstructured.SetNestedSlice(child.Object, []any{"original"}, "spec", name))
	}
	fieldSet, err := json.Marshal(managedFieldTree{"f:spec": fields})
	require.NoError(t, err)
	entries := child.GetManagedFields()
	entries[0].FieldsV1 = metav1.NewFieldsV1(string(fieldSet))
	child.SetManagedFields(entries)
	addControllerRef(parent, desired)
	_, data, _, err := ssaApplyData(desired)
	require.NoError(t, err)
	marker := recreateBaseline(child, parent, ssaTestOptions.FieldManager, data)
	require.NotEmpty(t, marker)
	child.SetAnnotations(map[string]string{recreateBaselineAnnotation: marker})
	require.Equal(t, "baselineMatch", recreateKeepReason(child, parent, ssaTestOptions.FieldManager, data, false, false))
	require.NoError(t, unstructured.SetNestedSlice(child.Object, []any{"changed"}, "spec", "list64"))
	require.Empty(t, recreateKeepReason(child, parent, ssaTestOptions.FieldManager, data, false, false))
}

func TestRecreateOwnedProjection_whenOtherManagerAddsGranularFields_ignoresTheirValues(t *testing.T) {
	parent := newTestParent()
	_, created := recreateWebhookChild(t, parent, "baseline-granular")
	require.NoError(t, unstructured.SetNestedMap(created.Object, map[string]any{"admitted": "unchanged"}, "spec", "options"))
	require.NoError(t, unstructured.SetNestedSlice(created.Object, []any{"admitted"}, "spec", "flags"))
	require.NoError(t, unstructured.SetNestedSlice(created.Object, []any{}, "spec", "atomic"))
	require.NoError(t, unstructured.SetNestedSlice(created.Object, []any{map[string]any{"name": "admitted", "value": "original"}}, "spec", "entries"))
	entries := created.GetManagedFields()
	entries[0].FieldsV1 = metav1.NewFieldsV1(`{"f:spec":{"f:options":{},"f:flags":{},"f:atomic":{},"f:entries":{}}}`)
	created.SetManagedFields(entries)
	before, ok := recreateOwnedProjection(created, ssaTestOptions.FieldManager)
	require.True(t, ok)
	require.NotEmpty(t, before)

	live := created.DeepCopy()
	require.NoError(t, unstructured.SetNestedMap(live.Object, map[string]any{"admitted": "unchanged", "external": "value"}, "spec", "options"))
	require.NoError(t, unstructured.SetNestedSlice(live.Object, []any{"admitted", "external"}, "spec", "flags"))
	require.NoError(t, unstructured.SetNestedSlice(live.Object, []any{
		map[string]any{"name": "admitted", "value": "original", "external": true},
		map[string]any{"name": "external", "value": "external"},
	}, "spec", "entries"))
	live.SetManagedFields(append(entries, metav1.ManagedFieldsEntry{
		Manager: "other", Operation: metav1.ManagedFieldsOperationUpdate, APIVersion: live.GetAPIVersion(),
		FieldsV1: metav1.NewFieldsV1(`{"f:spec":{"f:options":{"f:external":{}},"f:flags":{"v:\"external\"":{}},"f:entries":{"k:{\"name\":\"admitted\"}":{"f:external":{}},"k:{\"name\":\"external\"}":{".":{},"f:name":{},"f:value":{}}}}}`),
	}))
	after, ok := recreateOwnedProjection(live, ssaTestOptions.FieldManager)
	require.True(t, ok)
	require.Equal(t, before, after)

	crossVersion := live.DeepCopy()
	otherEntries := crossVersion.GetManagedFields()
	otherEntries[1].APIVersion = testutils.TestGroup + "/v1beta1"
	crossVersion.SetManagedFields(otherEntries)
	after, ok = recreateOwnedProjection(crossVersion, ssaTestOptions.FieldManager)
	require.True(t, ok)
	require.NotEqual(t, before, after)

	drifted := live.DeepCopy()
	require.NoError(t, unstructured.SetNestedField(drifted.Object, "changed", "spec", "options", "admitted"))
	after, ok = recreateOwnedProjection(drifted, ssaTestOptions.FieldManager)
	require.True(t, ok)
	require.NotEqual(t, before, after)

	drifted = live.DeepCopy()
	require.NoError(t, unstructured.SetNestedSlice(drifted.Object, []any{"replacement", "external"}, "spec", "flags"))
	after, ok = recreateOwnedProjection(drifted, ssaTestOptions.FieldManager)
	require.True(t, ok)
	require.NotEqual(t, before, after)

	require.NoError(t, unstructured.SetNestedSlice(live.Object, []any{"external"}, "spec", "atomic"))
	after, ok = recreateOwnedProjection(live, ssaTestOptions.FieldManager)
	require.True(t, ok)
	require.NotEqual(t, before, after)
}

func TestRecreateBaseline_whenAnnotationWriteTemporarilyFails_retriesWithCreationFingerprint(t *testing.T) {
	parent := newTestParent()
	desired, created := recreateWebhookChild(t, parent, "baseline-retry")
	live := created.DeepCopy()
	live.SetResourceVersion("11")
	live.SetGeneration(2)
	require.NoError(t, unstructured.SetNestedField(live.Object, int64(50), "spec", "activeDeadlineSeconds"))
	var writes, creates, deletes int
	var baseline string
	client := recreateTestHTTPClient(t, func(req *http.Request) (*http.Response, error) {
		switch req.Method {
		case http.MethodGet:
			require.Equal(t, 1, writes)
			return recreateResponse(t, http.StatusOK, live)
		case http.MethodDelete:
			deletes++
			return recreateResponse(t, http.StatusOK, &metav1.Status{Status: metav1.StatusSuccess})
		case http.MethodPost:
			if req.URL.Query().Get("dryRun") == "" {
				creates++
				require.Equal(t, 1, creates)
				return recreateResponse(t, http.StatusCreated, created)
			}
			require.Equal(t, metav1.DryRunAll, req.URL.Query().Get("dryRun"))
			return recreateResponse(t, http.StatusConflict, newAlreadyExists(live.GetName()).(apierrors.APIStatus).Status())
		case http.MethodPatch:
			if req.Header.Get("Content-Type") == string(types.ApplyPatchType) {
				require.Equal(t, metav1.DryRunAll, req.URL.Query().Get("dryRun"))
				return recreateResponse(t, http.StatusUnprocessableEntity, newInvalid(live.GetName(), "immutable").(apierrors.APIStatus).Status())
			}
			require.Equal(t, string(types.MergePatchType), req.Header.Get("Content-Type"))
			writes++
			body := &unstructured.Unstructured{}
			require.NoError(t, json.NewDecoder(req.Body).Decode(&body.Object))
			require.Equal(t, created.GetUID(), body.GetUID())
			if writes == 1 {
				baseline = body.GetAnnotations()[recreateBaselineAnnotation]
				require.NotEmpty(t, baseline)
				return recreateResponse(t, http.StatusServiceUnavailable, apierrors.NewServiceUnavailable("retry later").ErrStatus)
			}
			require.Equal(t, live.GetResourceVersion(), body.GetResourceVersion())
			require.Equal(t, baseline, body.GetAnnotations()[recreateBaselineAnnotation])
			live.SetAnnotations(body.GetAnnotations())
			return recreateResponse(t, http.StatusOK, live)
		default:
			t.Fatalf("unexpected request %s", req.Method)
			return nil, nil
		}
	})
	cleanupCacheEntry(t, client, desired)
	f := &ssaTestFixture{client: client}

	err := applyRecreate(t, f, parent, nil, desired.DeepCopy())
	require.True(t, apierrors.IsServiceUnavailable(err), "%v", err)

	// A retry can start before the informer has observed the child.
	require.NoError(t, applyRecreate(t, f, parent, nil, desired.DeepCopy()))
	require.Equal(t, 2, writes)
	require.Equal(t, 1, creates)
	require.Zero(t, deletes)

	require.NoError(t, applyRecreate(t, f, parent, live.DeepCopy(), desired.DeepCopy()))
	require.Equal(t, 1, deletes)
}

func TestWriteRecreateBaseline_whenOtherParentOwnsChild_skipsAnnotation(t *testing.T) {
	parent := newTestParent()
	_, live := recreateWebhookChild(t, parent, "baseline-other-owner")
	otherParent := parent.DeepCopy()
	otherParent.SetUID("other-parent")
	live.SetOwnerReferences([]metav1.OwnerReference{*MakeControllerRef(otherParent)})
	client := recreateTestHTTPClient(t, func(req *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodGet, req.Method)
		return recreateResponse(t, http.StatusOK, live)
	})

	updated, err := writeRecreateBaseline(context.Background(), client.Namespace(live.GetNamespace()),
		live.GetName(), live.GetUID(), parent.GetUID(), nil, ssaTestOptions.FieldManager, &pendingRecreateBaseline{fingerprint: "baseline"})

	require.NoError(t, err)
	require.Nil(t, updated)
}

func TestRecreateBaseline_whenChildDisappearsBeforeRetry_createsReplacement(t *testing.T) {
	parent := newTestParent()
	desired, created := recreateWebhookChild(t, parent, "baseline-retry-gone")
	replacement := created.DeepCopy()
	replacement.SetUID("replacement")
	replacement.SetResourceVersion("20")
	var creates, writes int
	client := recreateTestHTTPClient(t, func(req *http.Request) (*http.Response, error) {
		switch {
		case req.Method == http.MethodGet:
			require.Equal(t, 1, creates)
			missing := apierrors.NewNotFound(schema.GroupResource{Group: testutils.TestGroup, Resource: testutils.TestResource}, created.GetName())
			return recreateResponse(t, http.StatusNotFound, missing.ErrStatus)
		case req.Method == http.MethodPost:
			creates++
			if creates == 1 {
				return recreateResponse(t, http.StatusCreated, created)
			}
			return recreateResponse(t, http.StatusCreated, replacement)
		case req.Method == http.MethodPatch && req.Header.Get("Content-Type") == string(types.MergePatchType):
			writes++
			if writes == 1 {
				return recreateResponse(t, http.StatusServiceUnavailable, apierrors.NewServiceUnavailable("retry later").ErrStatus)
			}
			body := &unstructured.Unstructured{}
			require.NoError(t, json.NewDecoder(req.Body).Decode(&body.Object))
			require.Equal(t, replacement.GetUID(), body.GetUID())
			require.Equal(t, replacement.GetResourceVersion(), body.GetResourceVersion())
			replacement.SetAnnotations(body.GetAnnotations())
			return recreateResponse(t, http.StatusOK, replacement)
		default:
			t.Fatalf("unexpected request %s", req.Method)
			return nil, nil
		}
	})
	cleanupCacheEntry(t, client, desired)
	f := &ssaTestFixture{client: client}
	err := applyRecreate(t, f, parent, nil, desired.DeepCopy())
	require.True(t, apierrors.IsServiceUnavailable(err), "%v", err)

	require.NoError(t, applyRecreate(t, f, parent, nil, desired.DeepCopy()))

	require.Equal(t, 2, creates)
	require.Equal(t, 2, writes)
	require.NotEmpty(t, replacement.GetAnnotations()[recreateBaselineAnnotation])
}
