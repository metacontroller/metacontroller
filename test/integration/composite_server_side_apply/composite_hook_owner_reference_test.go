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

	"k8s.io/utils/ptr"

	"metacontroller/test/integration/framework"
)

// TestHookOwnerReference_whenControllerIsFalse_createsChildWithControllerReference
// tests issue 1412. The hook returns an owner reference to the parent with
// controller set to false.
func TestHookOwnerReference_whenControllerIsFalse_createsChildWithControllerReference(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunHookOwnerReference(framework.HookOwnerReferenceCase{
		Namespace:  "ssa-hook-owner-ref-controller-false",
		KindPrefix: "SSACompositeOwnerRefFalse",
		Decorator:  false,
		Controller: ptr.To(false),
	})
}

// TestHookOwnerReference_whenControllerIsUnset_createsChildWithControllerReference
// tests issue 1412. The hook returns an owner reference to the parent without
// the controller field.
func TestHookOwnerReference_whenControllerIsUnset_createsChildWithControllerReference(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunHookOwnerReference(framework.HookOwnerReferenceCase{
		Namespace:  "ssa-hook-owner-ref-controller-unset",
		KindPrefix: "SSACompositeOwnerRefUnset",
		Decorator:  false,
	})
}
