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
	"context"
	"encoding/json"
	"testing"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	v2 "metacontroller/pkg/controller/decorator/api/v2"
	"metacontroller/test/integration/framework"
)

// setupGracePeriodTest creates a DecoratorController with a v2 sync hook that
// manages a Pod attachment, and a parent object. The name must be unique in the
// suite.
func setupGracePeriodTest(t *testing.T, f *framework.Fixture, name, kind string) *framework.GracePeriodHook {
	t.Helper()
	labels := map[string]string{"test": name}
	hookState := &framework.GracePeriodHook{PodName: name, Labels: labels}

	f.CreateGracePeriodNamespace(name)
	parentCRD, parentClient := f.CreateCRD(kind, apiextensions.NamespaceScoped)

	hook := f.ServeWebhook(func(body []byte) ([]byte, error) {
		req := v2.DecoratorHookRequest{}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		// Sync again after 1 second. The test controls the hook state, and no
		// other event starts a sync.
		return json.Marshal(v2.DecoratorHookResponse{
			Attachments:        hookState.Children(req.Parent.GetNamespace()),
			GracePeriodSeconds: hookState.GracePeriodSeconds(),
			ResyncAfterSeconds: 1,
		})
	})

	v2Version := v1alpha1.HookVersionV2
	dc := f.CreateDecoratorController(name, hook.URL, "", framework.CRDResourceRule(parentCRD), framework.PodResourceRule(), nil)
	dc.Spec.Hooks.Sync.Version = &v2Version
	if err := f.MetacontrollerClient().Update(context.TODO(), dc); err != nil {
		t.Fatal(err)
	}

	parent := framework.UnstructuredCRD(parentCRD, name)
	if _, err := parentClient.Namespace(name).Create(context.TODO(), parent, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	return hookState
}

func TestGracePeriod_whenGracePeriodIsZero_removesPodAtOnce(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	name := "dc-grace-period-zero"

	hook := setupGracePeriodTest(t, f, name, "DCGracePeriodZeroParent")

	f.RunGracePeriodRemovesPodAtOnce(name, hook)
}

func TestGracePeriod_whenGracePeriodIsFive_setsDeletionGracePeriod(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	name := "dc-grace-period-five"

	hook := setupGracePeriodTest(t, f, name, "DCGracePeriodFiveParent")

	f.RunGracePeriodSetsDeletionGracePeriod(name, hook)
}

func TestGracePeriod_whenPodIsTerminating_shortensDelete(t *testing.T) {
	f := framework.NewFixture(t)
	defer f.TearDown()
	name := "dc-grace-period-shorten"

	hook := setupGracePeriodTest(t, f, name, "DCGracePeriodShortenParent")

	f.RunGracePeriodShortensDelete(name, hook)
}
