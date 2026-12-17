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

package server

import (
	"context"
	"strings"
	"testing"

	"metacontroller/pkg/options"

	"k8s.io/client-go/rest"
)

// New must examine the apply options before it contacts the API server. The
// host has no API server, so a request returns a different error.
func TestNew_whenApplyOptionsAreInvalid_returnsErrorBeforeAPIRequest(t *testing.T) {
	tests := []struct {
		name          string
		configuration options.Configuration
		want          string
	}{
		{
			name:          "unknown apply strategy",
			configuration: options.Configuration{ApplyStrategy: "unknown"},
			want:          "unknown apply strategy",
		},
		{
			name:          "field manager is too long",
			configuration: options.Configuration{ApplyStrategy: "server-side-apply", SsaFieldManager: strings.Repeat("a", 122)},
			want:          "invalid apply options",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.configuration.RestConfig = &rest.Config{Host: "http://127.0.0.1:1"}

			_, err := New(context.Background(), tt.configuration)

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("expected an error with %q, got %v", tt.want, err)
			}
		})
	}
}
