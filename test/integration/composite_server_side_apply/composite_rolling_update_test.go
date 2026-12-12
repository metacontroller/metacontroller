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

package composite_server_side_apply

import (
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/test/integration/framework"
)

// TestRollingUpdate_whenServerSideApplyAndRollingInPlace_updatesAllChildren
// tests issue 1037. A child that Metacontroller applies with server-side
// apply has no last-applied annotation. Before the fix, the rollout check
// found a diff on each updated child, and the rollout stopped.
func TestRollingUpdate_whenServerSideApplyAndRollingInPlace_updatesAllChildren(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunCompositeRollingUpdate(framework.RollingUpdateCase{Namespace: "test-ssa-rolling-in-place", KindPrefix: "TestSSARollingInPlace", Method: v1alpha1.ChildUpdateRollingInPlace})
}

// TestRollingUpdate_whenServerSideApplyAndRollingRecreate_updatesAllChildren
// tests a rolling update that deletes and creates each child.
func TestRollingUpdate_whenServerSideApplyAndRollingRecreate_updatesAllChildren(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunCompositeRollingUpdate(framework.RollingUpdateCase{Namespace: "test-ssa-rolling-recreate", KindPrefix: "TestSSARollingRecreate", Method: v1alpha1.ChildUpdateRollingRecreate})
}

// TestRollingUpdate_whenServerSideApplyAndGeneratedSelector_updatesAllChildren
// tests a rolling update with server-side apply when Metacontroller adds the
// controller-uid label to the children. The hash of the desired child must
// include this label, the same as the object that Apply sends.
func TestRollingUpdate_whenServerSideApplyAndGeneratedSelector_updatesAllChildren(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunCompositeRollingUpdate(framework.RollingUpdateCase{
		Namespace:        "test-ssa-rolling-generate-selector",
		KindPrefix:       "TestSSARollingGenerateSelector",
		Method:           v1alpha1.ChildUpdateRollingInPlace,
		GenerateSelector: true,
	})
}
