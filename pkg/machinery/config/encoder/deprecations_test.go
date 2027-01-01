// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package encoder_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
)

const (
	useKept   = "Use `kept` instead."
	sinceV112 = "v1.12"
	sinceV113 = "v1.13"
	sinceV114 = "v1.14"
)

type deprecatedRoot struct {
	Old              *deprecatedChild            `yaml:"old,omitempty"`
	Children         []deprecatedChild           `yaml:"children,omitempty"`
	Named            map[string]*deprecatedChild `yaml:"named,omitempty"`
	DeprecatedInline `yaml:",inline"`
}

func (deprecatedRoot) Doc() *encoder.Doc {
	return &encoder.Doc{
		Fields: []encoder.Doc{
			{Deprecated: "Use `new` instead.", DeprecatedSince: sinceV114},
			{Name: "children"},
			{Name: "named"},
			{Inline: true},
		},
	}
}

type deprecatedChild struct {
	Kept    string `yaml:"kept,omitempty"`
	Retired string `yaml:"retired,omitempty"`
}

func (deprecatedChild) Doc() *encoder.Doc {
	return &encoder.Doc{
		Fields: []encoder.Doc{
			{Name: "kept"},
			{Deprecated: useKept, DeprecatedSince: sinceV113},
		},
	}
}

type deprecatedHidden struct {
	Retired string `yaml:"retired,omitempty"`
}

func (deprecatedHidden) DeprecatedFields() *encoder.Doc {
	return &encoder.Doc{
		Fields: []encoder.Doc{
			{Deprecated: useKept, DeprecatedSince: sinceV113},
		},
	}
}

type DeprecatedInline struct {
	Flag bool `yaml:"flag,omitempty"`
}

func (DeprecatedInline) Doc() *encoder.Doc {
	return &encoder.Doc{
		Fields: []encoder.Doc{
			{Deprecated: useKept, DeprecatedSince: sinceV112},
		},
	}
}

func TestDeprecations(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		in       any
		expected []encoder.Deprecation
	}{
		{
			name: "NothingSet",
			in:   &deprecatedRoot{},
		},
		{
			name: "NotDeprecated",
			in:   &deprecatedRoot{Children: []deprecatedChild{{Kept: "a"}}},
		},
		{
			name: "InsideDeprecated",
			in:   &deprecatedRoot{Old: &deprecatedChild{Retired: "a"}},
			expected: []encoder.Deprecation{
				{Path: ".old", Message: "Use `new` instead.", Since: sinceV114},
				{Path: ".old.retired", Message: useKept, Since: sinceV113},
			},
		},
		{
			name: "SliceMapAndInline",
			in: &deprecatedRoot{
				Children: []deprecatedChild{{Kept: "a"}, {Retired: "b"}},
				Named: map[string]*deprecatedChild{
					"z": {Retired: "c"},
					"a": {Retired: "d"},
				},
				Flag: true,
			},
			expected: []encoder.Deprecation{
				{Path: ".children[1].retired", Message: useKept, Since: sinceV113},
				{Path: ".named.a.retired", Message: useKept, Since: sinceV113},
				{Path: ".named.z.retired", Message: useKept, Since: sinceV113},
				{Path: ".flag", Message: useKept, Since: sinceV112},
			},
		},
		{
			name: "HiddenFromDocs",
			in:   &deprecatedHidden{Retired: "a"},
			expected: []encoder.Deprecation{
				{Path: ".retired", Message: useKept, Since: sinceV113},
			},
		},
		{
			name: "Undocumented",
			in:   &struct{ Old *deprecatedChild }{Old: &deprecatedChild{Retired: "a"}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.expected, encoder.Deprecations(test.in))
		})
	}
}
