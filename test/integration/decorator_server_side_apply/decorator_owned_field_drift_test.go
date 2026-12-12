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

package decorator_server_side_apply

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/test/integration/framework"
)

func newOwnedFieldDriftController(name string) func(string, v1alpha1.ResourceRule, v1alpha1.ResourceRule, v1alpha1.ChildUpdateMethod) client.Object {
	return func(hookURL string, parentRule, childRule v1alpha1.ResourceRule, method v1alpha1.ChildUpdateMethod) client.Object {
		return &v1alpha1.DecoratorController{
			ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: name},
			Spec: v1alpha1.DecoratorControllerSpec{
				ResyncPeriodSeconds: ptr.To[int32](3600),
				Resources:           []v1alpha1.DecoratorControllerResourceRule{{ResourceRule: parentRule}},
				Attachments: []v1alpha1.DecoratorControllerAttachmentRule{{
					ResourceRule:   childRule,
					UpdateStrategy: &v1alpha1.DecoratorControllerAttachmentUpdateStrategy{Method: method},
				}},
				Hooks: &v1alpha1.DecoratorControllerHooks{
					Sync: &v1alpha1.Hook{Webhook: &v1alpha1.Webhook{URL: &hookURL}},
				},
			},
		}
	}
}

// TestOwnedFieldDrift_whenOtherClientChangesAppliedLabel_appliesLabelAgain
// tests issue 1393 with the InPlace update method.
func TestOwnedFieldDrift_whenOtherClientChangesAppliedLabel_appliesLabelAgain(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunOwnedFieldDrift(framework.OwnedFieldDriftCase{
		Namespace:     "ssa-owned-field-drift-in-place",
		KindPrefix:    "SSADecoratorDriftInPlace",
		ChildrenField: "attachments",
		Method:        v1alpha1.ChildUpdateInPlace,
		NewController: newOwnedFieldDriftController("ssa-owned-field-drift-in-place"),
	})
}

// TestOwnedFieldDrift_whenRecreateAndLabelFromOtherClientFirst_appliesLabelAgain
// tests issue 1393 with the Recreate update method. The label already has the
// desired value when the hook returns it. The update dry run then does not
// change the attachment. Metacontroller must still apply the attachment, so
// that it owns the label.
func TestOwnedFieldDrift_whenRecreateAndLabelFromOtherClientFirst_appliesLabelAgain(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunOwnedFieldDrift(framework.OwnedFieldDriftCase{
		Namespace:                 "ssa-owned-field-drift-recreate",
		KindPrefix:                "SSADecoratorDriftRecreate",
		ChildrenField:             "attachments",
		Method:                    v1alpha1.ChildUpdateRecreate,
		LabelFromOtherClientFirst: true,
		NewController:             newOwnedFieldDriftController("ssa-owned-field-drift-recreate"),
	})
}
