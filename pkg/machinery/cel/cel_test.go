// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cel_test

import (
	"fmt"
	"testing"

	"cel.dev/cel-go/common/types"
	"github.com/siderolabs/gen/optional"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"

	"github.com/siderolabs/talos/pkg/machinery/api/resource/definitions/block"
	"github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/cel/celenv"
	"github.com/siderolabs/talos/pkg/machinery/config/merge"
)

func TestCELMarshal(t *testing.T) {
	t.Parallel()

	env := celenv.DiskLocator()

	type yamlTest struct {
		Expr cel.Expression `yaml:"expr,omitempty"`
	}

	for _, test := range []struct {
		name string

		expression cel.Expression

		expectedYAML string
	}{
		{
			name: "empty",

			expectedYAML: "{}\n",
		},
		{
			name: "system disk",

			expression: cel.MustExpression(cel.ParseBooleanExpression("system_disk", env)),

			expectedYAML: "expr: system_disk\n",
		},
		{
			name: "disk size and rotational",

			expression: cel.MustExpression(cel.ParseBooleanExpression("disk.size > 1000u && !disk.rotational", env)),

			expectedYAML: "expr: disk.size > 1000u && !disk.rotational\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			yamlTest := yamlTest{
				Expr: test.expression,
			}

			yaml, err := yaml.Marshal(yamlTest)
			require.NoError(t, err)

			require.Equal(t, test.expectedYAML, string(yaml))
		})
	}
}

func TestCELMerge(t *testing.T) {
	t.Parallel()

	parse := func(t *testing.T, expression string, parsed bool) cel.Expression {
		if parsed {
			return cel.MustExpression(cel.ParseBooleanExpression(expression, celenv.DiskLocator()))
		}

		var expr cel.Expression

		require.NoError(t, expr.UnmarshalText([]byte(expression)))

		return expr
	}

	for _, exprParsed := range []bool{false, true} {
		for _, otherParsed := range []bool{false, true} {
			t.Run(fmt.Sprintf("exprParsed=%t/otherParsed=%t", exprParsed, otherParsed), func(t *testing.T) {
				t.Parallel()

				expr := parse(t, "true", exprParsed)
				other := parse(t, "false", otherParsed)

				require.NoError(t, expr.Merge(other))

				assert.Equal(t, "false", expr.String())
				require.False(t, expr.IsZero())

				result, err := expr.EvalBool(celenv.DiskLocator(), nil)
				require.NoError(t, err)
				assert.False(t, result)
			})
		}
	}
}

func TestCELMergeZero(t *testing.T) {
	t.Parallel()

	expr := cel.MustExpression(cel.ParseBooleanExpression("true", celenv.DiskLocator()))

	// zero value is skipped by the generic merge before it reaches Expression.Merge
	require.NoError(t, merge.Merge(&expr, &cel.Expression{}))

	assert.Equal(t, "true", expr.String())
	require.False(t, expr.IsZero())
}

func TestCELEvalFromYAML(t *testing.T) {
	t.Parallel()

	env := celenv.DiskLocator()

	type yamlRaw struct {
		Expr string `yaml:"expr,omitempty"`
	}

	type yamlTest struct {
		Expr cel.Expression `yaml:"expr,omitempty"`
	}

	for _, test := range []struct {
		name string

		expression string

		expected bool
	}{
		{
			name: "consts",

			expression: "1u * GiB < 2u * GiB",

			expected: true,
		},
		{
			name: "vars",

			expression: "!system_disk",

			expected: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			yamlRaw := yamlRaw{
				Expr: test.expression,
			}

			marshaled, err := yaml.Marshal(yamlRaw)
			require.NoError(t, err)

			var yamlTest yamlTest

			err = yaml.Unmarshal(marshaled, &yamlTest)
			require.NoError(t, err)

			val, err := yamlTest.Expr.EvalBool(env, map[string]any{
				"system_disk": true,
				"disk": block.DiskSpec{
					Size: 1024,
				},
			})
			require.NoError(t, err)

			assert.Equal(t, test.expected, val)
		})
	}
}

func TestCELEvalBoolPartial(t *testing.T) {
	t.Parallel()

	env := celenv.VolumeLocator()

	expr := cel.MustExpression(cel.ParseBooleanExpression(`volume.partition_label == "META" && boot_disk.orValue(true)`, env))

	for _, test := range []struct {
		name string

		values   map[string]any
		unknowns []string

		expected optional.Optional[bool]
	}{
		{
			name:     "known",
			values:   map[string]any{"volume": &block.DiscoveredVolumeSpec{PartitionLabel: "META"}, "boot_disk": types.OptionalOf(types.False)},
			expected: optional.Some(false),
		},
		{
			name:     "none",
			values:   map[string]any{"volume": &block.DiscoveredVolumeSpec{PartitionLabel: "META"}, "boot_disk": types.OptionalNone},
			expected: optional.Some(true),
		},
		{
			name:     "unknown",
			values:   map[string]any{"volume": &block.DiscoveredVolumeSpec{PartitionLabel: "META"}},
			unknowns: []string{"boot_disk", "system_disk"},
			expected: optional.None[bool](),
		},
		{
			name:     "unknown, but doesn't matter",
			values:   map[string]any{"volume": &block.DiscoveredVolumeSpec{PartitionLabel: "STATE"}},
			unknowns: []string{"boot_disk", "system_disk"},
			expected: optional.Some(false),
		},
		{
			name:     "unknown is ignored even if bound",
			values:   map[string]any{"volume": &block.DiscoveredVolumeSpec{PartitionLabel: "META"}, "boot_disk": types.OptionalOf(types.True)},
			unknowns: []string{"boot_disk"},
			expected: optional.None[bool](),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// partial and full evaluation of the same expression share no state
			for range 2 {
				val, err := expr.EvalBoolPartial(env, test.values, test.unknowns...)
				require.NoError(t, err)

				assert.Equal(t, test.expected, val)

				if v, ok := test.expected.Get(); ok {
					full, err := expr.EvalBool(env, test.values)
					require.NoError(t, err)

					assert.Equal(t, v, full)
				}
			}
		})
	}
}
