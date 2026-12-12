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
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/packages"
)

const loadMode = packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
	packages.NeedTypes | packages.NeedTypesInfo

// TestSourceCode_whenLogCallHasObjectValue_failsTest makes sure that no log
// call and no formatted message in pkg/ contains a full Kubernetes object.
// A full object can contain the data of a Secret. Use Ref(obj) instead.
func TestSourceCode_whenLogCallHasObjectValue_failsTest(t *testing.T) {
	registerSourceTree(t, "../../pkg")
	pkgs := loadPackages(t, "../..", "./pkg/...")

	var findings []string
	for _, pkg := range pkgs {
		if strings.HasPrefix(pkg.PkgPath, "metacontroller/pkg/client/generated") {
			continue
		}
		for _, position := range findObjectValues(pkg) {
			findings = append(findings, position.String())
		}
	}

	require.Empty(t, findings, "a log call or a formatted message contains a full object. Use logging.Ref(obj) instead")
}

// TestFindObjectValues_whenFixture_findsMarkedLines examines the fixture in
// testdata/guard. Each line that must give a finding has the comment "// want".
func TestFindObjectValues_whenFixture_findsMarkedLines(t *testing.T) {
	pkgs := loadPackages(t, "testdata/guard", ".")
	require.Len(t, pkgs, 1)
	pkg := pkgs[0]

	var found []int
	for _, position := range findObjectValues(pkg) {
		found = append(found, position.Line)
	}

	require.NotEmpty(t, pkg.Syntax)
	require.Equal(t, wantLines(pkg.Fset, pkg.Syntax[0]), uniqueSorted(found))
}

func TestFormatOperands_whenFormatIsValid_returnsVerbOfEachOperand(t *testing.T) {
	tests := map[string]struct {
		format string
		want   map[int][]rune
	}{
		"sequential":       {format: "%T %v", want: map[int][]rune{0: {'T'}, 1: {'v'}}},
		"percent sign":     {format: "100%% %T", want: map[int][]rune{0: {'T'}}},
		"explicit index":   {format: "%[2]T %[1]v", want: map[int][]rune{1: {'T'}, 0: {'v'}}},
		"repeated operand": {format: "%T %[1]v", want: map[int][]rune{0: {'T', 'v'}}},
		"star width":       {format: "%*T %v", want: map[int][]rune{0: {'*'}, 1: {'T'}, 2: {'v'}}},
		"star precision":   {format: "%.*v %T", want: map[int][]rune{0: {'*'}, 1: {'v'}, 2: {'T'}}},
		"indexed star":     {format: "%[2]*[1]v", want: map[int][]rune{1: {'*'}, 0: {'v'}}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := formatOperands(test.format)

			require.True(t, ok)
			require.Equal(t, test.want, got)
		})
	}
}

func TestFormatOperands_whenIndexIsInvalid_returnsNotOK(t *testing.T) {
	for _, format := range []string{"%[x]v", "%[0]v", "%[1v"} {
		_, ok := formatOperands(format)

		require.False(t, ok, format)
	}
}

// registerSourceTree reads each directory and stats each Go file below root.
// The go command loads the packages in a subprocess, and the test cache does
// not see these reads. The reads here make the test cache invalid when a file
// changes, or when a file or a directory is added or removed.
func registerSourceTree(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		_, err = os.Stat(path)
		return err
	})
	require.NoError(t, err)
}

func loadPackages(t *testing.T, dir string, patterns ...string) []*packages.Package {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{Mode: loadMode, Dir: dir}, patterns...)
	require.NoError(t, err)
	require.NotEmpty(t, pkgs)
	for _, pkg := range pkgs {
		for _, pkgErr := range pkg.Errors {
			t.Errorf("can't load package %s: %v", pkg.PkgPath, pkgErr)
		}
	}
	return pkgs
}

// findObjectValues returns the position of each argument in pkg that gives a
// full Kubernetes object to a logger or to a fmt function.
func findObjectValues(pkg *packages.Package) []token.Position {
	info := pkg.TypesInfo
	loggerFuncs := loggerMethodVariables(info, pkg.Syntax)
	var findings []token.Position
	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			for _, arg := range checkedArgs(info, loggerFuncs, call) {
				if containsKubernetesObject(info.TypeOf(arg), map[types.Type]bool{}) {
					findings = append(findings, pkg.Fset.Position(arg.Pos()))
				}
			}
			return true
		})
	}
	return findings
}

// checkedArgs returns the arguments of call that the test must examine. These
// are the arguments of the logr.Logger methods Info, Error, and WithValues, and
// of the fmt functions.
func checkedArgs(info *types.Info, loggerFuncs map[types.Object]bool, call *ast.CallExpr) []ast.Expr {
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		if loggerFuncs[info.Uses[fun]] {
			return call.Args
		}
	case *ast.SelectorExpr:
		if isLoggerMethod(info, fun) {
			return call.Args
		}
		if fn, ok := info.Uses[fun.Sel].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" {
			return fmtValueArgs(info, fn, call.Args)
		}
	}
	return nil
}

// loggerMethodVariables returns the variables that get a method value of a
// logger, for example "info := logger.Info".
func loggerMethodVariables(info *types.Info, files []*ast.File) map[types.Object]bool {
	result := map[types.Object]bool{}
	record := func(name *ast.Ident, value ast.Expr) {
		selector, ok := ast.Unparen(value).(*ast.SelectorExpr)
		if !ok || !isLoggerMethod(info, selector) {
			return
		}
		if obj := info.ObjectOf(name); obj != nil {
			result[obj] = true
		}
	}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			switch stmt := node.(type) {
			case *ast.AssignStmt:
				if len(stmt.Lhs) != len(stmt.Rhs) {
					return true
				}
				for i, lhs := range stmt.Lhs {
					if name, ok := lhs.(*ast.Ident); ok {
						record(name, stmt.Rhs[i])
					}
				}
			case *ast.ValueSpec:
				if len(stmt.Names) != len(stmt.Values) {
					return true
				}
				for i, name := range stmt.Names {
					record(name, stmt.Values[i])
				}
			}
			return true
		})
	}
	return result
}

// isLoggerMethod returns true if selector selects the method Info, Error, or
// WithValues of a logr.Logger.
func isLoggerMethod(info *types.Info, selector *ast.SelectorExpr) bool {
	switch selector.Sel.Name {
	case "Info", "Error", "WithValues":
	default:
		return false
	}
	selection, ok := info.Selections[selector]
	if !ok || selection.Kind() != types.MethodVal {
		return false
	}
	return isLogrLogger(selection.Recv())
}

// fmtValueArgs returns the arguments of a fmt function that the function
// writes as a value. For a Printf-style function with a constant format, it
// removes the arguments that only a %T verb uses. The %T verb writes only the
// type of a value. In all other cases, it returns all arguments.
func fmtValueArgs(info *types.Info, fn *types.Func, args []ast.Expr) []ast.Expr {
	signature, ok := fn.Type().(*types.Signature)
	if !ok {
		return args
	}
	formatIndex := -1
	for i := 0; i < signature.Params().Len(); i++ {
		if signature.Params().At(i).Name() == "format" {
			formatIndex = i
		}
	}
	if formatIndex < 0 || formatIndex >= len(args) {
		return args
	}
	tv, ok := info.Types[args[formatIndex]]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return args
	}
	operands, ok := formatOperands(constant.StringVal(tv.Value))
	if !ok {
		return args
	}
	result := append([]ast.Expr{}, args[:formatIndex]...)
	for i, value := range args[formatIndex+1:] {
		if verbs, used := operands[i]; used && onlyTypeVerb(verbs) {
			continue
		}
		result = append(result, value)
	}
	return result
}

func onlyTypeVerb(verbs []rune) bool {
	for _, verb := range verbs {
		if verb != 'T' {
			return false
		}
	}
	return true
}

// formatOperands parses a fmt format string. It returns, for each operand
// index, the verbs that use the operand. The verb '*' is a width or a
// precision. It returns false if the format has an index that is not valid.
func formatOperands(format string) (map[int][]rune, bool) {
	operands := map[int][]rune{}
	operand := 0
	// readIndex reads an explicit argument index, for example "[2]".
	readIndex := func(i int) (int, bool) {
		if i >= len(format) || format[i] != '[' {
			return i, true
		}
		end := strings.IndexByte(format[i:], ']')
		if end < 0 {
			return i, false
		}
		n, err := strconv.Atoi(format[i+1 : i+end])
		if err != nil || n < 1 {
			return i, false
		}
		operand = n - 1
		return i + end + 1, true
	}
	readNumber := func(i int) int {
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			i++
		}
		return i
	}
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		for i < len(format) && strings.IndexByte("+-# 0", format[i]) >= 0 {
			i++
		}
		var ok bool
		if i, ok = readIndex(i); !ok {
			return nil, false
		}
		if i < len(format) && format[i] == '*' {
			operands[operand] = append(operands[operand], '*')
			operand++
			i++
		} else {
			i = readNumber(i)
		}
		if i < len(format) && format[i] == '.' {
			i++
			if i, ok = readIndex(i); !ok {
				return nil, false
			}
			if i < len(format) && format[i] == '*' {
				operands[operand] = append(operands[operand], '*')
				operand++
				i++
			} else {
				i = readNumber(i)
			}
		}
		if i, ok = readIndex(i); !ok {
			return nil, false
		}
		if i >= len(format) || format[i] == '%' {
			continue
		}
		operands[operand] = append(operands[operand], rune(format[i]))
		operand++
	}
	return operands, true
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

// containsKubernetesObject returns true if typ is a Kubernetes object, or a
// pointer, an array, a slice, or a map that contains Kubernetes objects.
func containsKubernetesObject(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return false
	}
	seen[typ] = true
	if isKubernetesObject(typ) {
		return true
	}
	switch underlying := typ.Underlying().(type) {
	case *types.Pointer:
		return containsKubernetesObject(underlying.Elem(), seen)
	case *types.Array:
		return containsKubernetesObject(underlying.Elem(), seen)
	case *types.Slice:
		return containsKubernetesObject(underlying.Elem(), seen)
	case *types.Map:
		return containsKubernetesObject(underlying.Key(), seen) ||
			containsKubernetesObject(underlying.Elem(), seen)
	}
	return false
}

// isKubernetesObject returns true if typ has the methods of runtime.Object or
// of metav1.Object.
func isKubernetesObject(typ types.Type) bool {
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

// wantLines returns the lines in file that have the comment "// want".
func wantLines(fset *token.FileSet, file *ast.File) []int {
	var lines []int
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if comment.Text == "// want" {
				lines = append(lines, fset.Position(comment.Pos()).Line)
			}
		}
	}
	return uniqueSorted(lines)
}

func uniqueSorted(values []int) []int {
	sort.Ints(values)
	var result []int
	for i, value := range values {
		if i == 0 || value != values[i-1] {
			result = append(result, value)
		}
	}
	return result
}
