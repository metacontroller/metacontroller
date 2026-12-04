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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/test/integration/framework"
)

func newStatusChangeController(name string) func(string, v1alpha1.ResourceRule, v1alpha1.ResourceRule, bool) client.Object {
	return func(hookURL string, parentRule, childRule v1alpha1.ResourceRule, ignore bool) client.Object {
		return &v1alpha1.DecoratorController{
			ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: name},
			Spec: v1alpha1.DecoratorControllerSpec{
				ResyncPeriodSeconds: ptr.To[int32](3600),
				Resources: []v1alpha1.DecoratorControllerResourceRule{{
					ResourceRule:        parentRule,
					IgnoreStatusChanges: ptr.To(true),
				}},
				Attachments: []v1alpha1.DecoratorControllerAttachmentRule{{
					ResourceRule:        childRule,
					IgnoreStatusChanges: ptr.To(ignore),
				}},
				Hooks: &v1alpha1.DecoratorControllerHooks{
					Sync: &v1alpha1.Hook{Webhook: &v1alpha1.Webhook{URL: &hookURL}},
				},
			},
		}
	}
}

// TestChildStatusChange_whenIgnoreStatusChangesIsTrue_doesNotSync tests that a
// change of only the attachment status does not call the sync hook.
func TestChildStatusChange_whenIgnoreStatusChangesIsTrue_doesNotSync(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunChildStatusChange(framework.ChildStatusChangeCase{
		Namespace:           "test-child-status-ignored",
		KindPrefix:          "ChildStatusIgnored",
		IgnoreStatusChanges: true,
		ChildrenField:       "attachments",
		NewController:       newStatusChangeController("child-status-ignored"),
	})
}

// TestChildStatusChange_whenIgnoreStatusChangesIsFalse_syncs tests that a
// change of only the attachment status calls the sync hook when the field is
// false.
func TestChildStatusChange_whenIgnoreStatusChangesIsFalse_syncs(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunChildStatusChange(framework.ChildStatusChangeCase{
		Namespace:           "test-child-status-synced",
		KindPrefix:          "ChildStatusSynced",
		IgnoreStatusChanges: false,
		ChildrenField:       "attachments",
		NewController:       newStatusChangeController("child-status-synced"),
	})
}
