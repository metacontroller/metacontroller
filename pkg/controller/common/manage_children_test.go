/*
Copyright 2021 Metacontroller authors.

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
	"context"
	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	commonv2 "metacontroller/pkg/controller/common/api/v2"
	dynamicapply "metacontroller/pkg/dynamic/apply"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	. "metacontroller/pkg/internal/testutils/common"
	. "metacontroller/pkg/internal/testutils/dynamic/clientset"
	. "metacontroller/pkg/internal/testutils/dynamic/discovery"
	"metacontroller/pkg/logging"
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/json"
	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
)

type childUpdateOnDeleteStrategy struct{}

func (m childUpdateOnDeleteStrategy) GetMethod(string, string) v1alpha1.ChildUpdateMethod {
	return v1alpha1.ChildUpdateOnDelete
}

type childUpdateInPlaceStrategy struct{}

func (m childUpdateInPlaceStrategy) GetMethod(string, string) v1alpha1.ChildUpdateMethod {
	return v1alpha1.ChildUpdateInPlace
}

type childUpdateRecreateStrategy struct{}

func (m childUpdateRecreateStrategy) GetMethod(string, string) v1alpha1.ChildUpdateMethod {
	return v1alpha1.ChildUpdateRecreate
}

func TestRevertObjectMetaSystemFields(t *testing.T) {
	origJSON := `{
		"metadata": {
			"origMeta": "should stay gone",
			"otherMeta": "should change value",
			"creationTimestamp": "should restore orig value",
			"deletionTimestamp": "should restore orig value",
			"uid": "should bring back removed value"
		},
		"other": "should change value"
	}`
	newObjJSON := `{
		"metadata": {
			"creationTimestamp": null,
			"deletionTimestamp": "new value",
			"newMeta": "new value",
			"otherMeta": "new value",
			"selfLink": "should be removed"
		},
		"other": "new value"
	}`
	wantJSON := `{
		"metadata": {
			"otherMeta": "new value",
			"newMeta": "new value",
			"creationTimestamp": "should restore orig value",
			"deletionTimestamp": "should restore orig value",
			"uid": "should bring back removed value"
		},
		"other": "new value"
	}`

	orig := make(map[string]interface{})
	if err := json.Unmarshal([]byte(origJSON), &orig); err != nil {
		t.Fatalf("can't unmarshal orig: %v", err)
	}
	newObj := make(map[string]interface{})
	if err := json.Unmarshal([]byte(newObjJSON), &newObj); err != nil {
		t.Fatalf("can't unmarshal newObj: %v", err)
	}
	want := make(map[string]interface{})
	if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
		t.Fatalf("can't unmarshal want: %v", err)
	}

	err := revertObjectMetaSystemFields(&unstructured.Unstructured{Object: newObj}, &unstructured.Unstructured{Object: orig})
	if err != nil {
		t.Fatalf("revertObjectMetaSystemFields error: %v", err)
	}

	if got := newObj; !reflect.DeepEqual(got, want) {
		t.Logf("reflect diff: a=got, b=want:\n%s", cmp.Diff(got, want))
		t.Fatalf("revertObjectMetaSystemFields() = %#v, want %#v", got, want)
	}
}

func TestCacheEntryMatches(t *testing.T) {
	const someHash uint64 = 12345
	const someUID = "uid-abc"
	const someResourceVersion = "rv-1"
	const someGeneration int64 = 3

	const fieldManager = "metacontroller"
	ownedFields := `{"f:metadata":{"f:labels":{"f:app":{}}},"f:spec":{"f:key":{}}}`
	makeEntry := func(manager string, operation metav1.ManagedFieldsOperationType, subresource, fields string) metav1.ManagedFieldsEntry {
		return metav1.ManagedFieldsEntry{
			Manager:     manager,
			Operation:   operation,
			Subresource: subresource,
			FieldsType:  "FieldsV1",
			FieldsV1:    metav1.NewFieldsV1(fields),
		}
	}
	ownEntry := makeEntry(fieldManager, metav1.ManagedFieldsOperationApply, "", ownedFields)
	otherEntry := makeEntry("kubectl", metav1.ManagedFieldsOperationUpdate, "", `{"f:metadata":{"f:annotations":{"f:note":{}}}}`)
	makeObserved := func(uid string, generation int64, resourceVersion string, managedFields ...metav1.ManagedFieldsEntry) *unstructured.Unstructured {
		obj := NewDefaultUnstructured()
		obj.SetUID(types.UID(uid))
		obj.SetGeneration(generation)
		obj.SetResourceVersion(resourceVersion)
		obj.SetManagedFields(managedFields)
		return obj
	}
	ownedHash := ownedFieldsHash(makeObserved(someUID, someGeneration, someResourceVersion, ownEntry), fieldManager)
	metadataEntry := makeEntry(fieldManager, metav1.ManagedFieldsOperationApply, "",
		`{"f:metadata":{"f:annotations":{"f:note":{}},"f:labels":{".":{},"f:app":{}}},"f:spec":{"f:key":{}}}`)
	makeObservedWithMetadata := func(labels, annotations map[string]string) *unstructured.Unstructured {
		// A real change of the child gives a new resourceVersion.
		obj := makeObserved(someUID, someGeneration, "rv-2", metadataEntry)
		obj.SetLabels(labels)
		obj.SetAnnotations(annotations)
		return obj
	}
	metadataHash := ownedFieldsHash(makeObservedWithMetadata(
		map[string]string{"app": "desired", "other": "x"}, map[string]string{"note": "desired"}), fieldManager)
	emptyLabelHash := ownedFieldsHash(makeObservedWithMetadata(map[string]string{"app": ""}, map[string]string{"note": "desired"}), fieldManager)
	dottedEntry := makeEntry(fieldManager, metav1.ManagedFieldsOperationApply, "",
		`{"f:metadata":{"f:labels":{"f:app.kubernetes.io/name":{}}}}`)
	makeObservedWithDottedLabel := func(value string) *unstructured.Unstructured {
		// A real change of the child gives a new resourceVersion.
		obj := makeObserved(someUID, someGeneration, "rv-2", dottedEntry)
		obj.SetLabels(map[string]string{"app.kubernetes.io/name": value})
		return obj
	}
	dottedHash := ownedFieldsHash(makeObservedWithDottedLabel("desired"), fieldManager)
	entryWithOwnedHash := func(hash uint64) *lastUpdate {
		return &lastUpdate{
			hash:               someHash,
			resourcegeneration: someGeneration,
			resourceversion:    someResourceVersion,
			uid:                someUID,
			ownedFieldsHash:    hash,
		}
	}

	matchingCache := &lastUpdate{
		hash:               someHash,
		resourcegeneration: someGeneration,
		resourceversion:    someResourceVersion,
		uid:                someUID,
	}

	tests := []struct {
		name        string
		cachedEntry *lastUpdate // nil means no cache entry
		observed    *unstructured.Unstructured
		desiredHash uint64
		wantMatch   bool
	}{
		{
			name:        "no cache entry → no match",
			cachedEntry: nil,
			observed:    makeObserved(someUID, someGeneration, someResourceVersion),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name: "UID changed → no match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: someGeneration,
				resourceversion:    someResourceVersion,
				uid:                "old-uid",
			},
			observed:    makeObserved(someUID, someGeneration, someResourceVersion),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name: "desired hash changed → no match",
			cachedEntry: &lastUpdate{
				hash:               99999,
				resourcegeneration: someGeneration,
				resourceversion:    someResourceVersion,
				uid:                someUID,
			},
			observed:    makeObserved(someUID, someGeneration, someResourceVersion),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name: "generation is 0 and resourceVersion changed → no match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: 0,
				resourceversion:    "rv-old",
				uid:                someUID,
			},
			observed:    makeObserved(someUID, 0, someResourceVersion),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name: "generation changed → no match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: 1,
				resourceversion:    someResourceVersion,
				uid:                someUID,
			},
			observed:    makeObserved(someUID, someGeneration, someResourceVersion),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name:        "all fields match (generation > 0) → match",
			cachedEntry: matchingCache,
			observed:    makeObserved(someUID, someGeneration, someResourceVersion),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name: "generation is 0 and resourceVersion matches → match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: 0,
				resourceversion:    someResourceVersion,
				uid:                someUID,
			},
			observed:    makeObserved(someUID, 0, someResourceVersion),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name: "generation is not changed, but resourceVersion changed → match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: someGeneration,
				resourceversion:    "rv-old",
				uid:                someUID,
			},
			observed:    makeObserved(someUID, someGeneration, someResourceVersion),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name: "another client took over a field of our apply entry → no match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: someGeneration,
				resourceversion:    someResourceVersion,
				uid:                someUID,
				ownedFieldsHash:    ownedHash,
			},
			observed: makeObserved(someUID, someGeneration, "rv-2",
				makeEntry(fieldManager, metav1.ManagedFieldsOperationApply, "", `{"f:spec":{"f:key":{}}}`),
				makeEntry("kubectl", metav1.ManagedFieldsOperationUpdate, "", `{"f:metadata":{"f:labels":{"f:app":{}}}}`)),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name: "our apply entry was removed → no match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: someGeneration,
				resourceversion:    someResourceVersion,
				uid:                someUID,
				ownedFieldsHash:    ownedHash,
			},
			observed:    makeObserved(someUID, someGeneration, "rv-2", otherEntry),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name: "another manager's entry changed, our entry unchanged → match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: someGeneration,
				resourceversion:    someResourceVersion,
				uid:                someUID,
				ownedFieldsHash:    ownedHash,
			},
			observed:    makeObserved(someUID, someGeneration, "rv-2", ownEntry, otherEntry),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name: "resourceVersion changed, same generation, our entry unchanged → match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: someGeneration,
				resourceversion:    "rv-old",
				uid:                someUID,
				ownedFieldsHash:    ownedHash,
			},
			observed:    makeObserved(someUID, someGeneration, someResourceVersion, ownEntry),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name: "our entry missing at store and at check → match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: someGeneration,
				resourceversion:    someResourceVersion,
				uid:                someUID,
			},
			observed:    makeObserved(someUID, someGeneration, "rv-2", otherEntry),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name: "entry of our manager with Update operation or subresource is ignored → match",
			cachedEntry: &lastUpdate{
				hash:               someHash,
				resourcegeneration: someGeneration,
				resourceversion:    someResourceVersion,
				uid:                someUID,
				ownedFieldsHash:    ownedHash,
			},
			observed: makeObserved(someUID, someGeneration, "rv-2",
				makeEntry(fieldManager, metav1.ManagedFieldsOperationUpdate, "", `{"f:metadata":{"f:annotations":{"f:x":{}}}}`),
				makeEntry(fieldManager, metav1.ManagedFieldsOperationApply, "status", `{"f:status":{"f:ready":{}}}`),
				ownEntry),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name:        "value of an owned label changed, same managedFields → no match",
			cachedEntry: entryWithOwnedHash(metadataHash),
			observed: makeObservedWithMetadata(
				map[string]string{"app": "webhook", "other": "x"}, map[string]string{"note": "desired"}),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name:        "value of a label that we do not own changed → match",
			cachedEntry: entryWithOwnedHash(metadataHash),
			observed: makeObservedWithMetadata(
				map[string]string{"app": "desired", "other": "y"}, map[string]string{"note": "desired"}),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name:        "value of an owned annotation changed, same managedFields → no match",
			cachedEntry: entryWithOwnedHash(metadataHash),
			observed: makeObservedWithMetadata(
				map[string]string{"app": "desired", "other": "x"}, map[string]string{"note": "webhook"}),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name:        "value of an owned label with dots and a slash changed → no match",
			cachedEntry: entryWithOwnedHash(dottedHash),
			observed:    makeObservedWithDottedLabel("webhook"),
			desiredHash: someHash,
			wantMatch:   false,
		},
		{
			name:        "owned label with dots and a slash unchanged → match",
			cachedEntry: entryWithOwnedHash(dottedHash),
			observed:    makeObservedWithDottedLabel("desired"),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name:        "entry of our manager without fieldsV1 is ignored → match",
			cachedEntry: entryWithOwnedHash(0),
			// A different resourceVersion stops the resourceVersion
			// shortcut. Thus cacheEntryMatches calculates ownedFieldsHash.
			observed: makeObserved(someUID, someGeneration, "rv-2",
				metav1.ManagedFieldsEntry{Manager: fieldManager, Operation: metav1.ManagedFieldsOperationApply}),
			desiredHash: someHash,
			wantMatch:   true,
		},
		{
			name:        "owned label with an empty value removed, same managedFields → no match",
			cachedEntry: entryWithOwnedHash(emptyLabelHash),
			observed:    makeObservedWithMetadata(nil, map[string]string{"note": "desired"}),
			desiredHash: someHash,
			wantMatch:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cacheEntryMatches(tt.cachedEntry, tt.observed, tt.desiredHash, fieldManager)
			if got != tt.wantMatch {
				t.Errorf("cacheEntryMatches() = %v, want %v", got, tt.wantMatch)
			}
		})
	}
}

func TestManageChildren(t *testing.T) {
	logging.InitLogging(&zap.Options{})
	type args struct {
		dynClient        func() *dynamicclientset.Clientset
		updateStrategy   ChildUpdateStrategy
		parent           *unstructured.Unstructured
		observedChildren commonv2.UniformObjectMap
		desiredChildren  commonv2.UniformObjectMap
	}

	unstructuredDefault := NewDefaultUnstructured()
	unstructuredDefaultList := []*unstructured.Unstructured{unstructuredDefault}
	simpleClientset := NewFakeClientsetWithResources(NewDefaultAPIResourceList())
	testResourceMap := NewFakeResourceMap(simpleClientset)
	testRestConfig := NewDefaultRestConfig()

	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "no error on successful child delete",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy: childUpdateOnDeleteStrategy{},
				parent:         unstructuredDefault,
				observedChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
				desiredChildren: nil,
			},
		},
		{
			name: "no error on child delete with not found api error",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					simpleDynClient.PrependReactor("delete", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewNotFound(schema.GroupResource{
							Group:    TestGroup,
							Resource: TestResource,
						}, TestName)
					})
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy: childUpdateOnDeleteStrategy{},
				parent:         unstructuredDefault,
				observedChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
				desiredChildren: nil,
			},
		},
		{
			name: "no error on child delete during recreate with not found api error",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					simpleDynClient.PrependReactor("delete", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewNotFound(schema.GroupResource{
							Group:    TestGroup,
							Resource: TestResource,
						}, TestName)
					})
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy: childUpdateRecreateStrategy{},
				parent:         unstructuredDefault,
				observedChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
				desiredChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
			},
		},
		{
			name: "error on child delete during recreate with unexpected api error",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					simpleDynClient.PrependReactor("delete", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewBadRequest("bad request")
					})
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy: childUpdateRecreateStrategy{},
				parent:         unstructuredDefault,
				observedChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
				desiredChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
			},
			wantErr: true,
		},
		{
			name: "error on child delete with unexpected api error",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					simpleDynClient.PrependReactor("delete", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewBadRequest("bad request")
					})
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy: childUpdateOnDeleteStrategy{},
				parent:         unstructuredDefault,
				observedChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
				desiredChildren: nil,
			},
			wantErr: true,
		},
		{
			name: "no error on successful child update",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy: childUpdateInPlaceStrategy{},
				parent:         unstructuredDefault,
				observedChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
				desiredChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
			},
		},
		{
			name: "no error on child update with not found api error",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					simpleDynClient.PrependReactor("update", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewNotFound(schema.GroupResource{
							Group:    TestGroup,
							Resource: TestResource,
						}, TestName)
					})
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy: childUpdateInPlaceStrategy{},
				parent:         unstructuredDefault,
				observedChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
				desiredChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
			},
		},
		{
			name: "no error on child update with conflict api error",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					simpleDynClient.PrependReactor("update", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewConflict(schema.GroupResource{
							Group:    TestGroup,
							Resource: TestResource,
						}, TestName, nil)
					})
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy: childUpdateInPlaceStrategy{},
				parent:         unstructuredDefault,
				observedChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
				desiredChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
			},
		},
		{
			name: "error on child update with unexpected api error",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					simpleDynClient.PrependReactor("update", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewBadRequest("bad request")
					})
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy: childUpdateInPlaceStrategy{},
				parent:         unstructuredDefault,
				observedChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
				desiredChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
			},
			wantErr: true,
		},
		{
			name: "no error on child create with already exists api error",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					simpleDynClient.PrependReactor("create", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewAlreadyExists(schema.GroupResource{
							Group:    TestGroup,
							Resource: TestResource,
						}, TestName)
					})
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy:   childUpdateInPlaceStrategy{},
				parent:           unstructuredDefault,
				observedChildren: nil,
				desiredChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
			},
		},
		{
			name: "error on child create with unexpected api error",
			args: args{
				dynClient: func() *dynamicclientset.Clientset {
					simpleDynClient := fake.NewSimpleDynamicClient(scheme, NewDefaultUnstructured())
					simpleDynClient.PrependReactor("create", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewBadRequest("bad request")
					})
					return NewClientset(testRestConfig, testResourceMap, simpleDynClient)
				},
				updateStrategy:   childUpdateOnDeleteStrategy{},
				parent:           unstructuredDefault,
				observedChildren: nil,
				desiredChildren: commonv2.MakeUniformObjectMap(
					unstructuredDefault,
					unstructuredDefaultList,
				),
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ManageChildren(context.TODO(), tt.args.dynClient(), tt.args.updateStrategy, tt.args.parent, tt.args.observedChildren, tt.args.desiredChildren, &ApplyOptions{Strategy: ApplyStrategyDynamicApply}, nil); (err != nil) != tt.wantErr {
				t.Errorf("ManageChildren() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func newEchoedAttachment(resourceVersion string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]interface{}{
			"name":              "attachment",
			"namespace":         "default",
			"uid":               "uid-1",
			"resourceVersion":   resourceVersion,
			"generation":        int64(1),
			"creationTimestamp": "2026-11-19T00:00:00Z",
		},
		"data":   map[string]interface{}{"key": "value"},
		"status": map[string]interface{}{"phase": "Ready"},
	}}
}

// newHookChild returns a child as a Go hook sends it. A hook that marshals a
// typed object sends creationTimestamp: null and an empty status.
func newHookChild(value string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]interface{}{
			"name":              "attachment",
			"namespace":         "default",
			"creationTimestamp": nil,
		},
		"data":   map[string]interface{}{"key": value},
		"status": map[string]interface{}{},
	}}
}

// addServerFields returns a copy of obj with the fields that the API server
// sets.
func addServerFields(t *testing.T, obj *unstructured.Unstructured, resourceVersion string) *unstructured.Unstructured {
	t.Helper()
	c := obj.DeepCopy()
	c.SetUID("uid-1")
	c.SetResourceVersion(resourceVersion)
	if err := unstructured.SetNestedField(c.Object, "2026-11-19T00:00:00Z", "metadata", "creationTimestamp"); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestApplyUpdate_whenUpdateHasSystemFieldsAndStatus_excludesThemFromLastApplied(t *testing.T) {
	observed := newEchoedAttachment("100")
	update := newEchoedAttachment("100")
	update.Object["data"] = map[string]interface{}{"key": "changed"}

	newObj, err := ApplyUpdate(observed, update)

	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}
	lastApplied, err := dynamicapply.GetLastApplied(newObj)
	if err != nil {
		t.Fatalf("GetLastApplied() error = %v", err)
	}
	for _, fieldName := range objectMetaSystemFields {
		if _, found, _ := unstructured.NestedFieldNoCopy(lastApplied, "metadata", fieldName); found {
			t.Errorf("last-applied annotation contains metadata.%s", fieldName)
		}
	}
	if _, found, _ := unstructured.NestedFieldNoCopy(lastApplied, "status"); found {
		t.Errorf("last-applied annotation contains status")
	}
	if got, _, _ := unstructured.NestedString(lastApplied, "data", "key"); got != "changed" {
		t.Errorf("last-applied data.key = %q, want %q", got, "changed")
	}
}

func TestApplyUpdate_whenCalled_doesNotChangeUpdateArgument(t *testing.T) {
	observed := newEchoedAttachment("100")
	update := newEchoedAttachment("100")
	if err := dynamicapply.SetLastApplied(update, map[string]interface{}{"data": map[string]interface{}{"key": "value"}}); err != nil {
		t.Fatal(err)
	}
	want := update.DeepCopy()

	_, err := ApplyUpdate(observed, update)

	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}
	if diff := cmp.Diff(want.UnstructuredContent(), update.UnstructuredContent()); diff != "" {
		t.Errorf("ApplyUpdate() changed the update argument (-want +got):\n%s", diff)
	}
}

// See: https://github.com/metacontroller/metacontroller/issues/1003
func TestApplyUpdate_whenHookEchoesObservedChild_converges(t *testing.T) {
	observed := newEchoedAttachment("100")
	newObj, err := ApplyUpdate(observed, observed.DeepCopy())
	if err != nil {
		t.Fatalf("first ApplyUpdate() error = %v", err)
	}
	// The API server sets a new resourceVersion after the first update.
	observed = newObj.DeepCopy()
	observed.SetResourceVersion("101")

	newObj, err = ApplyUpdate(observed, observed.DeepCopy())

	if err != nil {
		t.Fatalf("second ApplyUpdate() error = %v", err)
	}
	if diff := cmp.Diff(observed.UnstructuredContent(), newObj.UnstructuredContent()); diff != "" {
		t.Errorf("second sync found a diff, want no update (-observed +new):\n%s", diff)
	}
}

func TestApplyUpdate_whenChildIsCreatedAndHookSendsSameChild_findsNoDiff(t *testing.T) {
	desired := newHookChild("value")
	created := desired.DeepCopy()
	if err := dynamicapply.SetLastApplied(created, sanitizeLastApplied(created.UnstructuredContent())); err != nil {
		t.Fatal(err)
	}
	observed := addServerFields(t, created, "100")

	newObj, err := ApplyUpdate(observed, newHookChild("value"))

	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}
	if diff := cmp.Diff(observed.UnstructuredContent(), newObj.UnstructuredContent()); diff != "" {
		t.Errorf("sync after create found a diff, want no update (-observed +new):\n%s", diff)
	}
}

func TestApplyUpdate_whenOldAnnotationHasSystemFieldsAndHookIsUnchanged_keepsAnnotation(t *testing.T) {
	// An older Metacontroller version stored the full hook output, with
	// system fields and status.
	child := newEchoedAttachment("100")
	if err := dynamicapply.SetLastApplied(child, newEchoedAttachment("100").UnstructuredContent()); err != nil {
		t.Fatal(err)
	}
	child.SetLabels(map[string]string{"other-client": "label"})
	observed := addServerFields(t, child, "200")

	newObj, err := ApplyUpdate(observed, newEchoedAttachment("150"))

	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}
	if diff := cmp.Diff(observed.UnstructuredContent(), newObj.UnstructuredContent()); diff != "" {
		t.Errorf("sync after upgrade found a diff, want no update (-observed +new):\n%s", diff)
	}
}

func TestApplyUpdate_whenOldAnnotationHasEmptyAnnotationsAndHookOmitsThem_keepsOtherAnnotations(t *testing.T) {
	// An older Metacontroller version stored "annotations": {} when a hook
	// echoed a child that had only the last-applied annotation.
	oldLastApplied := newHookChild("value").UnstructuredContent()
	if err := unstructured.SetNestedStringMap(oldLastApplied, map[string]string{}, "metadata", "annotations"); err != nil {
		t.Fatal(err)
	}
	child := newHookChild("value")
	if err := dynamicapply.SetLastApplied(child, oldLastApplied); err != nil {
		t.Fatal(err)
	}
	annotations := child.GetAnnotations()
	annotations["other-client"] = "x"
	child.SetAnnotations(annotations)
	observed := addServerFields(t, child, "100")

	newObj, err := ApplyUpdate(observed, newHookChild("value"))

	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}
	if got := newObj.GetAnnotations()["other-client"]; got != "x" {
		t.Errorf("annotation other-client = %q, want %q", got, "x")
	}
	if diff := cmp.Diff(observed.UnstructuredContent(), newObj.UnstructuredContent()); diff != "" {
		t.Errorf("sync found a diff, want no update (-observed +new):\n%s", diff)
	}
}

func TestApplyUpdate_whenHookChangesChild_writesNewAnnotation(t *testing.T) {
	created := newHookChild("value")
	if err := dynamicapply.SetLastApplied(created, sanitizeLastApplied(created.UnstructuredContent())); err != nil {
		t.Fatal(err)
	}
	observed := addServerFields(t, created, "100")

	newObj, err := ApplyUpdate(observed, newHookChild("changed"))

	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}
	if got, _, _ := unstructured.NestedString(newObj.Object, "data", "key"); got != "changed" {
		t.Errorf("data.key = %q, want %q", got, "changed")
	}
	lastApplied, err := dynamicapply.GetLastApplied(newObj)
	if err != nil {
		t.Fatalf("GetLastApplied() error = %v", err)
	}
	if got, _, _ := unstructured.NestedString(lastApplied, "data", "key"); got != "changed" {
		t.Errorf("last-applied data.key = %q, want %q", got, "changed")
	}
}

func TestSanitizeLastApplied_whenAnnotationsAreEmpty_removesAnnotations(t *testing.T) {
	obj := newHookChild("value").UnstructuredContent()
	if err := unstructured.SetNestedStringMap(obj, map[string]string{}, "metadata", "annotations"); err != nil {
		t.Fatal(err)
	}

	got := sanitizeLastApplied(obj)

	if _, found, _ := unstructured.NestedFieldNoCopy(got, "metadata", "annotations"); found {
		t.Errorf("sanitizeLastApplied() kept an empty metadata.annotations map")
	}
	if _, found, _ := unstructured.NestedFieldNoCopy(obj, "metadata", "annotations"); !found {
		t.Errorf("sanitizeLastApplied() changed its argument")
	}
}

func TestSanitizeLastApplied_whenAnnotationsAreNotEmpty_keepsAnnotations(t *testing.T) {
	obj := newHookChild("value").UnstructuredContent()
	if err := unstructured.SetNestedStringMap(obj, map[string]string{"a": "b"}, "metadata", "annotations"); err != nil {
		t.Fatal(err)
	}

	got := sanitizeLastApplied(obj)

	if value, _, _ := unstructured.NestedString(got, "metadata", "annotations", "a"); value != "b" {
		t.Errorf("metadata.annotations.a = %q, want %q", value, "b")
	}
}
