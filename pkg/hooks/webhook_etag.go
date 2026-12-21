/*
 *
 * Copyright 2022. Metacontroller authors.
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

package hooks

import (
	"fmt"
	"metacontroller/pkg/cache"
	"metacontroller/pkg/controller/common/api"
	"metacontroller/pkg/logging"
	"net/http"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
)

type webhookExecutorEtag struct {
	etagCache *cache.Cache[eTagKey, *eTagEntry]
}

type eTagEntry struct {
	Etag     string
	Response []byte
}

// eTagKey identifies the object that a hook call is for. The API group and the
// UID make sure that two different objects do not share one cache entry.
// The revisions of one CompositeController parent share one key. This is
// safe, because adjustResponse uses only the entry that gave the ETag in the
// request.
type eTagKey struct {
	group, kind, namespace, name string
	uid                          types.UID
}

// String returns the key as readable text for the logs.
func (k eTagKey) String() string {
	return fmt.Sprintf("%s/%s %s/%s uid=%s", k.group, k.kind, k.namespace, k.name, k.uid)
}

func (w *webhookExecutorEtag) getKeyFromObject(obj *unstructured.Unstructured) eTagKey {
	return eTagKey{
		group:     obj.GroupVersionKind().Group,
		kind:      obj.GetKind(),
		namespace: obj.GetNamespace(),
		name:      obj.GetName(),
		uid:       obj.GetUID(),
	}
}

// enrichHeaders sets the If-None-Match header from the cache entry. It returns
// that entry. Give the entry to adjustResponse, because a different hook call
// can replace the cache entry before the response comes back.
func (w *webhookExecutorEtag) enrichHeaders(request *http.Request, webhookRequest api.WebhookRequest) *eTagEntry {
	cacheKey := w.getKeyFromObject(webhookRequest.GetRootObject())
	cacheEntry, cacheEntryExists := w.etagCache.Get(cacheKey)
	if !cacheEntryExists {
		return nil
	}
	request.Header.Set(headerIfNoneMatch, cacheEntry.Etag)
	if logging.Logger.V(6).Enabled() {
		logging.Logger.V(6).Info("enriching headers with 'If-None-Match'", "cacheKey", cacheKey, "eTag", cacheEntry.Etag)
	}
	return cacheEntry
}

// adjustResponse returns the body of sentEntry when the webhook replies with
// 304 or 412. sentEntry is the entry that enrichHeaders returned. Do not read
// the cache again here: the cache can contain a different entry now.
func (w *webhookExecutorEtag) adjustResponse(
	request *http.Request,
	webhookRequest api.WebhookRequest,
	sentEntry *eTagEntry,
	responseBody []byte,
	response *http.Response) ([]byte, error) {
	cacheKey := w.getKeyFromObject(webhookRequest.GetRootObject())
	if request.Header.Get(headerIfNoneMatch) != "" && (response.StatusCode == http.StatusNotModified || response.StatusCode == http.StatusPreconditionFailed) {
		if sentEntry == nil {
			return nil, fmt.Errorf("cannot find cached response for cache key: %s", cacheKey)
		}
		logging.Logger.Info("using cached body for the sent ETag", "cacheKey", cacheKey, "eTag", sentEntry.Etag)
		return sentEntry.Response, nil
	}
	eTag := response.Header.Get(headerETag)
	if eTag != "" {
		w.etagCache.Set(cacheKey, &eTagEntry{Response: responseBody, Etag: eTag})
		logging.Logger.Info("updating cache entry", "cacheKey", cacheKey)
	}
	return responseBody, nil
}

func (w *webhookExecutorEtag) isStatusSupported(request *http.Request, response *http.Response) bool {
	switch response.StatusCode {
	case http.StatusOK:
		return true
	case http.StatusNotModified, http.StatusPreconditionFailed: // we only accept 304 and 412 when "If-None-Match" header were set
		return request.Header.Get(headerIfNoneMatch) != ""
	default:
		return false
	}
}
