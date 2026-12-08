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
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	. "metacontroller/pkg/internal/testutils/common"
	"metacontroller/pkg/internal/testutils/dynamic/clientset"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	ptrutil "k8s.io/utils/ptr"
)

func newAllowDeleteParentRule(allow *bool) v1alpha1.DecoratorControllerResourceRule {
	return v1alpha1.DecoratorControllerResourceRule{
		ResourceRule:      v1alpha1.ResourceRule{APIVersion: TestAPIVersion, Resource: TestResource},
		AllowDeleteParent: allow,
	}
}

func TestAllowsDeleteParent_whenRulesAreSet_returnsCombinedValue(t *testing.T) {
	tests := []struct {
		name  string
		rules []*bool
		want  bool
	}{
		{name: "one rule true", rules: []*bool{ptrutil.To(true)}, want: true},
		{name: "one rule false", rules: []*bool{ptrutil.To(false)}, want: false},
		{name: "one rule not set", rules: []*bool{nil}, want: false},
		{name: "two rules true and true", rules: []*bool{ptrutil.To(true), ptrutil.To(true)}, want: true},
		{name: "two rules true and not set", rules: []*bool{ptrutil.To(true), nil}, want: false},
		{name: "two rules not set and true", rules: []*bool{nil, ptrutil.To(true)}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, resources := clientset.NewFakeClients(map[string]string{TestResource: TestKind})
			dc := &v1alpha1.DecoratorController{}
			for _, allow := range tt.rules {
				dc.Spec.Resources = append(dc.Spec.Resources, newAllowDeleteParentRule(allow))
			}
			selector, err := newDecoratorSelector(resources, dc)
			require.NoError(t, err)

			got := selector.AllowsDeleteParent(NewDefaultUnstructured())

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestAllowsDeleteParent_whenKindHasNoRule_returnsFalse(t *testing.T) {
	_, _, resources := clientset.NewFakeClients(map[string]string{TestResource: TestKind})
	dc := &v1alpha1.DecoratorController{}
	dc.Spec.Resources = append(dc.Spec.Resources, newAllowDeleteParentRule(ptrutil.To(true)))
	selector, err := newDecoratorSelector(resources, dc)
	require.NoError(t, err)

	got := selector.AllowsDeleteParent(NewUnstructured(TestAPIVersion, "OtherKind", TestNamespace, TestName))

	assert.False(t, got)
}
