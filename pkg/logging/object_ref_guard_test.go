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

package logging

import (
	"go/ast"
	"go/constant"
	"go/types"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/packages"
)

// TestSourceCode_whenLogCallHasObjectValue_failsTest makes sure that no log
// call and no formatted message in pkg/ contains a full Kubernetes object.
// A full object can contain the data of a Secret. Use Ref(obj) instead.
func TestSourceCode_whenLogCallHasObjectValue_failsTest(t *testing.T) {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo,
		Dir: "../..",
	}
	pkgs, err := packages.Load(cfg, "./pkg/...")
	require.NoError(t, err)
	require.NotEmpty(t, pkgs)

	var findings []string
	for _, pkg := range pkgs {
		if strings.HasPrefix(pkg.PkgPath, "metacontroller/pkg/client/generated") {
			continue
		}
		for _, pkgErr := range pkg.Errors {
			t.Errorf("can't load package %s: %v", pkg.PkgPath, pkgErr)
		}
		// The go command reads the files in a subprocess. The test cache does
		// not see these reads. Stat each file, then the test cache becomes
		// invalid when a file changes.
		for _, name := range pkg.GoFiles {
			_, err := os.Stat(name)
			require.NoError(t, err)
		}
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				for _, arg := range checkedArgs(pkg.TypesInfo, call) {
					if isKubernetesObject(pkg.TypesInfo.TypeOf(arg)) {
						findings = append(findings, pkg.Fset.Position(arg.Pos()).String())
					}
				}
				return true
			})
		}
	}

	require.Empty(t, findings, "a log call or a formatted message contains a full object. Use logging.Ref(obj) instead")
}

// checkedArgs returns the arguments of call that the test must examine. These
// are the arguments of the logr.Logger methods Info, Error, and WithValues, and
// of the fmt functions.
func checkedArgs(info *types.Info, call *ast.CallExpr) []ast.Expr {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	if fn, ok := info.Uses[selector.Sel].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" {
		return withoutTypeVerbArgs(info, call.Args)
	}
	if !isLogrLogger(info.TypeOf(selector.X)) {
		return nil
	}
	switch selector.Sel.Name {
	case "Info", "WithValues", "Error":
		return call.Args
	default:
		return nil
	}
}

// withoutTypeVerbArgs removes the arguments that a %T verb writes. The %T verb
// writes only the type of a value, not the value.
func withoutTypeVerbArgs(info *types.Info, args []ast.Expr) []ast.Expr {
	for i, arg := range args {
		tv, ok := info.Types[arg]
		if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
			continue
		}
		verbs := formatVerbs(constant.StringVal(tv.Value))
		result := append([]ast.Expr{}, args[:i]...)
		for j, value := range args[i+1:] {
			if j < len(verbs) && verbs[j] == 'T' {
				continue
			}
			result = append(result, value)
		}
		return result
	}
	return args
}

// formatVerbs returns the verbs of a fmt format string in sequence.
func formatVerbs(format string) []rune {
	var verbs []rune
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		for i < len(format) && strings.ContainsRune("+-# 0123456789.*[]", rune(format[i])) {
			i++
		}
		if i < len(format) && format[i] != '%' {
			verbs = append(verbs, rune(format[i]))
		}
	}
	return verbs
}

func isLogrLogger(typ types.Type) bool {
	if typ == nil {
		return false
	}
	if ptr, ok := typ.(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	named, ok := typ.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == "github.com/go-logr/logr" && obj.Name() == "Logger"
}

// isKubernetesObject returns true if typ has the methods of runtime.Object or
// of metav1.Object.
func isKubernetesObject(typ types.Type) bool {
	if typ == nil {
		return false
	}
	return hasMethods(typ, "GetObjectKind", "DeepCopyObject") ||
		hasMethods(typ, "GetName", "GetNamespace", "GetUID", "GetLabels")
}

func hasMethods(typ types.Type, names ...string) bool {
	for _, name := range names {
		obj, _, _ := types.LookupFieldOrMethod(typ, true, nil, name)
		if _, ok := obj.(*types.Func); !ok {
			return false
		}
	}
	return true
}
