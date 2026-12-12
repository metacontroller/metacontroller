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

// Package guard is a fixture for the guard test in pkg/logging. Each line that
// must give a finding has the comment "// want".
package guard

import (
	"fmt"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"metacontroller/pkg/logging"
)

type childMap map[string]map[string]*unstructured.Unstructured

func logCalls(logger logr.Logger, secret *corev1.Secret, child *unstructured.Unstructured, meta metav1.Object) {
	logger.Info("msg", "secret", secret)                 // want
	logger.V(4).Info("msg", "child", child)              // want
	logger.Error(nil, "msg", "parent", meta)             // want
	_ = logger.WithValues("child", *child)               // want
	logger.Info("msg", "child", logging.Ref(child))      // no finding
	logger.Info("msg", "name", secret.GetName(), "n", 1) // no finding
}

func collections(logger logr.Logger, secrets []*corev1.Secret, children childMap, refs []logging.ObjectRef) {
	logger.Info("msg", "secrets", secrets)                               // want
	logger.Info("msg", "children", children)                             // want
	logger.Info("msg", "arrays", [2]corev1.Secret{})                     // want
	logger.Info("msg", "pointer", &secrets)                              // want
	logger.Info("msg", "refs", refs)                                     // no finding
	logger.Info("msg", "refMap", map[string][]logging.ObjectRef{})       // no finding
	logger.Info("msg", "count", len(secrets), "names", []string{"name"}) // no finding
}

func methodValues(logger logr.Logger, secret *corev1.Secret) {
	info := logger.Info
	info("msg", "secret", secret) // want
	var verbose = logger.V(1).Info
	verbose("msg", "secret", secret) // want
	errorf := logger.Error
	errorf(nil, "msg", "secret", secret)       // want
	info("msg", "secret", logging.Ref(secret)) // no finding
}

func formats(secret *corev1.Secret, format string) {
	_ = fmt.Sprintf("%T", secret)                    // no finding
	_ = fmt.Errorf("%T %w", secret, fmt.Errorf("x")) // no finding
	_ = fmt.Sprintf("%v", secret)                    // want
	_ = fmt.Sprintf("%T %[1]v", secret)              // want
	_ = fmt.Sprintf("%[2]T %[1]v", 1, secret)        // no finding
	_ = fmt.Sprintf("%[2]v %[1]T", 1, secret)        // want
	_ = fmt.Sprintf("%*T %v", 3, 1, secret)          // want
	_ = fmt.Sprintf("%*v %T", 3, 1, secret)          // no finding
	_ = fmt.Sprintf("%[x]T", secret)                 // want
	_ = fmt.Sprintf(format, secret)                  // want
	_ = fmt.Sprint("%T", secret)                     // want
	_ = fmt.Sprintln(secret)                         // want
}
