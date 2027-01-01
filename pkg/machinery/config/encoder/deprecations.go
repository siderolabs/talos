// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package encoder

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Deprecation is a deprecated field that a configuration sets.
type Deprecation struct {
	// Path is the field's path in the YAML document, such as .machine.kubelet.
	Path string
	// Message says what replaces the field.
	Message string
	// Since is the Talos version from which the field is deprecated.
	Since string
}

// DeprecatedFields is implemented by a struct that is hidden from the
// documentation but has deprecated fields. Only Deprecations uses it, so it
// does not change how the struct is encoded.
type DeprecatedFields interface {
	DeprecatedFields() *Doc
}

// Deprecations returns each field set in the given value whose documentation
// marks it deprecated, a field before the fields inside it. A field counts as
// set when it is not empty, by the same test the encoder uses for omitempty.
// Deprecations does not look inside a value that has no documentation.
func Deprecations(in any) []Deprecation {
	var found []Deprecation

	walkDeprecations(reflect.ValueOf(in), "", &found)

	return found
}

// walkDeprecations finds the deprecated fields set anywhere under v.
func walkDeprecations(v reflect.Value, path string, found *[]Deprecation) {
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return
		}

		v = v.Elem()
	}

	//nolint:exhaustive // no other kind can hold a documented struct
	switch v.Kind() {
	case reflect.Struct:
		structDeprecations(v, path, found)
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			walkDeprecations(v.Index(i), fmt.Sprintf("%s[%d]", path, i), found)
		}
	case reflect.Map:
		keys := v.MapKeys()

		slices.SortFunc(keys, func(a, b reflect.Value) int {
			return cmp.Compare(fmt.Sprint(a.Interface()), fmt.Sprint(b.Interface()))
		})

		for _, key := range keys {
			walkDeprecations(v.MapIndex(key), fmt.Sprintf("%s.%v", path, key.Interface()), found)
		}
	}
}

// structDeprecations finds the deprecated fields a documented struct sets.
func structDeprecations(v reflect.Value, path string, found *[]Deprecation) {
	if !v.CanInterface() {
		return
	}

	doc := deprecationDoc(v.Interface())
	if doc == nil {
		return
	}

	t := v.Type()

	for i := range v.NumField() {
		field := v.Field(i)
		if !field.CanInterface() || isEmpty(field) {
			continue
		}

		name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
		if name == "-" {
			continue
		}

		fieldPath := path
		if name != "" {
			fieldPath = path + "." + name
		}

		if d := doc.Field(i); d != nil && d.Deprecated != "" {
			*found = append(*found, Deprecation{
				Path:    fieldPath,
				Message: d.Deprecated,
				Since:   d.DeprecatedSince,
			})
		}

		walkDeprecations(field, fieldPath, found)
	}
}

// deprecationDoc returns the documentation of a struct, or only its
// deprecations when it is hidden from the documentation.
func deprecationDoc(in any) *Doc {
	if doc := getDoc(in); doc != nil {
		return doc
	}

	if hidden, ok := in.(DeprecatedFields); ok {
		return hidden.DeprecatedFields()
	}

	return nil
}
