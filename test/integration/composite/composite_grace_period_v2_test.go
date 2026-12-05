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
	"context"
	"encoding/json"
	"testing"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	v2 "metacontroller/pkg/controller/composite/api/v2"
	"metacontroller/test/integration/framework"
)

// setupGracePeriodTest creates a CompositeController with a v2 sync hook that
// manages a Pod child, and a parent object. The name must be unique in the
// suite.
func setupGracePeriodTest(t *testing.T, f *framework.Fixture, name, kind string) *framework.GracePeriodHook {
	t.Helper()
	labels := map[string]string{"test": name}
	hookState := &framework.GracePeriodHook{PodName: name, Labels: labels}

	f.CreateGracePeriodNamespace(name)
	parentCRD, parentClient := f.CreateCRD(kind, apiextensions.NamespaceScoped)

	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v2.CompositeHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		// Sync again after 1 second. The test controls the hook state, and no
		// other event starts a sync.
		return json.Marshal(v2.CompositeHookResponse{
			Children:           hookState.Children(req.Parent.GetNamespace()),
			GracePeriodSeconds: hookState.GracePeriodSeconds(),
			ResyncAfterSeconds: 1,
		})
	})

	v2Version := v1alpha1.HookVersionV2
	cc := f.CreateCompositeController(name, hook.URL, "", framework.CRDResourceRule(parentCRD), framework.PodResourceRule(), nil)
	cc.Spec.Hooks.Sync.Version = &v2Version
	if err := f.MetacontrollerClient().Update(context.TODO(), cc); err != nil {
		t.Fatal(err)
	}

	parent := framework.UnstructuredCRD(parentCRD, name)
	if err := unstructured.SetNestedStringMap(parent.Object, labels, "spec", "selector", "matchLabels"); err != nil {
		t.Fatal(err)
	}
	if _, err := parentClient.Namespace(name).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	return hookState
}

func TestGracePeriod_whenGracePeriodIsZero_removesPodAtOnce(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	name := "cc-grace-period-zero"

	hook := setupGracePeriodTest(t, f, name, "CCGracePeriodZeroParent")

	f.RunGracePeriodRemovesPodAtOnce(name, hook)
}

func TestGracePeriod_whenGracePeriodIsFive_setsDeletionGracePeriod(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	name := "cc-grace-period-five"

	hook := setupGracePeriodTest(t, f, name, "CCGracePeriodFiveParent")

	f.RunGracePeriodSetsDeletionGracePeriod(name, hook)
}

func TestGracePeriod_whenPodIsTerminating_shortensDelete(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	name := "cc-grace-period-shorten"

	hook := setupGracePeriodTest(t, f, name, "CCGracePeriodShortenParent")

	f.RunGracePeriodShortensDelete(name, hook)
}

// TestGracePeriod_whenFinalizeHookDropsPod_removesPodBeforeParent tests that
// the finalize hook can delete a child with gracePeriodSeconds. The hook
// returns finalized: false until the Pod is gone. Without the grace period,
// the Pod stays terminating and the parent is never finalized.
func TestGracePeriod_whenFinalizeHookDropsPod_removesPodBeforeParent(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	name := "cc-grace-period-finalize"
	labels := map[string]string{"test": name}
	hookState := &framework.GracePeriodHook{PodName: name, Labels: labels}

	f.CreateGracePeriodNamespace(name)
	parentCRD, parentClient := f.CreateCRD("CCGracePeriodFinalizeParent", apiextensions.NamespaceScoped)

	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v2.CompositeHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		if !req.Finalizing {
			return json.Marshal(v2.CompositeHookResponse{Children: hookState.Children(name)})
		}
		return json.Marshal(v2.CompositeHookResponse{
			Children:           []*unstructured.Unstructured{},
			GracePeriodSeconds: ptr.To[int64](0),
			ResyncAfterSeconds: 1,
			Finalized:          len(req.Children.List()) == 0,
		})
	})

	v2Version := v1alpha1.HookVersionV2
	cc := f.CreateCompositeController(name, hook.URL, "", framework.CRDResourceRule(parentCRD), framework.PodResourceRule(), nil)
	cc.Spec.Hooks.Sync.Version = &v2Version
	cc.Spec.Hooks.Finalize = &v1alpha1.Hook{Webhook: &v1alpha1.Webhook{URL: &hook.URL}, Version: &v2Version}
	if err := f.MetacontrollerClient().Update(context.TODO(), cc); err != nil {
		t.Fatal(err)
	}

	parent := framework.UnstructuredCRD(parentCRD, name)
	if err := unstructured.SetNestedStringMap(parent.Object, labels, "spec", "selector", "matchLabels"); err != nil {
		t.Fatal(err)
	}
	if _, err := parentClient.Namespace(name).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	f.RunGracePeriodFinalizeRemovesPod(name, hookState, func() error {
		return parentClient.Namespace(name).Delete(context.TODO(), name, metav1.DeleteOptions{})
	}, func() error {
		_, err := parentClient.Namespace(name).Get(context.TODO(), name, metav1.GetOptions{})
		return err
	})
}
