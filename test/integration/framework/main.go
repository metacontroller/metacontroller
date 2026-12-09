/*
Copyright 2019 Google Inc.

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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"metacontroller/pkg/logging"
	"os"
	"path"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/wait"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"sigs.k8s.io/controller-runtime/pkg/manager/signals"

	"metacontroller/pkg/options"

	"k8s.io/client-go/discovery"
	"k8s.io/client-go/tools/record"

	dynamicdiscovery "metacontroller/pkg/dynamic/discovery"
	"metacontroller/pkg/server"
)

var resourceMap *dynamicdiscovery.ResourceMap

// restConfig is the configuration of the envtest kube-apiserver.
// testMain sets it.
var restConfig *rest.Config

// manifestDir is the path from the integration test binary working dir to the
// directory containing manifests to install Metacontroller.
const manifestDir = "../../../manifests/production"

// testNamespace is a namespace that testMain creates before the tests start.
const testNamespace = "test"

func init() {
	opts := zap.Options{
		Development: true,
	}
	logging.InitLogging(&opts)
}

func defaultConfiguration() *options.Configuration {
	return &options.Configuration{
		DiscoveryInterval: 500 * time.Millisecond,
		InformerRelist:    30 * time.Minute,
		Workers:           5,
		CorrelatorOptions: record.CorrelatorOptions{},
	}
}

// TestMain starts an envtest control plane (etcd and kube-apiserver) and
// metacontroller before running tests.
func TestMain(tests func() int) {
	configuration := defaultConfiguration()
	if err := testMain(tests, *configuration); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// TestMainWithTargetLabelSelector starts an envtest control plane and
// metacontroller with a target-label-selector before running tests.
func TestMainWithTargetLabelSelector(tests func() int) {
	configuration := defaultConfiguration()
	configuration.TargetLabelSelector = "foo=bar"
	if err := testMain(tests, *configuration); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// TestMainWithServerSideApply starts an envtest control plane and
// metacontroller with the server-side-apply strategy before running tests.
func TestMainWithServerSideApply(tests func() int) {
	configuration := defaultConfiguration()
	configuration.ApplyStrategy = "server-side-apply"
	configuration.SsaFieldManager = "metacontroller"
	if err := testMain(tests, *configuration); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// ApiserverConfig returns a rest.Config to connect to the test instance.
func ApiserverConfig() *rest.Config {
	return rest.CopyConfig(restConfig)
}

func testMain(tests func() int, configuration options.Configuration) error {
	// envtest finds the etcd and kube-apiserver binaries through the
	// KUBEBUILDER_ASSETS environment variable. "make test-setup" downloads them.
	testEnv := &envtest.Environment{
		CRDInstallOptions: envtest.CRDInstallOptions{
			Paths: []string{path.Join(manifestDir, "metacontroller-crds-v1.yaml")},
		},
		ErrorIfCRDPathMissing: true,
	}
	cfg, err := testEnv.Start()
	// The deferred call and the manager goroutine can both stop envtest.
	// The sync.Once makes sure that envtest stops only one time.
	var stopOnce sync.Once
	stopTestEnv := func() {
		stopOnce.Do(func() {
			if err := testEnv.Stop(); err != nil {
				logging.Logger.Error(err, "Cannot stop envtest")
			}
		})
	}
	// Start can fail after etcd and kube-apiserver already started.
	// Stop is safe for components that did not start.
	// Register it before the error check, so that no process keeps running.
	defer stopTestEnv()
	if err != nil {
		return fmt.Errorf("cannot run integration tests: unable to start envtest (missing etcd or kube-apiserver binaries is one possible cause: run make test-setup and set KUBEBUILDER_ASSETS): %w", err)
	}
	restConfig = cfg
	logging.Logger.Info("Kube-apiserver started", "url", cfg.Host)

	c, err := client.New(ApiserverConfig(), client.Options{})
	if err != nil {
		return fmt.Errorf("cannot create a client: %w", err)
	}
	ctx := context.Background()

	if err := c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testNamespace}}); err != nil {
		return fmt.Errorf("cannot create test namespace: %w", err)
	}
	// Create Metacontroller Namespace.
	if err := createFromManifest(ctx, c, path.Join(manifestDir, "metacontroller-namespace.yaml")); err != nil {
		return fmt.Errorf("cannot install metacontroller namespace: %w", err)
	}
	// Install Metacontroller RBAC.
	if err := createFromManifest(ctx, c, path.Join(manifestDir, "metacontroller-rbac.yaml")); err != nil {
		return fmt.Errorf("cannot install metacontroller RBAC: %w", err)
	}

	// In this integration test environment, there are no Nodes, so the
	// metacontroller StatefulSet will not actually run anything.
	// Instead, we start the Metacontroller server locally inside the test binary,
	// since that's part of the code under test.
	// The tests do not read metrics. The value "0" disables the metrics
	// server. Thus the server does not need a free port.
	configuration.MetricsEndpoint = "0"
	configuration.RestConfig = ApiserverConfig()
	// Envtest sets high client limits (QPS 1000, Burst 2000) on its config.
	// Use the production defaults of the --client-go-qps and --client-go-burst
	// flags. Then the server under test has the same client limits as in a cluster.
	// The helper clients of the tests keep the high limits.
	configuration.RestConfig.QPS = 5
	configuration.RestConfig.Burst = 10

	// testMain cancels this context to stop the manager before envtest stops.
	ctx, cancel := context.WithCancel(signals.SetupSignalHandler())
	defer cancel()

	mgr, err := server.New(ctx, configuration)
	if err != nil {
		return fmt.Errorf("cannot create a metacontroller server: %w", err)
	}
	mgrDone := make(chan struct{})
	go func() {
		defer close(mgrDone)
		err := mgr.Start(ctx)
		// After cancellation, an error is a part of the normal shutdown.
		if err == nil || ctx.Err() != nil {
			return
		}
		logging.Logger.Error(err, "Terminating")
		// os.Exit does not run deferred calls. Stop envtest here, so that
		// etcd and kube-apiserver do not continue to run.
		stopTestEnv()
		os.Exit(1)
	}()
	// Deferred calls run in reverse order. This call runs before
	// stopTestEnv. It stops the manager and waits until the manager returns.
	// Thus the manager does not see the kube-apiserver stop.
	defer func() {
		cancel()
		<-mgrDone
	}()

	// Periodically refresh discovery to pick up newly-installed resources.
	discoveryClient := discovery.NewDiscoveryClientForConfigOrDie(ApiserverConfig())
	resourceMap = dynamicdiscovery.NewResourceMap(discoveryClient)
	// The refresh stops when the test context is cancelled.
	resourceMap.Start(ctx, 500*time.Millisecond)
	// The first refresh runs in a goroutine. Wait for it, so that the first
	// test does not start with an empty resource map.
	if err := wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 30*time.Second, true,
		func(context.Context) (bool, error) { return resourceMap.HasSynced(), nil }); err != nil {
		return fmt.Errorf("discovery did not sync: %w", err)
	}

	// Now actually run the tests.
	if exitCode := tests(); exitCode != 0 {
		return fmt.Errorf("one or more tests failed with exit code: %v", exitCode)
	}
	return nil
}

// createFromManifest creates each object in a multi-document YAML file.
func createFromManifest(ctx context.Context, c client.Client, manifestPath string) error {
	file, err := os.Open(manifestPath)
	if err != nil {
		return err
	}
	defer file.Close()

	decoder := utilyaml.NewYAMLOrJSONDecoder(file, 4096)
	for {
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("cannot decode %s: %w", manifestPath, err)
		}
		// An empty document (for example, after a "---" line) has no content.
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			continue
		}
		// The unstructured JSON decoder keeps integers as int64.
		// A decode into a map makes all numbers float64.
		obj := &unstructured.Unstructured{}
		if err := obj.UnmarshalJSON(raw); err != nil {
			return fmt.Errorf("cannot decode %s: %w", manifestPath, err)
		}
		if err := c.Create(ctx, obj); err != nil {
			return fmt.Errorf("cannot create %s %s: %w", obj.GetKind(), obj.GetName(), err)
		}
	}
}
