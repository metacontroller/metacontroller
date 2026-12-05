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

package framework

import (
	"context"
	"fmt"
	"sync/atomic"

	v1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/utils/ptr"

	"metacontroller/pkg/apis/metacontroller/v1alpha1"
)

// The tests of gracePeriodSeconds use a Pod as the child. The test environment
// has no kubelet. The API server removes a Pod at once only if the Pod has no
// node, or if the grace period is 0. Thus the test Pod has a node name. A
// graceful delete then keeps the Pod with a deletionTimestamp.
const (
	gracePeriodTestNodeName = "grace-period-test-node"
	// defaultPodGracePeriodSeconds is the default terminationGracePeriodSeconds
	// of a Pod.
	defaultPodGracePeriodSeconds = 30
)

// PodResourceRule is the resource rule for Pods.
func PodResourceRule() *v1alpha1.ResourceRule {
	return &v1alpha1.ResourceRule{APIVersion: "v1", Resource: "pods"}
}

// GracePeriodHook keeps the state of a test hook for gracePeriodSeconds. The
// hook returns the Pod until the test calls DropPod.
type GracePeriodHook struct {
	PodName string
	Labels  map[string]string

	dropped            atomic.Bool
	gracePeriodSeconds atomic.Pointer[int64]
}

// DropPod tells the hook to stop returning the Pod. The hook then returns the
// given grace period. Nil means that the hook does not set a grace period.
func (h *GracePeriodHook) DropPod(gracePeriodSeconds *int64) {
	h.gracePeriodSeconds.Store(gracePeriodSeconds)
	h.dropped.Store(true)
}

// Children returns the children that the hook must return.
func (h *GracePeriodHook) Children(namespace string) []*unstructured.Unstructured {
	if h.dropped.Load() {
		return []*unstructured.Unstructured{}
	}
	return []*unstructured.Unstructured{newGracePeriodTestPod(namespace, h.PodName, h.Labels)}
}

// GracePeriodSeconds returns the grace period that the hook must return.
func (h *GracePeriodHook) GracePeriodSeconds() *int64 {
	return h.gracePeriodSeconds.Load()
}

func newGracePeriodTestPod(namespace, name string, labels map[string]string) *unstructured.Unstructured {
	pod := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Pod",
		"spec": map[string]interface{}{
			"nodeName": gracePeriodTestNodeName,
			"containers": []interface{}{
				map[string]interface{}{"name": "main", "image": "busybox"},
			},
		},
	}}
	pod.SetNamespace(namespace)
	pod.SetName(name)
	pod.SetLabels(labels)
	return pod
}

// CreateGracePeriodNamespace creates the namespace for a test of
// gracePeriodSeconds. It also creates the "default" ServiceAccount, because
// the test environment has no controller that creates it, and the API server
// does not accept a Pod without it. At teardown, it force-deletes all Pods in
// the namespace.
func (f *Fixture) CreateGracePeriodNamespace(namespace string) {
	f.CreateNamespace(namespace)
	sa := &v1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: "default"}}
	if _, err := f.kubernetes.CoreV1().ServiceAccounts(namespace).Create(context.TODO(), sa, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		f.t.Fatal(err)
	}
	f.deferTeardown(func() error {
		return f.kubernetes.CoreV1().Pods(namespace).DeleteCollection(
			context.TODO(),
			metav1.DeleteOptions{GracePeriodSeconds: ptr.To[int64](0)},
			metav1.ListOptions{},
		)
	})
}

// RunGracePeriodRemovesPodAtOnce waits for the Pod. Then the hook drops the
// Pod with gracePeriodSeconds 0. It makes sure that the Pod is removed.
func (f *Fixture) RunGracePeriodRemovesPodAtOnce(namespace string, hook *GracePeriodHook) {
	f.waitForPod(namespace, hook.PodName)
	hook.DropPod(ptr.To[int64](0))
	f.waitForPodGone(namespace, hook.PodName)
}

// RunGracePeriodSetsDeletionGracePeriod waits for the Pod. Then the hook drops
// the Pod with gracePeriodSeconds 5. It makes sure that the Pod is terminating
// with a grace period of 5 seconds.
func (f *Fixture) RunGracePeriodSetsDeletionGracePeriod(namespace string, hook *GracePeriodHook) {
	f.waitForPod(namespace, hook.PodName)
	hook.DropPod(ptr.To[int64](5))
	f.waitForPodTerminating(namespace, hook.PodName, 5)
}

// RunGracePeriodShortensDelete waits for the Pod. Then the hook drops the Pod
// without gracePeriodSeconds. It makes sure that the Pod is terminating with
// the default grace period. Then the hook returns gracePeriodSeconds 0. It
// makes sure that the Pod is removed.
func (f *Fixture) RunGracePeriodShortensDelete(namespace string, hook *GracePeriodHook) {
	f.waitForPod(namespace, hook.PodName)
	hook.DropPod(nil)
	f.waitForPodTerminating(namespace, hook.PodName, defaultPodGracePeriodSeconds)
	hook.DropPod(ptr.To[int64](0))
	f.waitForPodGone(namespace, hook.PodName)
}

// RunGracePeriodFinalizeRemovesPod waits for the Pod. Then it deletes the
// parent with deleteParent. The finalize hook must drop the Pod with
// gracePeriodSeconds 0. It makes sure that the Pod is removed, and then that
// the parent is removed. getParent must return a NotFound error when the parent
// is gone.
func (f *Fixture) RunGracePeriodFinalizeRemovesPod(namespace string, hook *GracePeriodHook, deleteParent, getParent func() error) {
	f.waitForPod(namespace, hook.PodName)
	if err := deleteParent(); err != nil {
		f.t.Fatal(err)
	}
	f.waitForPodGone(namespace, hook.PodName)
	f.t.Logf("Waiting for the parent to be removed...")
	err := f.Wait(func() (bool, error) {
		err := getParent()
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
	if err != nil {
		f.t.Fatalf("the parent was not removed: %v", err)
	}
}

func (f *Fixture) waitForPod(namespace, name string) {
	f.t.Logf("Waiting for Pod %s/%s...", namespace, name)
	err := f.Wait(func() (bool, error) {
		_, err := f.kubernetes.CoreV1().Pods(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		return err == nil, err
	})
	if err != nil {
		f.t.Fatalf("Pod %s/%s was not created: %v", namespace, name, err)
	}
}

func (f *Fixture) waitForPodGone(namespace, name string) {
	f.t.Logf("Waiting for Pod %s/%s to be removed...", namespace, name)
	err := f.Wait(func() (bool, error) {
		_, err := f.kubernetes.CoreV1().Pods(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
	if err != nil {
		f.t.Fatalf("Pod %s/%s was not removed: %v", namespace, name, err)
	}
}

func (f *Fixture) waitForPodTerminating(namespace, name string, wantGracePeriodSeconds int64) {
	f.t.Logf("Waiting for Pod %s/%s to terminate with grace period %d...", namespace, name, wantGracePeriodSeconds)
	err := f.Wait(func() (bool, error) {
		pod, err := f.kubernetes.CoreV1().Pods(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		if pod.DeletionTimestamp == nil {
			return false, nil
		}
		got := pod.DeletionGracePeriodSeconds
		if got == nil || *got != wantGracePeriodSeconds {
			return false, fmt.Errorf("deletionGracePeriodSeconds is %v, want %d", ptr.Deref(got, -1), wantGracePeriodSeconds)
		}
		return true, nil
	})
	if err != nil {
		f.t.Fatalf("Pod %s/%s is not terminating with grace period %d: %v", namespace, name, wantGracePeriodSeconds, err)
	}
}
