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

package composite

import (
	"context"
	"fmt"
	"metacontroller/pkg/apis/metacontroller/v1alpha1"
	"metacontroller/pkg/client/generated/clientset/internalclientset"
	mclisters "metacontroller/pkg/client/generated/lister/metacontroller/v1alpha1"
	"metacontroller/pkg/controller/common"
	"metacontroller/pkg/controller/common/customize"
	"metacontroller/pkg/controller/common/finalizer"
	composite "metacontroller/pkg/controller/composite/api/v1"
	dynamicclientset "metacontroller/pkg/dynamic/clientset"
	dynamicdiscovery "metacontroller/pkg/dynamic/discovery"
	dynamicinformer "metacontroller/pkg/dynamic/informer"
	"metacontroller/pkg/hooks"
	. "metacontroller/pkg/internal/testutils/common"
	. "metacontroller/pkg/internal/testutils/dynamic/clientset"
	. "metacontroller/pkg/internal/testutils/dynamic/discovery"
	. "metacontroller/pkg/internal/testutils/hooks"
	"metacontroller/pkg/logging"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/go-logr/logr"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	clientgotesting "k8s.io/client-go/testing"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/record"
	"k8s.io/client-go/util/workqueue"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
)

func defaultCustomizeManager() *customize.Manager {
	customizeManager, _ := customize.NewCustomizeManager(
		context.TODO(),
		"name",
		func(obj interface{}) {},
		nil,
		&NilCustomizableController{},
		&dynamicclientset.Clientset{},
		&dynamicinformer.SharedInformerFactory{},
		common.NewInformerMap(),
		common.NewGroupKindMap(),
		logging.Logger,
		common.CompositeController,
		nil,
	)
	return customizeManager
}

var defaultSyncResponse = &composite.CompositeHookResponse{
	Status:             nil,
	Children:           nil,
	ResyncAfterSeconds: 0,
	Finalized:          false,
}

func newDefaultControllerClientsAndInformers(fakeDynamicClientFn func(client *fake.FakeDynamicClient), syncCache bool) (*fake.FakeDynamicClient, *dynamicdiscovery.ResourceMap, *dynamicclientset.Clientset, *dynamicclientset.ResourceClient, *dynamicinformer.ResourceInformer) {
	gvrToListKind := map[schema.GroupVersionResource]string{
		{Group: TestGroup, Version: TestVersion, Resource: TestResource}: TestResourceList,
	}

	simpleDynClient := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), gvrToListKind, NewDefaultUnstructured())
	fakeDynamicClientFn(simpleDynClient)
	simpleClientset := NewFakeClientsetWithResources(NewDefaultAPIResourceList())
	resourceMap := NewFakeResourceMap(simpleClientset)
	restConfig := NewDefaultRestConfig()
	testClientset := NewClientset(restConfig, resourceMap, simpleDynClient)
	parentResourceClient, _ := testClientset.Resource(TestAPIVersion, TestResource)
	informerFactory := dynamicinformer.NewSharedInformerFactory(testClientset, 5*time.Minute)
	resourceInformer, _ := informerFactory.Resource(context.TODO(), TestAPIVersion, TestResource)
	stopCh := make(chan struct{})
	time.AfterFunc(1*time.Second, func() { close(stopCh) })
	if syncCache && !cache.WaitForNamedCacheSync("controllerName", stopCh, resourceInformer.Informer().HasSynced) {
		panic("could not sync resource informer cache")
	}
	return simpleDynClient, resourceMap, testClientset, parentResourceClient, resourceInformer
}

var defaultTestKey = fmt.Sprintf("%s/%s", TestNamespace, TestName)

func newDefaultCompositeController() *v1alpha1.CompositeController {
	generateSelector := true
	return &v1alpha1.CompositeController{
		TypeMeta:   metav1.TypeMeta{},
		ObjectMeta: metav1.ObjectMeta{},
		Spec: v1alpha1.CompositeControllerSpec{
			GenerateSelector: &generateSelector,
			Hooks: &v1alpha1.CompositeControllerHooks{
				Sync: &v1alpha1.Hook{
					Webhook: &v1alpha1.Webhook{
						URL:     nil,
						Timeout: nil,
						Path:    nil,
						Service: nil,
					},
				},
				Finalize: &v1alpha1.Hook{
					Webhook: &v1alpha1.Webhook{
						URL:     nil,
						Timeout: nil,
						Path:    nil,
						Service: nil,
					},
				},
			},
		},
		Status: v1alpha1.CompositeControllerStatus{},
	}
}

func Test_parentController_sync(t *testing.T) {
	logging.InitLogging(&zap.Options{})
	type fields struct {
		cc             *v1alpha1.CompositeController
		parentResource *dynamicdiscovery.APIResource
		mcClient       internalclientset.Interface
		revisionLister mclisters.ControllerRevisionLister
		doneCh         chan struct{}
		queue          workqueue.TypedRateLimitingInterface[string]
		updateStrategy updateStrategyMap
		childInformers *common.InformerMap
		numWorkers     int
		eventRecorder  record.EventRecorder
		finalizer      *finalizer.Manager
		customize      *customize.Manager
		syncHook       hooks.Hook
		finalizeHook   hooks.Hook
		logger         logr.Logger
	}
	type args struct {
		key string
	}
	tests := []struct {
		name                string
		clientsAndInformers func() (*fake.FakeDynamicClient, *dynamicdiscovery.ResourceMap, *dynamicclientset.Clientset, *dynamicclientset.ResourceClient, *dynamicinformer.ResourceInformer)
		fields              fields
		args                args
		wantErr             bool
	}{
		{
			name: "no error on successful sync",
			clientsAndInformers: func() (*fake.FakeDynamicClient, *dynamicdiscovery.ResourceMap, *dynamicclientset.Clientset, *dynamicclientset.ResourceClient, *dynamicinformer.ResourceInformer) {
				return newDefaultControllerClientsAndInformers(ListFn, true)
			},
			fields: fields{
				cc:             newDefaultCompositeController(),
				parentResource: &DefaultApiResource,
				mcClient:       nil,
				revisionLister: nil,
				doneCh:         NewCh(),
				queue:          NewDefaultWorkQueue(),
				updateStrategy: nil,
				childInformers: common.NewInformerMap(),
				numWorkers:     1,
				eventRecorder:  NewFakeRecorder(),
				finalizer:      DefaultFinalizerManager,
				customize:      defaultCustomizeManager(),
				syncHook:       NewHookExecutorStub(defaultSyncResponse),
				finalizeHook:   NewHookExecutorStub(defaultSyncResponse),
				logger:         logging.Logger,
			},
			args: args{key: defaultTestKey},
		},
		{
			name: "no error on sync with not found api error",
			clientsAndInformers: func() (*fake.FakeDynamicClient, *dynamicdiscovery.ResourceMap, *dynamicclientset.Clientset, *dynamicclientset.ResourceClient, *dynamicinformer.ResourceInformer) {
				return newDefaultControllerClientsAndInformers(NoOpFn, false)
			},
			fields: fields{
				cc:             newDefaultCompositeController(),
				parentResource: &DefaultApiResource,
				mcClient:       nil,
				revisionLister: nil,
				doneCh:         NewCh(),
				queue:          NewDefaultWorkQueue(),
				updateStrategy: nil,
				childInformers: common.NewInformerMap(),
				numWorkers:     1,
				eventRecorder:  NewFakeRecorder(),
				finalizer:      DefaultFinalizerManager,
				customize:      defaultCustomizeManager(),
				syncHook:       NewHookExecutorStub(defaultSyncResponse),
				finalizeHook:   NewHookExecutorStub(defaultSyncResponse),
				logger:         logging.Logger,
			},
			args: args{key: defaultTestKey},
		},
		{
			name: "no error on update parent with not found api error",
			clientsAndInformers: func() (*fake.FakeDynamicClient, *dynamicdiscovery.ResourceMap, *dynamicclientset.Clientset, *dynamicclientset.ResourceClient, *dynamicinformer.ResourceInformer) {
				fakeDynamicClientFn := func(fakeDynamicClient *fake.FakeDynamicClient) {
					fakeDynamicClient.PrependReactor("update", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewNotFound(schema.GroupResource{
							Group:    TestGroup,
							Resource: TestResource,
						}, TestName)
					})
				}
				return newDefaultControllerClientsAndInformers(fakeDynamicClientFn, true)
			},
			fields: fields{
				cc:             newDefaultCompositeController(),
				parentResource: &DefaultApiResource,
				mcClient:       nil,
				revisionLister: nil,
				doneCh:         NewCh(),
				queue:          NewDefaultWorkQueue(),
				updateStrategy: nil,
				childInformers: common.NewInformerMap(),
				numWorkers:     1,
				eventRecorder:  NewFakeRecorder(),
				finalizer:      DefaultFinalizerManager,
				customize:      defaultCustomizeManager(),
				syncHook:       NewHookExecutorStub(defaultSyncResponse),
				finalizeHook:   NewHookExecutorStub(defaultSyncResponse),
				logger:         logging.Logger,
			},
			args: args{key: defaultTestKey},
		},
		{
			name: "no error on update parent with conflict api error",
			clientsAndInformers: func() (*fake.FakeDynamicClient, *dynamicdiscovery.ResourceMap, *dynamicclientset.Clientset, *dynamicclientset.ResourceClient, *dynamicinformer.ResourceInformer) {
				fakeDynamicClientFn := func(fakeDynamicClient *fake.FakeDynamicClient) {
					fakeDynamicClient.PrependReactor("update", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewConflict(schema.GroupResource{
							Group:    TestGroup,
							Resource: TestResource,
						}, TestName, nil)
					})
				}
				return newDefaultControllerClientsAndInformers(fakeDynamicClientFn, true)
			},
			fields: fields{
				cc:             newDefaultCompositeController(),
				parentResource: &DefaultApiResource,
				mcClient:       nil,
				revisionLister: nil,
				doneCh:         NewCh(),
				queue:          NewDefaultWorkQueue(),
				updateStrategy: nil,
				childInformers: common.NewInformerMap(),
				numWorkers:     1,
				eventRecorder:  NewFakeRecorder(),
				finalizer:      DefaultFinalizerManager,
				customize:      defaultCustomizeManager(),
				syncHook:       NewHookExecutorStub(defaultSyncResponse),
				finalizeHook:   NewHookExecutorStub(defaultSyncResponse),
				logger:         logging.Logger,
			},
			args: args{key: defaultTestKey},
		},
		{
			name: "error on update parent status with unexpected api error",
			clientsAndInformers: func() (*fake.FakeDynamicClient, *dynamicdiscovery.ResourceMap, *dynamicclientset.Clientset, *dynamicclientset.ResourceClient, *dynamicinformer.ResourceInformer) {
				fakeDynamicClientFn := func(fakeDynamicClient *fake.FakeDynamicClient) {
					fakeDynamicClient.PrependReactor("update", "*", func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
						return true, nil, apierrors.NewBadRequest("bad request")
					})
				}
				return newDefaultControllerClientsAndInformers(fakeDynamicClientFn, true)
			},
			fields: fields{
				cc:             newDefaultCompositeController(),
				parentResource: &DefaultApiResource,
				mcClient:       nil,
				revisionLister: nil,
				doneCh:         NewCh(),
				queue:          NewDefaultWorkQueue(),
				updateStrategy: nil,
				childInformers: common.NewInformerMap(),
				numWorkers:     1,
				eventRecorder:  NewFakeRecorder(),
				finalizer:      DefaultFinalizerManager,
				customize:      defaultCustomizeManager(),
				syncHook:       NewHookExecutorStub(defaultSyncResponse),
				finalizeHook:   NewHookExecutorStub(defaultSyncResponse),
				logger:         logging.Logger,
			},
			args:    args{key: defaultTestKey},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, dynClient, parentClient, parentInformer := tt.clientsAndInformers()
			pc := &parentController{
				cc:             tt.fields.cc,
				parentResource: tt.fields.parentResource,
				mcClient:       tt.fields.mcClient,
				dynClient:      dynClient,
				parentClient:   parentClient,
				parentInformer: parentInformer,
				revisionLister: tt.fields.revisionLister,
				doneCh:         tt.fields.doneCh,
				queue:          tt.fields.queue,
				updateStrategy: tt.fields.updateStrategy,
				childInformers: tt.fields.childInformers,
				numWorkers:     tt.fields.numWorkers,
				eventRecorder:  tt.fields.eventRecorder,
				finalizer:      tt.fields.finalizer,
				customize:      tt.fields.customize,
				syncHook:       tt.fields.syncHook,
				finalizeHook:   tt.fields.finalizeHook,
				logger:         tt.fields.logger,
			}
			if err := pc.sync(context.TODO(), tt.args.key); (err != nil) != tt.wantErr {
				t.Errorf("sync() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_parentController_sync_requeue_item_when_hook_throw_TooManyRequestError(t *testing.T) {
	_, _, dynClient, parentClient, parentInformer := newDefaultControllerClientsAndInformers(ListFn, true)
	pc := &parentController{
		cc:             newDefaultCompositeController(),
		parentResource: &DefaultApiResource,
		mcClient:       nil,
		dynClient:      dynClient,
		parentClient:   parentClient,
		parentInformer: parentInformer,
		revisionLister: nil,
		doneCh:         NewCh(),
		queue:          NewDefaultWorkQueue(),
		updateStrategy: nil,
		childInformers: common.NewInformerMap(),
		numWorkers:     1,
		eventRecorder:  NewFakeRecorder(),
		finalizer:      DefaultFinalizerManager,
		customize:      defaultCustomizeManager(),
		syncHook:       NewErrorExecutorStub(&hooks.TooManyRequestError{AfterSecond: 0}),
		finalizeHook:   NewHookExecutorStub(defaultSyncResponse),
		logger:         logging.Logger,
	}

	pc.queue.Add(defaultTestKey)
	pc.processNextWorkItem(context.TODO())
	assert.Equal(t, 1, pc.queue.Len())
}

func Test_parentController_matchesParent(t *testing.T) {
	const finalizerName = "metacontroller.io/compositecontroller-test"

	selector, err := metav1.LabelSelectorAsSelector(&metav1.LabelSelector{
		MatchLabels: map[string]string{"transform": "true"},
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		selector   labels.Selector
		labels     map[string]string
		finalizers []string
		want       bool
	}{
		{
			name:     "matches selector",
			selector: selector,
			labels:   map[string]string{"transform": "true"},
			want:     true,
		},
		{
			name:     "does not match selector",
			selector: selector,
			want:     false,
		},
		{
			name:       "does not match selector but has our finalizer",
			selector:   selector,
			finalizers: []string{finalizerName},
			want:       true,
		},
		{
			name:       "does not match selector and has other finalizer",
			selector:   selector,
			finalizers: []string{"other"},
			want:       false,
		},
		{
			name:     "nil selector matches every parent",
			selector: nil,
			want:     true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pc := &parentController{
				parentSelector: tt.selector,
				finalizer:      finalizer.NewManager(finalizerName, true),
			}
			parent := &unstructured.Unstructured{}
			parent.SetLabels(tt.labels)
			parent.SetFinalizers(tt.finalizers)

			if got := pc.matchesParent(parent); got != tt.want {
				t.Errorf("matchesParent() = %v, want %v", got, tt.want)
			}
		})
	}
}

// The sync cannot reconcile a child, and the parent status update returns a
// Conflict error. Before the fix, sync returned nil. Then the work queue did
// not try the sync again, and the child error was lost.
func Test_parentController_sync_whenChildErrorAndParentConflict_returnsChildError(t *testing.T) {
	// statusConflicts counts the parent status updates that return Conflict.
	// The test must reach this branch, not the normal exit of sync.
	statusConflicts := 0
	_, _, dynClient, parentClient, parentInformer := newDefaultControllerClientsAndInformers(func(fakeDynamicClient *fake.FakeDynamicClient) {
		fakeDynamicClient.PrependReactor("update", TestResource, func(action clientgotesting.Action) (handled bool, ret runtime.Object, err error) {
			// The test resource has no status subresource, so the status
			// write is an update of the parent object.
			update, ok := action.(clientgotesting.UpdateAction)
			if !ok {
				return false, nil, nil
			}
			if obj, ok := update.GetObject().(*unstructured.Unstructured); !ok || obj.GetName() != TestName {
				return false, nil, nil
			}
			statusConflicts++
			return true, nil, apierrors.NewConflict(schema.GroupResource{
				Group:    TestGroup,
				Resource: TestResource,
			}, TestName, nil)
		})
	}, true)
	t.Cleanup(parentInformer.Close)
	queue := NewDefaultWorkQueue()
	t.Cleanup(queue.ShutDown)
	// The resource map does not know this kind, so ManageChildren returns an
	// error for this child.
	child := &unstructured.Unstructured{}
	child.SetAPIVersion("unknown.example.com/v1")
	child.SetKind("Unknown")
	child.SetName("child")
	syncResponse := &composite.CompositeHookResponse{Children: []*unstructured.Unstructured{child}}
	pc := &parentController{
		cc:             newDefaultCompositeController(),
		parentResource: &DefaultApiResource,
		dynClient:      dynClient,
		parentClient:   parentClient,
		parentInformer: parentInformer,
		doneCh:         NewCh(),
		queue:          queue,
		childInformers: common.NewInformerMap(),
		numWorkers:     1,
		eventRecorder:  NewFakeRecorder(),
		finalizer:      DefaultFinalizerManager,
		customize:      defaultCustomizeManager(),
		syncHook:       NewHookExecutorStub(syncResponse),
		finalizeHook:   NewHookExecutorStub(syncResponse),
		logger:         logging.Logger,
	}

	err := pc.sync(context.TODO(), defaultTestKey)

	if err == nil || !strings.Contains(err.Error(), "can't reconcile children") {
		t.Fatalf("expected the child error, got %v", err)
	}
	if statusConflicts == 0 {
		t.Error("expected a parent status update that returns Conflict")
	}
}
