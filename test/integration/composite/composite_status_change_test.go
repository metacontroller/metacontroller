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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/test/integration/framework"
)

func newStatusChangeController(name string) func(string, v1alpha1.ResourceRule, v1alpha1.ResourceRule, bool) client.Object {
	return func(hookURL string, parentRule, childRule v1alpha1.ResourceRule, ignore bool) client.Object {
		return &v1alpha1.CompositeController{
			ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: name},
			Spec: v1alpha1.CompositeControllerSpec{
				ResyncPeriodSeconds: ptr.To[int32](3600),
				ParentResource: v1alpha1.CompositeControllerParentResourceRule{
					ResourceRule:        parentRule,
					IgnoreStatusChanges: ptr.To(true),
				},
				ChildResources: []v1alpha1.CompositeControllerChildResourceRule{{
					ResourceRule:        childRule,
					IgnoreStatusChanges: ptr.To(ignore),
				}},
				Hooks: &v1alpha1.CompositeControllerHooks{
					Sync: &v1alpha1.Hook{Webhook: &v1alpha1.Webhook{URL: &hookURL}},
				},
			},
		}
	}
}

// TestChildStatusChange_whenIgnoreStatusChangesIsTrue_doesNotSync tests that a
// change of only the child status does not call the sync hook.
func TestChildStatusChange_whenIgnoreStatusChangesIsTrue_doesNotSync(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunChildStatusChange(framework.ChildStatusChangeCase{
		Namespace:           "test-child-status-ignored",
		KindPrefix:          "ChildStatusIgnored",
		IgnoreStatusChanges: true,
		ChildrenField:       "children",
		NewController:       newStatusChangeController("child-status-ignored"),
	})
}

// TestChildStatusChange_whenIgnoreStatusChangesIsFalse_syncs tests that a
// change of only the child status calls the sync hook when the field is false.
func TestChildStatusChange_whenIgnoreStatusChangesIsFalse_syncs(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunChildStatusChange(framework.ChildStatusChangeCase{
		Namespace:           "test-child-status-synced",
		KindPrefix:          "ChildStatusSynced",
		IgnoreStatusChanges: false,
		ChildrenField:       "children",
		NewController:       newStatusChangeController("child-status-synced"),
	})
}

func newValidationController(name string, strategy *v1alpha1.CompositeControllerChildUpdateStrategy) *v1alpha1.CompositeController {
	hookURL := "http://127.0.0.1:1/sync"
	return &v1alpha1.CompositeController{
		ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: name},
		Spec: v1alpha1.CompositeControllerSpec{
			ParentResource: v1alpha1.CompositeControllerParentResourceRule{
				ResourceRule: v1alpha1.ResourceRule{APIVersion: "example.com/v1", Resource: "validationparents"},
			},
			ChildResources: []v1alpha1.CompositeControllerChildResourceRule{{
				ResourceRule:        v1alpha1.ResourceRule{APIVersion: "v1", Resource: "configmaps"},
				UpdateStrategy:      strategy,
				IgnoreStatusChanges: ptr.To(true),
			}},
			Hooks: &v1alpha1.CompositeControllerHooks{
				Sync: &v1alpha1.Hook{Webhook: &v1alpha1.Webhook{URL: &hookURL}},
			},
		},
	}
}

// TestChildStatusChangeValidation_whenRollingInPlace_rejectsController tests
// the CEL rule of the CRD.
func TestChildStatusChangeValidation_whenRollingInPlace_rejectsController(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunChildStatusChangeValidation(newValidationController("validation-rolling-in-place",
		&v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRollingInPlace}), true)
}

// TestChildStatusChangeValidation_whenRollingRecreateWithStatusChecks_rejectsController
// tests the CEL rule of the CRD.
func TestChildStatusChangeValidation_whenRollingRecreateWithStatusChecks_rejectsController(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunChildStatusChangeValidation(newValidationController("validation-rolling-checks",
		&v1alpha1.CompositeControllerChildUpdateStrategy{
			Method: v1alpha1.ChildUpdateRollingRecreate,
			StatusChecks: v1alpha1.ChildUpdateStatusChecks{
				Conditions: []v1alpha1.StatusConditionCheck{{Type: "Ready"}},
			},
		}), true)
}

// TestChildStatusChangeValidation_whenRollingRecreateWithoutStatusChecks_acceptsController
// tests the CEL rule of the CRD.
func TestChildStatusChangeValidation_whenRollingRecreateWithoutStatusChecks_acceptsController(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()

	f.RunChildStatusChangeValidation(newValidationController("validation-rolling-recreate",
		&v1alpha1.CompositeControllerChildUpdateStrategy{Method: v1alpha1.ChildUpdateRollingRecreate}), false)
}
