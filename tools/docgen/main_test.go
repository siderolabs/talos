// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package main implements a tool for generating documentation for Talos API types.
package main

import (
	"path/filepath"
	"testing"
)

var sinceV114 = talosVersion{1, 14}

// This test exists mainly for easier debugging with debugger.
func TestProcessFile(t *testing.T) {
	inputFile := filepath.Join("..", "..", "pkg", "machinery", "config", "types", "v1alpha1", "v1alpha1_types.go")
	outputFile := filepath.Join(t.TempDir(), "out.go")
	schemaOutputFile := filepath.Join(t.TempDir(), "out.schema.json")
	versionTagFile := filepath.Join("..", "..", "pkg", "machinery", "gendata", "data", "tag")
	processFiles([]string{inputFile}, outputFile, schemaOutputFile, versionTagFile)
}

func TestDeprecation(t *testing.T) {
	const (
		noDoc       = "docgen:nodoc\n\nDeprecated: Use `KubeletConfig`\ninstead.\n"
		yamlComment = "description: |\n  Kernel modules to load.\n\n" +
			"Deprecated: Use \"KernelModuleConfig\" instead.\n\nexamples: []\n"
	)

	for _, test := range []struct {
		name               string
		comment            string
		expectedRest       string
		expectedDeprecated string
		expectedSince      talosVersion
	}{
		{
			name:         "NotDeprecated",
			comment:      "description: |\n  Kept.\n",
			expectedRest: "description: |\n  Kept.\n",
		},
		{
			name:               "NoDoc",
			comment:            "docgen:deprecated v1.14\n" + noDoc,
			expectedRest:       noDoc,
			expectedDeprecated: "Use `KubeletConfig` instead.",
			expectedSince:      sinceV114,
		},
		{
			name:               "YAML",
			comment:            "docgen:deprecated v1.14\n" + yamlComment,
			expectedRest:       yamlComment,
			expectedDeprecated: `Use \"KernelModuleConfig\" instead.`,
			expectedSince:      sinceV114,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			rest, deprecated, since := deprecation("Field", test.comment)

			if rest != test.expectedRest || deprecated != test.expectedDeprecated ||
				since != test.expectedSince {
				t.Errorf("deprecation() = %q, %q, %q; want %q, %q, %q",
					rest, deprecated, since, test.expectedRest, test.expectedDeprecated, test.expectedSince)
			}
		})
	}
}

func TestTalosVersionAfter(t *testing.T) {
	current := talosVersion{1, 15}

	for _, test := range []struct {
		a, b     talosVersion
		expected bool
	}{
		{sinceV114, current, false},
		{current, current, false},
		{talosVersion{1, 16}, current, true},
		{talosVersion{1, 51}, current, true},
		{talosVersion{2, 0}, current, true},
		{talosVersion{1, 9}, talosVersion{1, 10}, false},
	} {
		if got := test.a.After(test.b); got != test.expected {
			t.Errorf("%v.After(%v) = %v; want %v", test.a, test.b, got, test.expected)
		}
	}
}
