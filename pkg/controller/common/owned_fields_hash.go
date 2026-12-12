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
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"github.com/cespare/xxhash/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// ownedFieldsHash returns a hash of the fields that manager owns with
// server-side apply in obj. The hash has two parts:
//   - The fieldsV1 of the managedFields entry of manager. This part shows
//     which fields manager owns.
//   - The live values of the metadata fields that this entry owns: the
//     labels, the annotations, the finalizers, and the owner references.
//     For a finalizer, the hash shows only whether the finalizer is in the
//     list. For an owner reference, the hash contains apiVersion, kind,
//     name, controller, and blockOwnerDeletion. The function finds the owner
//     reference by its UID. Other finalizers and owner references, and the
//     order of the lists, do not change the hash.
//
// The function returns 0 if obj does not have such a managedFields entry.
//
// A change of a label, an annotation, a finalizer or an owner reference does
// not change metadata.generation. Thus cacheEntryMatches cannot use the
// generation to find such a change. If another client changes or removes a
// field that Metacontroller applied, the API server usually removes this
// field from the managedFields entry of Metacontroller. A status write or a
// field of another field manager does not change this entry.
//
// A mutating admission webhook can change a metadata field that
// Metacontroller owns during the update of another client. For example, it
// can remove a finalizer or change blockOwnerDeletion of an owner reference.
// Then the API server can keep the field in the entry of Metacontroller. The
// values part of the hash finds such a change. The hash does not contain the
// spec. A change of the spec changes the generation. For a kind without a
// generation, cacheEntryMatches uses the resourceVersion.
//
// ServerSideApply.Apply stores the hash of the object that the API server
// returns after the apply. If a webhook changes an owned label during this
// apply, the stored hash contains the value of the webhook. Thus the next
// sync does not apply again because of this change.
//
// The check uses the managedFields of the child in the informer cache. If the
// informer removes the managedFields, the hash is always 0 and the check does
// not find a change.
func ownedFieldsHash(obj *unstructured.Unstructured, manager string) uint64 {
	if obj == nil {
		return 0
	}
	for _, entry := range obj.GetManagedFields() {
		if entry.Manager == manager && entry.Operation == metav1.ManagedFieldsOperationApply &&
			entry.Subresource == "" && entry.FieldsV1 != nil {
			raw := entry.FieldsV1.GetRawBytes()
			digest := xxhash.New()
			_, _ = digest.WriteString(strconv.Itoa(len(raw)) + ":")
			_, _ = digest.Write(raw)
			owned := ownedMetadataFields(raw)
			writeOwnedValues(digest, "labels", owned.labels, obj.GetLabels())
			writeOwnedValues(digest, "annotations", owned.annotations, obj.GetAnnotations())
			writeOwnedFinalizers(digest, owned.finalizers, obj.GetFinalizers())
			writeOwnedOwnerReferences(digest, owned.ownerUIDs, obj.GetOwnerReferences())
			return digest.Sum64()
		}
	}
	return 0
}

// ownedMetadata contains the metadata fields that a managedFields entry owns.
// Each list is sorted.
type ownedMetadata struct {
	labels      []string
	annotations []string
	finalizers  []string
	ownerUIDs   []string
}

// ownedMetadataFields returns the label keys, the annotation keys, the
// finalizers, and the owner reference UIDs in the fieldsV1 JSON of a
// managedFields entry. For example:
//
//	{"f:metadata":{"f:labels":{"f:app":{}},
//	  "f:finalizers":{"v:\"example.com/cleanup\"":{}},
//	  "f:ownerReferences":{"k:{\"uid\":\"parent-uid\"}":{}}}}
//
// If the JSON is not valid, the function returns no fields. If the JSON in
// the key of a finalizer or an owner reference is not valid, the function
// ignores this key.
func ownedMetadataFields(fieldsV1 []byte) ownedMetadata {
	var fields struct {
		Metadata struct {
			Labels          map[string]json.RawMessage `json:"f:labels"`
			Annotations     map[string]json.RawMessage `json:"f:annotations"`
			Finalizers      map[string]json.RawMessage `json:"f:finalizers"`
			OwnerReferences map[string]json.RawMessage `json:"f:ownerReferences"`
		} `json:"f:metadata"`
	}
	if err := json.Unmarshal(fieldsV1, &fields); err != nil {
		return ownedMetadata{}
	}
	return ownedMetadata{
		labels:      fieldSetKeys(fields.Metadata.Labels),
		annotations: fieldSetKeys(fields.Metadata.Annotations),
		finalizers:  finalizerKeys(fields.Metadata.Finalizers),
		ownerUIDs:   ownerReferenceKeys(fields.Metadata.OwnerReferences),
	}
}

// fieldSetKeys returns the sorted map keys of a fieldsV1 map. A map key has
// the prefix "f:". Other entries, for example ".", are not map keys.
func fieldSetKeys(set map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		if key, ok := strings.CutPrefix(k, "f:"); ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// finalizerKeys returns the sorted finalizer names of a fieldsV1 set. A
// finalizer key has the prefix "v:" and a JSON string, for example
// v:"example.com/cleanup".
func finalizerKeys(set map[string]json.RawMessage) []string {
	names := make([]string, 0, len(set))
	for k := range set {
		value, ok := strings.CutPrefix(k, "v:")
		if !ok {
			continue
		}
		var name string
		if err := json.Unmarshal([]byte(value), &name); err != nil {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ownerReferenceKeys returns the sorted owner reference UIDs of a fieldsV1
// list. An owner reference key has the prefix "k:" and a JSON object, for
// example k:{"uid":"parent-uid"}.
func ownerReferenceKeys(set map[string]json.RawMessage) []string {
	uids := make([]string, 0, len(set))
	for k := range set {
		value, ok := strings.CutPrefix(k, "k:")
		if !ok {
			continue
		}
		var key struct {
			UID string `json:"uid"`
		}
		if err := json.Unmarshal([]byte(value), &key); err != nil {
			continue
		}
		uids = append(uids, key.UID)
	}
	sort.Strings(uids)
	return uids
}

// writePart writes part to digest with the length of part before it. Thus a
// part that contains a separator cannot give the same data as other parts.
func writePart(digest *xxhash.Digest, part string) {
	_, _ = digest.WriteString(strconv.Itoa(len(part)) + ":" + part)
}

// writeOwnedValues writes the values of keys in values to digest. Each
// record has the length of each part before the part. Thus a key or a value
// that contains a separator cannot give the same data as other records. A
// missing key and a key with an empty value give different data.
func writeOwnedValues(digest *xxhash.Digest, kind string, keys []string, values map[string]string) {
	writePart(digest, kind)
	_, _ = digest.WriteString(strconv.Itoa(len(keys)) + ":")
	for _, key := range keys {
		writePart(digest, key)
		if value, ok := values[key]; ok {
			_, _ = digest.WriteString("+")
			writePart(digest, value)
		} else {
			_, _ = digest.WriteString("-")
		}
	}
}

// writeOwnedFinalizers writes to digest whether each owned finalizer is in
// the live list of finalizers.
func writeOwnedFinalizers(digest *xxhash.Digest, owned, live []string) {
	present := make(map[string]bool, len(live))
	for _, name := range live {
		present[name] = true
	}
	writePart(digest, "finalizers")
	_, _ = digest.WriteString(strconv.Itoa(len(owned)) + ":")
	for _, name := range owned {
		writePart(digest, name)
		if present[name] {
			_, _ = digest.WriteString("+")
		} else {
			_, _ = digest.WriteString("-")
		}
	}
}

// writeOwnedOwnerReferences writes to digest the live values of each owned
// owner reference. The function finds the live owner reference by its UID.
// If two live owner references have the same UID, the first one is used.
func writeOwnedOwnerReferences(digest *xxhash.Digest, ownedUIDs []string, live []metav1.OwnerReference) {
	// Add the references in reverse order. Thus the first reference with a
	// UID replaces the later ones.
	byUID := make(map[string]*metav1.OwnerReference, len(live))
	for i := len(live) - 1; i >= 0; i-- {
		byUID[string(live[i].UID)] = &live[i]
	}
	writePart(digest, "ownerReferences")
	_, _ = digest.WriteString(strconv.Itoa(len(ownedUIDs)) + ":")
	for _, uid := range ownedUIDs {
		writePart(digest, uid)
		ref, ok := byUID[uid]
		if !ok {
			_, _ = digest.WriteString("-")
			continue
		}
		_, _ = digest.WriteString("+")
		writePart(digest, ref.APIVersion)
		writePart(digest, ref.Kind)
		writePart(digest, ref.Name)
		writePart(digest, boolPointerString(ref.Controller))
		writePart(digest, boolPointerString(ref.BlockOwnerDeletion))
	}
}

// boolPointerString returns "nil", "true", or "false".
func boolPointerString(value *bool) string {
	if value == nil {
		return "nil"
	}
	return strconv.FormatBool(*value)
}
