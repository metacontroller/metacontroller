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
	"bytes"
	"context"
	"fmt"
	"io"
	"metacontroller/pkg/cache"
	compositev1 "metacontroller/pkg/controller/composite/api/v1"
	"metacontroller/pkg/logging"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/json"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
)

const testETag = "000-000-000-001" //nolint:gosec

type MockResponse struct {
	resp *http.Response
	err  error
}

type CallResult struct {
	res compositev1.CompositeHookResponse
	err error
}

type TestStep struct {
	httpResponse    *MockResponse
	expectedHeaders map[string]string
	hookResult      *CallResult
}

type TestSteps []TestStep

type httpClientMock struct {
	doResponses     []*MockResponse
	expectedHeaders []map[string]string
	doIdx           int
}

func (m *httpClientMock) Do(req *http.Request) (*http.Response, error) {
	if m.doIdx < len(m.doResponses) {
		m.doIdx++
	}

	if m.expectedHeaders != nil && m.expectedHeaders[m.doIdx-1] != nil {
		for name, expectedValue := range m.expectedHeaders[m.doIdx-1] {
			if expectedValue == "*" {
				if req.Header.Values(name) == nil {
					panic("expected header is missing")
				}
			} else {
				headerValue := req.Header.Get(name)
				if headerValue != expectedValue {
					panic(fmt.Sprintf("expected header %s has value %s while expected to be %s", name, headerValue, expectedValue))
				}
			}
		}
	}

	data := m.doResponses[m.doIdx-1]
	return data.resp, data.err
}

func httpResponse304NotModified() *MockResponse {
	return &MockResponse{
		&http.Response{
			Status:     "304 Not modified",
			StatusCode: 304,
			Header:     map[string][]string{},
			Body:       io.NopCloser(bytes.NewBufferString("")),
		},
		nil,
	}
}

func httpResponse412NotModified() *MockResponse {
	return &MockResponse{
		&http.Response{
			Status:     "412 Precondition Failed",
			StatusCode: 412,
			Header:     map[string][]string{},
			Body:       io.NopCloser(bytes.NewBufferString("")),
		},
		nil,
	}
}

func httpResponse200(body string, etag string) *MockResponse {
	t := http.Response{
		Status:     "200 OK",
		StatusCode: 200,
		Header:     map[string][]string{},
		Body:       io.NopCloser(bytes.NewBufferString(body)),
	}

	switch etag {
	case "":
		break
	default:
		t.Header.Set("Etag", etag)
	}

	return &MockResponse{
		&t,
		nil,
	}
}

func hookResultFromJson(body string) *CallResult {
	var res compositev1.CompositeHookResponse
	err := json.Unmarshal([]byte(body), &res)
	if err != nil {
		panic("unmarshal failed")
	}
	return &CallResult{
		res: res,
		err: err,
	}
}

func TestHookETag(t *testing.T) {
	body1 := `
		{
		  "resyncAfterSeconds": 30,
		  "children": [
			{
			  "apiVersion": "apps/metav1",
			  "kind": "Deployment",
			  "metadata": {"name": "res-name"},
			  "spec": {"key": "val"}
			},
			{
			  "apiVersion": "apps/metav1",
			  "kind": "Deployment",
			  "metadata": {"name": "res-name2"},
			  "spec": {"key": "val2"}
			}
		  ]
		}`
	body2 := `
		{
		  "resyncAfterSeconds": 30,
		  "children": [
			{
			  "apiVersion": "apps/metav1",
			  "kind": "Deployment",
			  "metadata": {"name": "res-name"},
			  "spec": {"key": "val2"}
			},
			{
			  "apiVersion": "apps/metav1",
			  "kind": "Deployment",
			  "metadata": {"name": "res-name2"},
			  "spec": {"key": "val2","key2": "val3"}
			}
		  ]
		}`
	RunHookTest(t, TestSteps{
		{
			httpResponse: httpResponse200(body1, testETag),
			hookResult:   hookResultFromJson(body1),
		},
		{
			httpResponse: httpResponse304NotModified(),
			expectedHeaders: map[string]string{
				headerIfNoneMatch: testETag,
			},
			hookResult: hookResultFromJson(body1),
		},
		{
			httpResponse: httpResponse412NotModified(),
			expectedHeaders: map[string]string{
				headerIfNoneMatch: testETag,
			},
			hookResult: hookResultFromJson(body1),
		},
		{
			httpResponse: httpResponse200(body2, "000-000-000-002"),
			expectedHeaders: map[string]string{
				headerIfNoneMatch: testETag,
			},
			hookResult: hookResultFromJson(body2),
		},
		{
			httpResponse: httpResponse200(body2, "000-000-000-002"),
			expectedHeaders: map[string]string{
				headerIfNoneMatch: "000-000-000-002",
			},
			hookResult: hookResultFromJson(body2),
		},
		{
			httpResponse: httpResponse304NotModified(),
			hookResult:   hookResultFromJson(body2),
		},
	})
}

func RunHookTest(t *testing.T, steps TestSteps) {
	logging.InitLogging(&zap.Options{})
	responses := make([]*MockResponse, len(steps))
	expectedHeaders := make([]map[string]string, len(steps))
	for id := range steps {
		responses[id] = steps[id].httpResponse
		expectedHeaders[id] = steps[id].expectedHeaders
	}

	parent := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"kind": "Some",
			"metadata": map[string]interface{}{
				"name":      "name",
				"namespace": "default",
			},
		},
	}

	request := &compositev1.CompositeHookRequest{
		Controller: nil,
		Parent:     parent,
	}

	hook := &webhookExecutor{
		client: &httpClientMock{
			responses,
			expectedHeaders,
			0,
		},
		url:      "",
		hookType: "",
		webhookAbstract: &webhookExecutorEtag{
			etagCache: cache.New[eTagKey, *eTagEntry](0, 0)},
	}

	for id := range steps {
		expected := steps[id].hookResult
		response := compositev1.CompositeHookResponse{}
		err := hook.Call(context.TODO(), request, &response)
		assert.Equal(t, expected.err, err)
		assert.Equal(t, expected.res, response)
	}
}

// funcHTTPClient calls doFunc for each request.
type funcHTTPClient struct {
	doFunc func(req *http.Request) (*http.Response, error)
}

func (c *funcHTTPClient) Do(req *http.Request) (*http.Response, error) {
	return c.doFunc(req)
}

func newETagTestParent(apiVersion, uid string) *unstructured.Unstructured {
	parent := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": apiVersion,
			"kind":       "Some",
			"metadata": map[string]interface{}{
				"name":      "name",
				"namespace": "default",
			},
		},
	}
	parent.SetUID(types.UID(uid))
	return parent
}

func TestCall_whenCacheEntryChangesDuringCall_returnsBodyOfSentETag(t *testing.T) {
	logging.InitLogging(&zap.Options{})
	tests := map[string]func() *MockResponse{
		"304 Not Modified":        httpResponse304NotModified,
		"412 Precondition Failed": httpResponse412NotModified,
	}
	for name, notModified := range tests {
		t.Run(name, func(t *testing.T) {
			body1 := `{"resyncAfterSeconds": 10}`
			body2 := `{"resyncAfterSeconds": 20}`
			request := &compositev1.CompositeHookRequest{Parent: newETagTestParent("example.com/v1", "uid-1")}

			client := &funcHTTPClient{}
			hook := &webhookExecutor{
				client: client,
				webhookAbstract: &webhookExecutorEtag{
					etagCache: cache.New[eTagKey, *eTagEntry](0, 0)},
			}

			// The first call fills the cache with body1 and ETag "1".
			client.doFunc = func(req *http.Request) (*http.Response, error) {
				return httpResponse200(body1, "1").resp, nil
			}
			first := compositev1.CompositeHookResponse{}
			assert.NoError(t, hook.Call(context.TODO(), request, &first))

			// The second call sends ETag "1". Before its response comes back, a
			// different call for the same key writes body2 with ETag "2" to the
			// cache. Then the webhook replies "not modified" for ETag "1".
			client.doFunc = func(req *http.Request) (*http.Response, error) {
				assert.Equal(t, "1", req.Header.Get(headerIfNoneMatch))
				client.doFunc = func(req *http.Request) (*http.Response, error) {
					return httpResponse200(body2, "2").resp, nil
				}
				other := compositev1.CompositeHookResponse{}
				assert.NoError(t, hook.Call(context.TODO(), request, &other))
				assert.Equal(t, float64(20), other.ResyncAfterSeconds)
				return notModified().resp, nil
			}
			second := compositev1.CompositeHookResponse{}
			assert.NoError(t, hook.Call(context.TODO(), request, &second))
			assert.Equal(t, float64(10), second.ResyncAfterSeconds)
		})
	}
}

func TestETagKeyString_whenKeyHasAllFields_returnsReadableText(t *testing.T) {
	w := &webhookExecutorEtag{}
	key := w.getKeyFromObject(newETagTestParent("example.com/v1", "uid-1"))
	assert.Equal(t, "example.com/Some default/name", key.String())
}

func TestGetKeyFromObject_whenGroupDiffers_returnsDifferentKeys(t *testing.T) {
	w := &webhookExecutorEtag{}
	base := w.getKeyFromObject(newETagTestParent("example.com/v1", "uid-1"))

	assert.NotEqual(t, base, w.getKeyFromObject(newETagTestParent("other.example.com/v1", "uid-1")))
	assert.Equal(t, base, w.getKeyFromObject(newETagTestParent("example.com/v2", "uid-1")))
}

func TestCall_whenObjectsDifferOnlyInGroupOrUID_doesNotShareCacheEntry(t *testing.T) {
	logging.InitLogging(&zap.Options{})
	hook := &webhookExecutor{
		webhookAbstract: &webhookExecutorEtag{
			etagCache: cache.New[eTagKey, *eTagEntry](0, 0)},
	}
	client := &funcHTTPClient{doFunc: func(req *http.Request) (*http.Response, error) {
		return httpResponse200(`{"resyncAfterSeconds": 10}`, "1").resp, nil
	}}
	hook.client = client
	first := compositev1.CompositeHookResponse{}
	assert.NoError(t, hook.Call(context.TODO(),
		&compositev1.CompositeHookRequest{Parent: newETagTestParent("example.com/v1", "uid-1")}, &first))

	others := []*unstructured.Unstructured{
		newETagTestParent("other.example.com/v1", "uid-1"),
		newETagTestParent("example.com/v1", "uid-2"),
		newETagTestParent("example.com/v1", "uid-3"),
		// A late call for the first object must not find its old entry.
		newETagTestParent("example.com/v1", "uid-1"),
	}
	for _, other := range others {
		client.doFunc = func(req *http.Request) (*http.Response, error) {
			assert.Empty(t, req.Header.Get(headerIfNoneMatch), "request for %s %s must not use the cache entry of a different object", other.GetAPIVersion(), other.GetUID())
			return httpResponse200(`{"resyncAfterSeconds": 20}`, "2").resp, nil
		}
		response := compositev1.CompositeHookResponse{}
		assert.NoError(t, hook.Call(context.TODO(), &compositev1.CompositeHookRequest{Parent: other}, &response))
		assert.Equal(t, float64(20), response.ResyncAfterSeconds)
	}
}
