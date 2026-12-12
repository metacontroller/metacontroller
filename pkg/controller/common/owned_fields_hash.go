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
//   - The live values of the labels and annotations that this entry owns.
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
// A mutating admission webhook can change a label or an annotation that
// Metacontroller owns during the update of another client. Then the API
// server can keep the field in the entry of Metacontroller. The values part
// of the hash finds such a change. The hash does not contain the spec. A
// change of the spec changes the generation. For a kind without a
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
			labels, annotations := ownedMetadataKeys(raw)
			writeOwnedValues(digest, "labels", labels, obj.GetLabels())
			writeOwnedValues(digest, "annotations", annotations, obj.GetAnnotations())
			return digest.Sum64()
		}
	}
	return 0
}

// ownedMetadataKeys returns the label keys and the annotation keys in the
// fieldsV1 JSON of a managedFields entry, for example
// {"f:metadata":{"f:labels":{"f:app":{}}}}. The keys are sorted. If the JSON
// is not valid, the function returns no keys.
func ownedMetadataKeys(fieldsV1 []byte) (labels, annotations []string) {
	var fields struct {
		Metadata struct {
			Labels      map[string]json.RawMessage `json:"f:labels"`
			Annotations map[string]json.RawMessage `json:"f:annotations"`
		} `json:"f:metadata"`
	}
	if err := json.Unmarshal(fieldsV1, &fields); err != nil {
		return nil, nil
	}
	return fieldSetKeys(fields.Metadata.Labels), fieldSetKeys(fields.Metadata.Annotations)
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

// writeOwnedValues writes the values of keys in values to digest. Each
// record has the length of each part before the part. Thus a key or a value
// that contains a separator cannot give the same data as other records. A
// missing key and a key with an empty value give different data.
func writeOwnedValues(digest *xxhash.Digest, kind string, keys []string, values map[string]string) {
	writePart := func(part string) {
		_, _ = digest.WriteString(strconv.Itoa(len(part)) + ":" + part)
	}
	writePart(kind)
	_, _ = digest.WriteString(strconv.Itoa(len(keys)) + ":")
	for _, key := range keys {
		writePart(key)
		if value, ok := values[key]; ok {
			_, _ = digest.WriteString("+")
			writePart(value)
		} else {
			_, _ = digest.WriteString("-")
		}
	}
}
