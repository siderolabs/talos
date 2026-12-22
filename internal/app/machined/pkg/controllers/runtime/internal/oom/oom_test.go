// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package oom_test

import (
	"bufio"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime/internal/oom"
	"github.com/siderolabs/talos/internal/pkg/cgroups"
	"github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/cel/celenv"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

const expr1 = constants.DefaultOOMCgroupRankingExpression

// expr2 gives the Guaranteed class a non-zero weight so that Guaranteed pods
// (which live directly under kubepods) are ranked as OOM-kill candidates.
const expr2 = `memory_max.hasValue() ? 0.0 :
	{Besteffort: 1.0, Burstable: 0.5, Guaranteed: 1.0, Podruntime: 0.0, System: 0.0}[class] *
	   double(memory_current.orValue(0u))`

func TestCalculateScore(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		expr   string
		cgroup oom.RankedCgroup
		expect float64
	}{
		{
			name: "basic",
			expr: expr1,
			cgroup: oom.RankedCgroup{
				Class:         runtime.QoSCgroupClassBurstable,
				Path:          "/some/path",
				MemoryCurrent: cgroups.Value{Val: 42, IsSet: true},
				MemoryPeak:    cgroups.Value{Val: 50, IsSet: true},
				MemoryMax:     cgroups.Value{IsSet: true, IsMax: true},
			},
			expect: 21,
		},
	} {
		t.Run(
			test.name, func(t *testing.T) {
				t.Parallel()

				parsedExpr, err := cel.ParseDoubleExpression(test.expr, celenv.OOMCgroupScoring())
				require.NoError(t, err)

				score, err := test.cgroup.CalculateScore(&parsedExpr)
				require.NoError(t, err)

				assert.Equal(t, test.expect, score)
			},
		)
	}
}

func TestRankCgroups(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		dir    string
		expr   string
		expect map[oom.RankedCgroup]float64
	}{
		{
			name: "basic",
			dir:  "./testdata/rank1",
			expr: expr1,
			expect: map[oom.RankedCgroup]float64{
				{
					Class:         runtime.QoSCgroupClassBesteffort,
					Path:          "testdata/rank1/kubepods/besteffort/pod123",
					MemoryCurrent: cgroups.Value{Val: 222593024, IsSet: true},
					MemoryPeak:    cgroups.Value{Val: 371011584, IsSet: true},
					MemoryMax:     cgroups.Value{IsMax: true, IsSet: true},
				}: 2.22593024e+08,
				{
					Class:         runtime.QoSCgroupClassBurstable,
					Path:          "testdata/rank1/kubepods/burstable/podABC",
					MemoryCurrent: cgroups.Value{Val: 42, IsSet: true},
					MemoryPeak:    cgroups.Value{Val: 50, IsSet: true},
					MemoryMax:     cgroups.Value{IsSet: true, IsMax: true},
				}: 21,
			},
		},
		{
			// With a Guaranteed weight, the pod living directly under kubepods
			// (podapiserver) is ranked, while the besteffort/burstable class
			// cgroups are not misread as Guaranteed pods.
			name: "guaranteed",
			dir:  "./testdata/rank1",
			expr: expr2,
			expect: map[oom.RankedCgroup]float64{
				{
					Class:         runtime.QoSCgroupClassBesteffort,
					Path:          "testdata/rank1/kubepods/besteffort/pod123",
					MemoryCurrent: cgroups.Value{Val: 222593024, IsSet: true},
					MemoryPeak:    cgroups.Value{Val: 371011584, IsSet: true},
					MemoryMax:     cgroups.Value{IsMax: true, IsSet: true},
				}: 2.22593024e+08,
				{
					Class:         runtime.QoSCgroupClassBurstable,
					Path:          "testdata/rank1/kubepods/burstable/podABC",
					MemoryCurrent: cgroups.Value{Val: 42, IsSet: true},
					MemoryPeak:    cgroups.Value{Val: 50, IsSet: true},
					MemoryMax:     cgroups.Value{IsSet: true, IsMax: true},
				}: 21,
				{
					Class:         runtime.QoSCgroupClassGuaranteed,
					Path:          "testdata/rank1/kubepods/podapiserver",
					MemoryCurrent: cgroups.Value{Val: 222593024, IsSet: true},
					MemoryPeak:    cgroups.Value{Val: 222593024, IsSet: true},
					MemoryMax:     cgroups.Value{IsMax: true, IsSet: true},
				}: 2.22593024e+08,
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			logger := zap.New(nil)

			parsedExpr, err := cel.ParseDoubleExpression(test.expr, celenv.OOMCgroupScoring())
			require.NoError(t, err)

			result := oom.RankCgroups(logger, test.dir, parsedExpr)

			assert.Equal(t, test.expect, result)
		})
	}
}

func TestRankCgroupsWorkloadRoots(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	writeMemory(t, filepath.Join(root, "kubepods/besteffort/pod1"), 1024, "max")
	writeMemory(t, filepath.Join(root, "taloscontainers/ctr1"), 2048, "max")
	writeMemory(t, filepath.Join(root, "virtualmachines.partition/vm1"), 3072, "max")
	writeMemory(t, filepath.Join(root, "virtualmachines.partition/shared.partition"), 8192, "max")
	writeMemory(t, filepath.Join(root, "virtualmachines.partition/shared.partition/vm2"), 4096, "max")
	writeMemory(t, filepath.Join(root, "virtualmachines.partition/database.partition"), 8192, "max")
	writeMemory(t, filepath.Join(root, "virtualmachines.partition/database.partition/vm3"), 2048, "max")
	writeMemory(t, filepath.Join(root, "virtualmachines.partition/empty.partition"), 8192, "max")
	writeMemory(t, filepath.Join(root, "taloscontainers/ctr2.partition"), 512, "max")
	writeMemory(t, filepath.Join(root, "taloscontainers/ctr2.partition/child"), 256, "max")

	parsedExpr, err := cel.ParseDoubleExpression(expr1, celenv.OOMCgroupScoring())
	require.NoError(t, err)

	ranking := oom.RankCgroups(zap.New(nil), root, parsedExpr)

	type ranked struct {
		class runtime.QoSCgroupClass
		score float64
	}

	result := map[string]ranked{}

	for cgroup, score := range ranking {
		rel, err := filepath.Rel(root, cgroup.Path)
		require.NoError(t, err)

		result[rel] = ranked{cgroup.Class, score}
	}

	assert.Equal(t, map[string]ranked{
		"kubepods/besteffort/pod1":                         {runtime.QoSCgroupClassBesteffort, 1024},
		"taloscontainers/ctr1":                             {runtime.QoSCgroupClassBesteffort, 2048},
		"taloscontainers/ctr2.partition":                   {runtime.QoSCgroupClassBesteffort, 512},
		"virtualmachines.partition/vm1":                    {runtime.QoSCgroupClassBurstable, 1536},
		"virtualmachines.partition/shared.partition/vm2":   {runtime.QoSCgroupClassBurstable, 2048},
		"virtualmachines.partition/database.partition/vm3": {runtime.QoSCgroupClassBurstable, 1024},
	}, result)
}

func TestSelectVictim(t *testing.T) {
	t.Parallel()

	besteffortSmall := oom.RankedCgroup{Class: runtime.QoSCgroupClassBesteffort, Path: "be-small"}
	besteffortLarge := oom.RankedCgroup{Class: runtime.QoSCgroupClassBesteffort, Path: "be-large"}
	burstable := oom.RankedCgroup{Class: runtime.QoSCgroupClassBurstable, Path: "bu"}
	guaranteed := oom.RankedCgroup{Class: runtime.QoSCgroupClassGuaranteed, Path: "gu"}

	for _, test := range []struct {
		name                string
		ranking             map[oom.RankedCgroup]float64
		strictClassOrdering bool
		expectOk            bool
		expectCg            oom.RankedCgroup
		expectScore         float64
	}{
		{
			name:                "empty",
			ranking:             map[oom.RankedCgroup]float64{},
			strictClassOrdering: true,
		},
		{
			name: "all ineligible",
			ranking: map[oom.RankedCgroup]float64{
				besteffortSmall: 0,
				burstable:       0,
			},
			strictClassOrdering: true,
		},
		{
			name: "small besteffort beats large burstable",
			ranking: map[oom.RankedCgroup]float64{
				besteffortSmall: 100,
				burstable:       835,
			},
			strictClassOrdering: true,
			expectOk:            true,
			expectCg:            besteffortSmall,
			expectScore:         100,
		},
		{
			name: "largest besteffort wins within class",
			ranking: map[oom.RankedCgroup]float64{
				besteffortSmall: 100,
				besteffortLarge: 500,
				burstable:       835,
			},
			strictClassOrdering: true,
			expectOk:            true,
			expectCg:            besteffortLarge,
			expectScore:         500,
		},
		{
			name: "ineligible besteffort does not mask eligible one in same class",
			ranking: map[oom.RankedCgroup]float64{
				besteffortSmall: 0,
				besteffortLarge: 500,
			},
			strictClassOrdering: true,
			expectOk:            true,
			expectCg:            besteffortLarge,
			expectScore:         500,
		},
		{
			name: "falls through to burstable when no besteffort eligible",
			ranking: map[oom.RankedCgroup]float64{
				besteffortSmall: 0,
				burstable:       835,
				guaranteed:      0,
			},
			strictClassOrdering: true,
			expectOk:            true,
			expectCg:            burstable,
			expectScore:         835,
		},
		{
			name: "non-strict picks highest score across classes",
			ranking: map[oom.RankedCgroup]float64{
				besteffortSmall: 100,
				burstable:       835,
			},
			strictClassOrdering: false,
			expectOk:            true,
			expectCg:            burstable,
			expectScore:         835,
		},
		{
			name:                "non-strict empty",
			ranking:             map[oom.RankedCgroup]float64{},
			strictClassOrdering: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cg, score, ok := oom.SelectVictim(test.ranking, test.strictClassOrdering)
			assert.Equal(t, test.expectOk, ok)

			if test.expectOk {
				assert.Equal(t, test.expectCg, cg)
				assert.Equal(t, test.expectScore, score)
			}
		})
	}
}

func TestPopulatePsiToCtx(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name      string
		dir       string
		expectErr string
		expect    map[string]any
	}{
		//nolint:dupl
		{
			name:      "empty",
			dir:       "./testdata/empty",
			expectErr: "",
			expect: map[string]any{
				"memory_full_avg10":    0.0,
				"memory_full_avg300":   0.0,
				"memory_full_avg60":    0.0,
				"memory_full_total":    0.0,
				"memory_some_avg10":    0.0,
				"memory_some_avg300":   0.0,
				"memory_some_avg60":    0.0,
				"memory_some_total":    0.0,
				"d_memory_full_avg10":  0.0,
				"d_memory_full_avg300": 0.0,
				"d_memory_full_avg60":  0.0,
				"d_memory_full_total":  0.0,
				"d_memory_some_avg10":  0.0,
				"d_memory_some_avg300": 0.0,
				"d_memory_some_avg60":  0.0,
				"d_memory_some_total":  0.0,

				"qos_memory_some_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"qos_memory_some_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"qos_memory_some_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"qos_memory_some_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"qos_memory_full_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"qos_memory_full_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"qos_memory_full_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"qos_memory_full_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},

				"qos_memory_current": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_current": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},

				"qos_memory_peak": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_peak": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},

				"qos_memory_max": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_max": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
			},
		},
		//nolint:dupl
		{
			name:      "false",
			dir:       "./testdata/trigger-false",
			expectErr: "",
			expect: map[string]any{
				"memory_full_avg10":    2.4,
				"memory_full_avg300":   1.71,
				"memory_full_avg60":    5.16,
				"memory_full_total":    1.0654831e+07,
				"memory_some_avg10":    2.82,
				"memory_some_avg300":   1.97,
				"memory_some_avg60":    5.95,
				"memory_some_total":    1.217234e+07,
				"d_memory_full_avg10":  0.0,
				"d_memory_full_avg300": 0.0,
				"d_memory_full_avg60":  0.0,
				"d_memory_full_total":  0.0,
				"d_memory_some_avg10":  0.0,
				"d_memory_some_avg300": 0.0,
				"d_memory_some_avg60":  0.0,
				"d_memory_some_total":  0.0,

				"qos_memory_some_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 2.82,
					int(runtime.QoSCgroupClassSystem):     5.64,
				},
				"qos_memory_some_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 5.95,
					int(runtime.QoSCgroupClassSystem):     11.9,
				},
				"qos_memory_some_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 1.97,
					int(runtime.QoSCgroupClassSystem):     3.94,
				},
				"qos_memory_some_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 1.217234e+07,
					int(runtime.QoSCgroupClassSystem):     2.434468e+07,
				},
				"qos_memory_full_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 2.4,
					int(runtime.QoSCgroupClassSystem):     4.8,
				},
				"qos_memory_full_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 5.16,
					int(runtime.QoSCgroupClassSystem):     10.32,
				},
				"qos_memory_full_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 1.71,
					int(runtime.QoSCgroupClassSystem):     3.42,
				},
				"qos_memory_full_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 1.0654831e+07,
					int(runtime.QoSCgroupClassSystem):     1.0654937e+07,
				},
				"d_qos_memory_some_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},

				"qos_memory_current": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_current": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},

				"qos_memory_peak": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_peak": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},

				"qos_memory_max": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_max": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
			},
		},
		// //nolint:dupl
		{
			name:      "true",
			dir:       "./testdata/trigger-true",
			expectErr: "",
			expect: map[string]any{
				"memory_full_avg10":    14.54,
				"memory_full_avg60":    6.97,
				"memory_full_avg300":   1.82,
				"memory_full_total":    1.0654831e+07,
				"memory_some_avg10":    17.06,
				"memory_some_avg60":    8.04,
				"memory_some_avg300":   2.1,
				"memory_some_total":    1.217234e+07,
				"d_memory_full_avg10":  0.0,
				"d_memory_full_avg300": 0.0,
				"d_memory_full_avg60":  0.0,
				"d_memory_full_total":  0.0,
				"d_memory_some_avg10":  0.0,
				"d_memory_some_avg300": 0.0,
				"d_memory_some_avg60":  0.0,
				"d_memory_some_total":  0.0,

				"qos_memory_some_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 17.06,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 11.0,
					int(runtime.QoSCgroupClassPodruntime): 17.06,
					int(runtime.QoSCgroupClassSystem):     34.12,
				},
				"qos_memory_some_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 8.04,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 22.0,
					int(runtime.QoSCgroupClassPodruntime): 8.04,
					int(runtime.QoSCgroupClassSystem):     16.08,
				},
				"qos_memory_some_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 2.1,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 33.0,
					int(runtime.QoSCgroupClassPodruntime): 2.1,
					int(runtime.QoSCgroupClassSystem):     4.2,
				},
				"qos_memory_some_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 1.217234e+07,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 1100.0,
					int(runtime.QoSCgroupClassPodruntime): 1.217234e+07,
					int(runtime.QoSCgroupClassSystem):     2.434468e+07,
				},
				"qos_memory_full_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 14.54,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 55.0,
					int(runtime.QoSCgroupClassPodruntime): 14.54,
					int(runtime.QoSCgroupClassSystem):     29.08,
				},
				"qos_memory_full_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 6.97,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 66.0,
					int(runtime.QoSCgroupClassPodruntime): 6.97,
					int(runtime.QoSCgroupClassSystem):     13.94,
				},
				"qos_memory_full_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 1.82,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 77.0,
					int(runtime.QoSCgroupClassPodruntime): 1.82,
					int(runtime.QoSCgroupClassSystem):     3.64,
				},
				"qos_memory_full_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 1.0654831e+07,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 5500.0,
					int(runtime.QoSCgroupClassPodruntime): 1.0654831e+07,
					int(runtime.QoSCgroupClassSystem):     2.1309662e+07,
				},
				"d_qos_memory_some_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_some_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_avg10": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_avg60": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_avg300": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_full_total": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},

				"qos_memory_current": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_current": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},

				"qos_memory_peak": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_peak": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},

				"qos_memory_max": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
				"d_qos_memory_max": map[int]float64{
					int(runtime.QoSCgroupClassBesteffort): 0.0,
					int(runtime.QoSCgroupClassBurstable):  0.0,
					int(runtime.QoSCgroupClassGuaranteed): 0.0,
					int(runtime.QoSCgroupClassPodruntime): 0.0,
					int(runtime.QoSCgroupClassSystem):     0.0,
				},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sampler := oom.NewSampler(test.dir)

			err := sampler.Sample(500 * time.Millisecond)

			if test.expectErr == "" {
				require.NoError(t, err)
				assert.Equal(t, test.expect, sampler.EvalContext())
			} else {
				assert.ErrorContains(t, err, test.expectErr)
			}
		})
	}
}

// sampleAfterZeroInitPSI samples the cgroups from the fixture dir, after a previous sample in which the init cgroup PSI was zero.
//
// The fixture is copied, so that the init cgroup PSI can be zeroed for the previous sample.
func sampleAfterZeroInitPSI(t *testing.T, dir string) (*oom.Sampler, error) {
	t.Helper()

	root := t.TempDir()

	if _, err := os.Stat(dir); err == nil {
		require.NoError(t, os.CopyFS(root, os.DirFS(dir)))
	}

	sampler := oom.NewSampler(root)
	t.Cleanup(sampler.Close)

	initPressure := filepath.Join(root, constants.CgroupInit, "memory.pressure")

	if contents, err := os.ReadFile(initPressure); err == nil {
		require.NoError(t, os.WriteFile(initPressure, []byte(
			"some avg10=0.00 avg60=0.00 avg300=0.00 total=0\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n",
		), 0o644))

		// the error (for the broken fixtures) is reported by the next sample
		sampler.Sample(500 * time.Millisecond) //nolint:errcheck

		require.NoError(t, os.WriteFile(initPressure, contents, 0o644))
	}

	return sampler, sampler.Sample(500 * time.Millisecond)
}

func TestEvaluateTrigger(t *testing.T) {
	t.Parallel()

	triggerExpr1 := cel.MustExpression(cel.ParseBooleanExpression(
		constants.DefaultOOMTriggerExpression,
		celenv.OOMTrigger(),
	))

	for _, test := range []struct {
		name        string
		dir         string
		ctx         map[string]any
		triggerExpr cel.Expression
		expect      bool
		expectErr   string
	}{
		{
			name: "empty",
			dir:  "./testdata/empty",
			ctx: map[string]any{
				"time_since_trigger": 3 * time.Second,
			},
			triggerExpr: triggerExpr1,
			expect:      false,
			expectErr:   "",
		},
		{
			name: "cgroup-false",
			dir:  "./testdata/trigger-false",
			ctx: map[string]any{
				"time_since_trigger": 3 * time.Second,
			},
			triggerExpr: triggerExpr1,
			expect:      false,
			expectErr:   "",
		},
		{
			name: "cgroup-true-cool",
			dir:  "./testdata/trigger-true",
			ctx: map[string]any{
				"time_since_trigger": 6 * time.Second,
			},
			triggerExpr: triggerExpr1,
			expect:      true,
			expectErr:   "",
		},
		{
			name: "cgroup-true-hot",
			dir:  "./testdata/trigger-true",
			ctx: map[string]any{
				"time_since_trigger": 300 * time.Millisecond,
			},
			triggerExpr: cel.MustExpression(cel.ParseBooleanExpression(
				`memory_full_avg10 > 12.0 && time_since_trigger > duration("500ms")`,
				celenv.OOMTrigger(),
			)),
			expect:    false,
			expectErr: "",
		},
		{
			name: "cgroup-true-hot-overridden",
			dir:  "./testdata/trigger-true",
			ctx: map[string]any{
				"time_since_trigger": 300 * time.Millisecond,
			},
			triggerExpr: cel.MustExpression(cel.ParseBooleanExpression(
				`memory_full_avg10 > 12.0 && time_since_trigger > duration("250ms")`,
				celenv.OOMTrigger(),
			)),
			expect:    true,
			expectErr: "",
		},
		{
			name: "test multiply_qos",
			ctx:  map[string]any{},
			dir:  "./testdata/trigger-true",
			triggerExpr: cel.MustExpression(cel.ParseBooleanExpression(
				// 5 * 1 + 2 * -1 + 0 * 3 == 3
				`multiply_qos_vectors({Besteffort: 5.0, Burstable: 2.0, Guaranteed: 0.0, System: 1.0}, {Besteffort: 1.0, Burstable: -1.0, Guaranteed: 3.0}) == 3.0`,
				celenv.OOMTrigger(),
			)),
			expect: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sampler, err := sampleAfterZeroInitPSI(t, test.dir)

			if test.expectErr == "" {
				require.NoError(t, err)

				evalContext := sampler.EvalContext()
				maps.Copy(evalContext, test.ctx)

				trigger, err := oom.EvaluateTrigger(test.triggerExpr, evalContext)

				assert.Equal(t, test.expect, trigger)

				require.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, test.expectErr)
			}
		})
	}
}

func TestListCgroupProcs(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		dir    string
		expect []int
	}{
		{
			name:   "pod123",
			dir:    "testdata/rank1/kubepods/besteffort/pod123",
			expect: []int{1},
		},
		{
			name:   "podABC",
			dir:    "testdata/rank1/kubepods/burstable/podABC",
			expect: []int{132, 142536},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.expect, oom.ListCgroupProcs(test.dir))
		})
	}
}

// startWithArg starts a shell blocked on stdin whose command line is "sh -c echo; read -r _ sh <arg>",
// waits for it to run, and returns its PID. The process is stopped on cleanup.
func startWithArg(t *testing.T, arg string) int {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "sh", "-c", "echo; read -r _", "sh", arg)

	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)

	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)

	require.NoError(t, cmd.Start())

	t.Cleanup(func() {
		stdin.Close() //nolint:errcheck
		cmd.Wait()    //nolint:errcheck
	})

	// Start can return before the kernel has set up the new command line
	_, err = bufio.NewReader(stdout).ReadString('\n')
	require.NoError(t, err)

	return cmd.Process.Pid
}

func TestListCmdlines(t *testing.T) {
	t.Parallel()

	short := startWithArg(t, "short")

	long := strings.Repeat("a", 2*constants.ProcessCmdlineMaxBytes)
	longPID := startWithArg(t, long)

	exited := exec.CommandContext(t.Context(), "true")
	require.NoError(t, exited.Run())

	t.Run("cmdlines", func(t *testing.T) {
		t.Parallel()

		cmdlines := oom.ListCmdlines([]int{short, exited.Process.Pid, longPID})

		// the exited process is skipped, and the long command line is truncated
		assert.Equal(t, []string{
			"sh -c echo; read -r _ sh short",
			("sh -c echo; read -r _ sh " + long)[:constants.ProcessCmdlineMaxBytes],
		}, cmdlines)
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string{}, oom.ListCmdlines(nil))
	})

	t.Run("limit", func(t *testing.T) {
		t.Parallel()

		// the same PID listed many times stands in for a cgroup with many processes
		pids := slices.Repeat([]int{short}, constants.ProcessDescribeMaxCount+10)

		cmdlines := oom.ListCmdlines(pids)
		require.Len(t, cmdlines, constants.ProcessDescribeMaxCount)

		for _, cmdline := range cmdlines {
			assert.Equal(t, "sh -c echo; read -r _ sh short", cmdline)
		}
	})
}
