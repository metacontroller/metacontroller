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

// Package composite_server_side_apply runs CompositeController tests with the
// server-side-apply strategy.
package composite_server_side_apply

import (
	"testing"

	"metacontroller/test/integration/framework"
)

func TestMain(m *testing.M) {
	framework.TestMainWithServerSideApply(m.Run)
}
