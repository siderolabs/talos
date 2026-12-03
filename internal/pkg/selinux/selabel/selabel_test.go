// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package selabel_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/selinux/selabel"
)

// entries returns the labels of the directory, by their name in the manifest.
func entries(t *testing.T, directory selabel.LabelDirectory) map[string]selabel.Label {
	t.Helper()

	result := map[string]selabel.Label{}

	value := reflect.ValueOf(directory)

	for i := range value.NumField() {
		field := value.Type().Field(i)

		label, ok := reflect.TypeAssert[selabel.Label](value.Field(i))
		require.True(t, ok, "%s is not a label", field.Name)

		name := field.Tag.Get("yaml")
		require.NotEmpty(t, name, "%s has no name in the manifest", field.Name)
		require.NotContains(t, result, name, "%s is in the manifest twice", name)

		result[name] = label
	}

	return result
}

func TestLabel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "system_u:object_r:system_state_t:s0", selabel.SystemState()) //nolint:goconst
	assert.Equal(t, "system_u:system_r:init_t:s0", selabel.Init())
}

// TestGetters checks that every field of the directory has a getter of its name in getters.go, that the getter returns
// that field, and that the file holds nothing else.
func TestGetters(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "getters.go", nil, parser.SkipObjectResolution)
	require.NoError(t, err)

	getters := map[string]struct{}{}

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		require.True(t, ok, "getters.go holds a declaration which is not a getter")

		name := fn.Name.Name

		require.Nil(t, fn.Recv, "%s is a method", name)
		require.Len(t, fn.Body.List, 1, "%s is not a single return", name)

		ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
		require.True(t, ok, "%s is not a single return", name)
		require.Len(t, ret.Results, 1, "%s does not return a single value", name)

		call, ok := ret.Results[0].(*ast.CallExpr)
		require.True(t, ok, "%s does not return a label built", name)
		require.Empty(t, call.Args, "%s does not return a label built", name)

		build, ok := call.Fun.(*ast.SelectorExpr)
		require.True(t, ok, "%s does not return a label built", name)

		assert.Equal(t, "String", build.Sel.Name, "%s does not return a label built", name)

		selector, ok := build.X.(*ast.SelectorExpr)
		require.True(t, ok, "%s does not return a field of the directory", name)

		directory, ok := selector.X.(*ast.Ident)
		require.True(t, ok, "%s does not return a field of the directory", name)

		assert.Equal(t, "labels", directory.Name, "%s does not return a field of the directory", name)
		assert.Equal(t, name, selector.Sel.Name, "%s returns another field", name)

		getters[name] = struct{}{}
	}

	typ := reflect.TypeFor[selabel.LabelDirectory]()

	for field := range typ.Fields() {
		assert.Contains(t, getters, field.Name, "%s has no getter", field.Name)
	}

	assert.Len(t, getters, typ.NumField(), "a getter has no field in the directory")
}

// labelRe is the form of a label: user:role:type:level, each part a non-empty identifier.
var labelRe = regexp.MustCompile(`^[a-z0-9_]+:[a-z0-9_]+:[a-z0-9_]+:[a-z0-9_]+$`)

// TestEveryFieldBuildsALabel walks the fields of the directory and checks that each of them builds a valid label, with
// none of its four parts left empty.
func TestEveryFieldBuildsALabel(t *testing.T) {
	t.Parallel()

	value := reflect.ValueOf(selabel.Labels())

	require.NotZero(t, value.NumField())

	for i := range value.NumField() {
		name := value.Type().Field(i).Name

		label, ok := reflect.TypeAssert[selabel.Label](value.Field(i))
		require.True(t, ok, "%s is not a label", name)

		assert.Regexp(t, labelRe, label.String(), "%s does not build a valid label", name)
		assert.NotEmpty(t, label.User, "%s has no user", name)
		assert.NotEmpty(t, label.Role, "%s has no role", name)
		assert.NotEmpty(t, label.Type, "%s has no type", name)
		assert.NotEmpty(t, label.Level, "%s has no level", name)
	}
}

// TestDirectory checks that every entry of the directory is filled in, under the name of its type, and only once.
func TestDirectory(t *testing.T) {
	t.Parallel()

	types := map[string]string{}

	for name, label := range entries(t, selabel.Labels()) {
		assert.Equal(t, selabel.User, label.User, "%s", name)
		assert.Contains(t, []string{selabel.ProcessRole, selabel.FileRole}, label.Role, "%s", name)
		assert.Equal(t, selabel.Level, label.Level, "%s", name)
		assert.Equal(t, name+"_t", label.Type, "%s is not named after its type", name)

		assert.NotContains(t, types, label.Type, "%s and %s have the same type", name, types[label.Type])

		types[label.Type] = name
	}
}
