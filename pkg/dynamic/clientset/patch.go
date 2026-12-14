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

package clientset

import (
	"context"
	"net/http"
	"sync/atomic"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
)

type patchResponseStatusKey struct{}

type patchResponseTransport struct {
	http.RoundTripper
}

func withPatchResponseStatus(next http.RoundTripper) http.RoundTripper {
	return patchResponseTransport{next}
}

func (t patchResponseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.RoundTripper.RoundTrip(req)
	if created, ok := req.Context().Value(patchResponseStatusKey{}).(*atomic.Bool); ok && resp != nil {
		created.Store(resp.StatusCode == http.StatusCreated)
	}
	return resp, err
}

// PatchWithCreateResult reports whether the API server created the object.
// A server-side apply patch can also update an existing object that the
// informer has not observed. If the HTTP status is unavailable, created is false.
func (rc *ResourceClient) PatchWithCreateResult(ctx context.Context, name string, data []byte, opts metav1.PatchOptions) (obj *unstructured.Unstructured, created bool, err error) {
	var wasCreated atomic.Bool
	ctx = context.WithValue(ctx, patchResponseStatusKey{}, &wasCreated)
	obj, err = rc.Patch(ctx, name, types.ApplyPatchType, data, opts)
	return obj, err == nil && wasCreated.Load(), err
}
