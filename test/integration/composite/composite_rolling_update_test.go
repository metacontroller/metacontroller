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
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/test/integration/framework"
)

// TestRollingUpdate_whenNamespacedChildrenAndRollingInPlace_updatesAllChildren
// tests a rolling update with namespaced children. Before the fix, the
// rollout did not find the observed children by name, and the rollout
// stopped after the first child.
func TestRollingUpdate_whenNamespacedChildrenAndRollingInPlace_updatesAllChildren(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunCompositeRollingUpdate(framework.RollingUpdateCase{Namespace: "test-rolling-in-place", KindPrefix: "TestRollingInPlace", Method: v1alpha1.ChildUpdateRollingInPlace})
}

// TestRollingUpdate_whenNamespacedChildrenAndRollingRecreate_updatesAllChildren
// tests a rolling update that deletes and creates each child.
func TestRollingUpdate_whenNamespacedChildrenAndRollingRecreate_updatesAllChildren(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunCompositeRollingUpdate(framework.RollingUpdateCase{Namespace: "test-rolling-recreate", KindPrefix: "TestRollingRecreate", Method: v1alpha1.ChildUpdateRollingRecreate})
}

// TestRollingUpdate_whenGenerateSelector_updatesAllChildren tests a rolling
// update when Metacontroller adds the controller-uid label to the children.
// Before the fix, the rollout compared the observed children with desired
// children without this label, and the rollout stopped.
func TestRollingUpdate_whenGenerateSelector_updatesAllChildren(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunCompositeRollingUpdate(framework.RollingUpdateCase{
		Namespace:        "test-rolling-generate-selector",
		KindPrefix:       "TestRollingGenerateSelector",
		Method:           v1alpha1.ChildUpdateRollingInPlace,
		GenerateSelector: true,
	})
}

// TestRollingUpdate_whenLastChildHasNotObservedLatestGeneration_setsUpdatedFalse
// tests the end of a rollout. Before the fix, the parent had Updated=True
// when the latest revision claimed all children, also when the last child
// was not ready.
func TestRollingUpdate_whenLastChildHasNotObservedLatestGeneration_setsUpdatedFalse(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunCompositeRollingUpdateWaitsForLastChild("test-rolling-last-child", "TestRollingLastChild")
}
