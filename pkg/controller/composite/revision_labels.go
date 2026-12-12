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

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	mcclient "metacontroller/pkg/client/generated/clientset/internalclientset/typed/metacontroller/v1alpha1"
	"metacontroller/pkg/logging"
	k8s "metacontroller/pkg/third_party/kubernetes"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
)

// revisionTypeLabels returns the labels that prevent accidental overlap
// between revisions of different parent types.
func (pc *parentController) revisionTypeLabels() map[string]string {
	return map[string]string{
		labelKeyAPIGroup: pc.parentResource.Group,
		labelKeyResource: pc.parentResource.Name,
	}
}

// revisionSelector returns the selector that claimRevisions uses to find the
// ControllerRevisions of the parent.
func (pc *parentController) revisionSelector(parent *unstructured.Unstructured) (labels.Selector, error) {
	return pc.makeSelector(parent, pc.revisionTypeLabels())
}

// revisionLabels returns the labels for a new ControllerRevision of the parent.
// claimRevisions finds revisions with the selector from makeSelector.
// Thus the labels must satisfy that selector. If they do not, the next sync
// releases the revision and then fails to create it again ("already exists").
func (pc *parentController) revisionLabels(parent *unstructured.Unstructured) (map[string]string, error) {
	result := make(map[string]string)
	if pc.isUsingGeneratedLabelSelector() {
		result[controllerUIDLabel] = string(parent.GetUID())
	} else {
		// Keep the labels from spec.template.metadata.labels for compatibility
		// with revisions that older versions created.
		templateLabels, _, err := unstructured.NestedStringMap(parent.UnstructuredContent(), "spec", "template", "metadata", "labels")
		if err != nil {
			return nil, fmt.Errorf("invalid labels on parent %v %v/%v: %w", parent.GetKind(), parent.GetNamespace(), parent.GetName(), err)
		}
		for k, v := range templateLabels {
			result[k] = v
		}
		// Add spec.selector.matchLabels. The parent may not have
		// spec.template, but it must have spec.selector.
		selector := &metav1.LabelSelector{}
		if err := k8s.GetNestedFieldInto(selector, parent.UnstructuredContent(), "spec", "selector"); err != nil {
			return nil, fmt.Errorf("can't get label selector from %v %v/%v: %w", pc.parentResource.Kind, parent.GetNamespace(), parent.GetName(), err)
		}
		for k, v := range selector.MatchLabels {
			result[k] = v
		}
	}
	// Add labels to prevent accidental overlap between different parent types.
	for k, v := range pc.revisionTypeLabels() {
		result[k] = v
	}

	selector, err := pc.revisionSelector(parent)
	if err != nil {
		return nil, err
	}
	if !selector.Matches(labels.Set(result)) {
		return nil, fmt.Errorf("ControllerRevision labels %v of %v %v/%v do not match the parent selector %q: "+
			"add the labels to spec.selector.matchLabels or to spec.template.metadata.labels of the parent",
			result, pc.parentResource.Kind, parent.GetNamespace(), parent.GetName(), selector.String())
	}
	return result, nil
}

// adoptOrphanedRevision adopts an existing ControllerRevision that has the
// name of the desired revision, when no controller owns it.
// The revision name is a hash of the parent UID and the parentPatch.
// Thus an orphan with the same name holds the same parent state.
// An orphan with this name can exist if an older version created it with
// labels that do not match the parent selector.
// selector is the parent selector from revisionSelector.
// canAdopt does an uncached check of the parent, as in claimRevisions.
func adoptOrphanedRevision(ctx context.Context, client mcclient.ControllerRevisionInterface, parent *unstructured.Unstructured, revision *v1alpha1.ControllerRevision, selector labels.Selector, canAdopt func() error) error {
	existing, err := client.Get(ctx, revision.Name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if ref := metav1.GetControllerOf(existing); ref != nil {
		if ref.UID == parent.GetUID() {
			// The informer cache does not show the revision yet. Do not
			// overwrite it: the desired revision has no record of the children
			// of the existing revision. Try again after the cache syncs.
			return fmt.Errorf("ControllerRevision %v already exists and is owned by this parent, but is not in the cache yet", existing.Name)
		}
		return fmt.Errorf("ControllerRevision %v is owned by %v %v (%v)", existing.Name, ref.Kind, ref.Name, ref.UID)
	}
	if existing.GetDeletionTimestamp() != nil {
		return fmt.Errorf("ControllerRevision %v is being deleted", existing.Name)
	}
	if err := canAdopt(); err != nil {
		return fmt.Errorf("can't adopt ControllerRevision %v: %w", existing.Name, err)
	}

	// Keep the metadata that other tools set on the existing object.
	adopted := existing.DeepCopy()
	if adopted.Labels == nil {
		adopted.Labels = make(map[string]string)
	}
	for k, v := range revision.Labels {
		adopted.Labels[k] = v
	}
	// An old label can break the selector, for example with a DoesNotExist
	// expression. Then the next sync releases the revision again. In this
	// case, use only the desired labels. revisionLabels makes sure that they
	// match the selector.
	if !selector.Matches(labels.Set(adopted.Labels)) {
		adopted.Labels = make(map[string]string, len(revision.Labels))
		for k, v := range revision.Labels {
			adopted.Labels[k] = v
		}
	}
	ownerRefs := revision.OwnerReferences
	for _, ref := range existing.OwnerReferences {
		if ref.UID != parent.GetUID() {
			ownerRefs = append(ownerRefs, ref)
		}
	}
	adopted.OwnerReferences = ownerRefs
	adopted.ParentPatch = revision.ParentPatch
	adopted.Children = revision.Children

	logging.Logger.Info("Adopting orphaned ControllerRevision", "parent_kind", parent.GetKind(), "parent", logging.Ref(parent), "name", revision.GetName())
	_, err = client.Update(ctx, adopted, metav1.UpdateOptions{})
	return err
}
