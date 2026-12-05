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

package common

import (
	"fmt"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common/api"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	dynamicdiscovery "metacontroller/pkg/dynamic/discovery"
	"metacontroller/pkg/events"
	"metacontroller/pkg/logging"
)

// InvalidChildFutureNote tells the user that Metacontroller still applies an
// invalid child now, and that a future version will not apply it.
const InvalidChildFutureNote = "Metacontroller applies this child now. " +
	"A future version of Metacontroller will not apply it."

// InvalidChild is a desired child that breaks a rule of Metacontroller.
type InvalidChild struct {
	Child  *unstructured.Unstructured
	Reason string
}

// KindLookup finds the API resource of a kind. It returns an error when
// discovery does not know the kind.
type KindLookup func(apiVersion, kind string) (*dynamicdiscovery.APIResource, error)

// ClientsetKindLookup returns a KindLookup that uses the discovery data of
// the given clientset.
func ClientsetKindLookup(dynClient *dynamicclientset.Clientset) KindLookup {
	return func(apiVersion, kind string) (*dynamicdiscovery.APIResource, error) {
		client, err := dynClient.Kind(apiVersion, kind)
		if err != nil {
			return nil, err
		}
		return client.APIResource, nil
	}
}

// FindInvalidChildren returns the desired children that break a rule.
// The rules are:
//   - The controller spec must declare the resource of the child with the same
//     apiVersion.
//   - A child of a namespaced parent must be namespaced.
//   - A child of a namespaced parent must be in the namespace of the parent.
//   - A cluster-scoped child must not have a namespace.
//   - A namespaced child of a cluster-scoped parent must have a namespace.
//
// The function skips a child that discovery does not know. ManageChildren
// already returns an error for such a child.
// The result is sorted by apiVersion, kind, namespace, and name.
func FindInvalidChildren(
	lookup KindLookup,
	parent *unstructured.Unstructured,
	declared []v1alpha1.ResourceRule,
	desired api.ObjectMap,
) []InvalidChild {
	if desired == nil {
		return nil
	}
	declaredSet := make(map[v1alpha1.ResourceRule]struct{}, len(declared))
	for _, rule := range declared {
		declaredSet[rule] = struct{}{}
	}
	parentNamespace := parent.GetNamespace()

	// Look up each kind one time. All children of one kind share the result.
	resources := make(map[schema.GroupVersionKind]*dynamicdiscovery.APIResource)
	var invalid []InvalidChild
	for _, child := range desired.List() {
		if child == nil {
			continue
		}
		gvk := child.GroupVersionKind()
		resource, found := resources[gvk]
		if !found {
			var err error
			resource, err = lookup(child.GetAPIVersion(), child.GetKind())
			if err != nil {
				resource = nil
			}
			resources[gvk] = resource
		}
		if resource == nil {
			continue
		}
		rule := v1alpha1.ResourceRule{APIVersion: child.GetAPIVersion(), Resource: resource.Name}
		if _, ok := declaredSet[rule]; !ok {
			invalid = append(invalid, InvalidChild{
				Child: child,
				Reason: fmt.Sprintf("the controller spec does not declare resource %q in apiVersion %q",
					resource.Name, child.GetAPIVersion()),
			})
			continue
		}
		if reason := scopeViolation(parentNamespace, resource.Namespaced, child.GetNamespace()); reason != "" {
			invalid = append(invalid, InvalidChild{Child: child, Reason: reason})
		}
	}
	sort.Slice(invalid, func(i, j int) bool {
		return childSortKey(invalid[i].Child) < childSortKey(invalid[j].Child)
	})
	return invalid
}

// scopeViolation returns the reason why the scope of a child is not valid for
// its parent. It returns an empty string when the scope is valid.
func scopeViolation(parentNamespace string, childNamespaced bool, childNamespace string) string {
	parentNamespaced := parentNamespace != ""
	switch {
	case parentNamespaced && !childNamespaced:
		return "a namespaced parent cannot have a cluster-scoped child"
	case parentNamespaced && childNamespace != parentNamespace:
		return fmt.Sprintf("the child namespace %q is not the parent namespace %q", childNamespace, parentNamespace)
	case !childNamespaced && childNamespace != "":
		return fmt.Sprintf("a cluster-scoped child cannot have a namespace, but it has namespace %q", childNamespace)
	case !parentNamespaced && childNamespaced && childNamespace == "":
		return "a namespaced child of a cluster-scoped parent must have a namespace"
	default:
		return ""
	}
}

func childSortKey(child *unstructured.Unstructured) string {
	return fmt.Sprintf("%s/%s/%s/%s", child.GetAPIVersion(), child.GetKind(), child.GetNamespace(), child.GetName())
}

// maxListedInvalidChildren is the maximum number of invalid children that one
// event message lists. A limit keeps the message short.
const maxListedInvalidChildren = 5

// WarnInvalidChildren records one Warning event on the parent for each sync
// that has invalid children. The event lists the invalid children. When
// controller is not nil, the function also records one Warning event on the
// controller object. That message also gives the parent.
// One event for each object and each sync keeps the number of events low. The
// event recorder limits the number of events for each object.
// The function also writes one log entry at verbosity level 4. The log entry
// gives the identity of the parent and the list of invalid children.
// It does not change the desired children.
func WarnInvalidChildren(recorder record.EventRecorder, controller runtime.Object, parent *unstructured.Unstructured, invalid []InvalidChild) {
	if len(invalid) == 0 {
		return
	}
	summary := invalidChildrenSummary(invalid)
	// Log only the identity of the parent. The parent object can contain
	// sensitive data.
	logging.Logger.V(4).Info("Invalid desired children",
		"parent_apiVersion", parent.GetAPIVersion(),
		"parent_kind", parent.GetKind(),
		"parent", klog.KObj(parent),
		"count", len(invalid),
		"summary", summary)
	recorder.Eventf(parent, corev1.EventTypeWarning, events.ReasonInvalidChild,
		"%s. %s", summary, InvalidChildFutureNote)
	if controller != nil {
		recorder.Eventf(controller, corev1.EventTypeWarning, events.ReasonInvalidChild,
			"Parent %s %s %s: %s. %s",
			parent.GetAPIVersion(), parent.GetKind(), objectDisplayName(parent), summary, InvalidChildFutureNote)
	}
}

// invalidChildrenSummary returns the number of invalid children and a list of
// the first maxListedInvalidChildren children with their reasons.
func invalidChildrenSummary(invalid []InvalidChild) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d invalid children: ", len(invalid))
	for i, item := range invalid {
		if i == maxListedInvalidChildren {
			fmt.Fprintf(&b, "; and %d more", len(invalid)-maxListedInvalidChildren)
			break
		}
		if i > 0 {
			b.WriteString("; ")
		}
		child := item.Child
		fmt.Fprintf(&b, "%s %s %s (%s)", child.GetAPIVersion(), child.GetKind(), objectDisplayName(child), item.Reason)
	}
	return b.String()
}

func objectDisplayName(obj *unstructured.Unstructured) string {
	if obj.GetNamespace() == "" {
		return obj.GetName()
	}
	return obj.GetNamespace() + "/" + obj.GetName()
}
