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
	"fmt"
	"testing"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	mcclient "metacontroller/pkg/client/generated/clientset/internalclientset/typed/metacontroller/v1alpha1"
	. "metacontroller/pkg/internal/testutils/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
)

const testParentUID = types.UID("parent-uid")

func newRevisionTestController(generateSelector bool) *parentController {
	return &parentController{
		cc: &v1alpha1.CompositeController{
			Spec: v1alpha1.CompositeControllerSpec{GenerateSelector: ptr.To(generateSelector)},
		},
		parentResource: &DefaultApiResource,
	}
}

func newRevisionTestParent(spec map[string]interface{}) *unstructured.Unstructured {
	parent := &unstructured.Unstructured{Object: map[string]interface{}{"spec": spec}}
	parent.SetAPIVersion(TestAPIVersion)
	parent.SetKind(TestKind)
	parent.SetNamespace(TestNamespace)
	parent.SetName(TestName)
	parent.SetUID(testParentUID)
	return parent
}

func typeLabels() map[string]string {
	return map[string]string{
		labelKeyAPIGroup: DefaultApiResource.Group,
		labelKeyResource: DefaultApiResource.Name,
	}
}

func TestRevisionLabels_whenGenerateSelector_returnsControllerUIDLabel(t *testing.T) {
	pc := newRevisionTestController(true)
	parent := newRevisionTestParent(map[string]interface{}{})

	got, err := pc.revisionLabels(parent)

	require.NoError(t, err)
	want := typeLabels()
	want["controller-uid"] = string(testParentUID)
	assert.Equal(t, want, got)
}

func TestRevisionLabels_whenSelectorHasMatchLabelsAndNoTemplate_returnsSelectorLabels(t *testing.T) {
	pc := newRevisionTestController(false)
	parent := newRevisionTestParent(map[string]interface{}{
		"selector": map[string]interface{}{
			"matchLabels": map[string]interface{}{"app": "test"},
		},
	})

	got, err := pc.revisionLabels(parent)

	require.NoError(t, err)
	want := typeLabels()
	want["app"] = "test"
	assert.Equal(t, want, got)
}

func TestRevisionLabels_whenTemplateLabelsMatchSelectorExpressions_keepsTemplateLabels(t *testing.T) {
	pc := newRevisionTestController(false)
	parent := newRevisionTestParent(map[string]interface{}{
		"selector": map[string]interface{}{
			"matchExpressions": []interface{}{
				map[string]interface{}{"key": "app", "operator": "In", "values": []interface{}{"test"}},
			},
		},
		"template": map[string]interface{}{
			"metadata": map[string]interface{}{
				"labels": map[string]interface{}{"app": "test", "tier": "web"},
			},
		},
	})

	got, err := pc.revisionLabels(parent)

	require.NoError(t, err)
	want := typeLabels()
	want["app"] = "test"
	want["tier"] = "web"
	assert.Equal(t, want, got)
}

func TestRevisionLabels_whenLabelsDoNotMatchSelector_returnsError(t *testing.T) {
	pc := newRevisionTestController(false)
	parent := newRevisionTestParent(map[string]interface{}{
		"selector": map[string]interface{}{
			"matchExpressions": []interface{}{
				map[string]interface{}{"key": "app", "operator": "In", "values": []interface{}{"test"}},
			},
		},
	})

	_, err := pc.revisionLabels(parent)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "do not match the parent selector")
}

// fakeRevisionClient keeps one ControllerRevision. It implements only Get and Update.
type fakeRevisionClient struct {
	mcclient.ControllerRevisionInterface
	stored  *v1alpha1.ControllerRevision
	updated *v1alpha1.ControllerRevision
}

func (f *fakeRevisionClient) Get(_ context.Context, _ string, _ metav1.GetOptions) (*v1alpha1.ControllerRevision, error) {
	return f.stored.DeepCopy(), nil
}

func (f *fakeRevisionClient) Update(_ context.Context, revision *v1alpha1.ControllerRevision, _ metav1.UpdateOptions) (*v1alpha1.ControllerRevision, error) {
	f.updated = revision.DeepCopy()
	return revision, nil
}

func newRevision(name, resourceVersion string, owners ...metav1.OwnerReference) *v1alpha1.ControllerRevision {
	return &v1alpha1.ControllerRevision{
		ObjectMeta: metav1.ObjectMeta{
			Name:            name,
			Namespace:       TestNamespace,
			ResourceVersion: resourceVersion,
			OwnerReferences: owners,
		},
	}
}

func canAdopt() error { return nil }

func parentControllerRef() metav1.OwnerReference {
	return metav1.OwnerReference{Kind: TestKind, Name: TestName, UID: testParentUID, Controller: ptr.To(true)}
}

func TestAdoptOrphanedRevision_whenOrphanExists_updatesItAndKeepsOtherMetadata(t *testing.T) {
	parent := newRevisionTestParent(map[string]interface{}{})
	otherRef := metav1.OwnerReference{Kind: "Other", Name: "other", UID: "other-uid"}
	orphan := newRevision("rev", "42", otherRef)
	orphan.Annotations = map[string]string{"keep": "me"}
	orphan.Labels = map[string]string{"old": "label"}
	client := &fakeRevisionClient{stored: orphan}
	desired := newRevision("rev", "", parentControllerRef())
	desired.Labels = map[string]string{"app": "test"}
	desired.Children = []v1alpha1.ControllerRevisionChildren{{Kind: "Pod", Names: []string{"pod-0"}}}

	err := adoptOrphanedRevision(context.TODO(), client, parent, desired, labels.Everything(), canAdopt)

	require.NoError(t, err)
	require.NotNil(t, client.updated)
	assert.Equal(t, "42", client.updated.ResourceVersion)
	assert.Equal(t, map[string]string{"old": "label", "app": "test"}, client.updated.Labels)
	assert.Equal(t, map[string]string{"keep": "me"}, client.updated.Annotations)
	assert.ElementsMatch(t, []metav1.OwnerReference{parentControllerRef(), otherRef}, client.updated.OwnerReferences)
	assert.Equal(t, desired.Children, client.updated.Children)
}

func TestAdoptOrphanedRevision_whenOldLabelBreaksSelector_usesOnlyDesiredLabels(t *testing.T) {
	parent := newRevisionTestParent(map[string]interface{}{})
	orphan := newRevision("rev", "42")
	orphan.Labels = map[string]string{"legacy": "x"}
	client := &fakeRevisionClient{stored: orphan}
	desired := newRevision("rev", "", parentControllerRef())
	desired.Labels = map[string]string{"app": "test"}
	selector, err := labels.Parse("app=test,!legacy")
	require.NoError(t, err)

	err = adoptOrphanedRevision(context.TODO(), client, parent, desired, selector, canAdopt)

	require.NoError(t, err)
	require.NotNil(t, client.updated)
	assert.Equal(t, map[string]string{"app": "test"}, client.updated.Labels)
	assert.True(t, selector.Matches(labels.Set(client.updated.Labels)))
}

func TestAdoptOrphanedRevision_whenOwnedByOtherController_returnsError(t *testing.T) {
	parent := newRevisionTestParent(map[string]interface{}{})
	otherOwner := metav1.OwnerReference{Kind: TestKind, Name: "other", UID: "other-uid", Controller: ptr.To(true)}
	client := &fakeRevisionClient{stored: newRevision("rev", "42", otherOwner)}

	err := adoptOrphanedRevision(context.TODO(), client, parent, newRevision("rev", ""), labels.Everything(), canAdopt)

	require.Error(t, err)
	assert.Nil(t, client.updated)
}

func TestAdoptOrphanedRevision_whenOwnedBySameParent_returnsErrorAndKeepsRevision(t *testing.T) {
	parent := newRevisionTestParent(map[string]interface{}{})
	client := &fakeRevisionClient{stored: newRevision("rev", "42", parentControllerRef())}

	err := adoptOrphanedRevision(context.TODO(), client, parent, newRevision("rev", ""), labels.Everything(), canAdopt)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not in the cache yet")
	assert.Nil(t, client.updated)
}

func TestAdoptOrphanedRevision_whenOrphanIsBeingDeleted_returnsError(t *testing.T) {
	parent := newRevisionTestParent(map[string]interface{}{})
	orphan := newRevision("rev", "42")
	now := metav1.Now()
	orphan.DeletionTimestamp = &now
	client := &fakeRevisionClient{stored: orphan}

	err := adoptOrphanedRevision(context.TODO(), client, parent, newRevision("rev", ""), labels.Everything(), canAdopt)

	require.Error(t, err)
	assert.Nil(t, client.updated)
}

func TestAdoptOrphanedRevision_whenCanAdoptFails_returnsError(t *testing.T) {
	parent := newRevisionTestParent(map[string]interface{}{})
	client := &fakeRevisionClient{stored: newRevision("rev", "42")}
	cannotAdopt := func() error { return fmt.Errorf("parent is being deleted") }

	err := adoptOrphanedRevision(context.TODO(), client, parent, newRevision("rev", ""), labels.Everything(), cannotAdopt)

	require.Error(t, err)
	assert.Nil(t, client.updated)
}

func TestRevisionLabels_whenTemplateAndSelectorDisagree_usesSelectorValue(t *testing.T) {
	pc := newRevisionTestController(false)
	parent := newRevisionTestParent(map[string]interface{}{
		"selector": map[string]interface{}{
			"matchLabels": map[string]interface{}{"app": "selector"},
		},
		"template": map[string]interface{}{
			"metadata": map[string]interface{}{
				"labels": map[string]interface{}{"app": "template"},
			},
		},
	})

	got, err := pc.revisionLabels(parent)

	require.NoError(t, err)
	assert.Equal(t, "selector", got["app"])
}
