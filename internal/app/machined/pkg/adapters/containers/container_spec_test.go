// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers_test

import (
	"slices"
	"testing"

	"github.com/containerd/cgroups/v3/cgroup2"
	ctrdcontainers "github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	containersadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/containers"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

func TestOCISpecOptsSysfs(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name           string
		privileged     bool
		readOnlyRootFS bool
		expect         string
	}{
		{name: "privileged mounts sysfs read-write", privileged: true, expect: "rw"},
		{name: "privileged with read-only rootfs mounts sysfs read-write", privileged: true, readOnlyRootFS: true, expect: "rw"},
		{name: "restricted mounts sysfs read-only", privileged: false, readOnlyRootFS: true, expect: "ro"},
		// A writable rootfs must not make sysfs writable: only the privileged profile does.
		{name: "restricted with writable rootfs mounts sysfs read-only", privileged: false, expect: "ro"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			opts := containersadapter.ContainerSecuritySpec(&containers.ContainerSecuritySpec{
				Privileged:     tt.privileged,
				ReadOnlyRootFS: tt.readOnlyRootFS,
			}).OCISpecOpts([]string{"CAP_CHOWN"})

			spec, err := oci.GenerateSpec(namespaces.WithNamespace(t.Context(), "test"), nil, &ctrdcontainers.Container{ID: "test"}, opts...)
			require.NoError(t, err)

			idx := slices.IndexFunc(spec.Mounts, func(m specs.Mount) bool { return m.Destination == "/sys" })
			require.NotEqual(t, -1, idx, "no /sys mount in the generated spec")

			assert.Contains(t, spec.Mounts[idx].Options, tt.expect)
		})
	}
}

func TestOCISpecOptsRootfs(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name           string
		privileged     bool
		readOnlyRootFS bool
	}{
		{name: "restricted read-only", readOnlyRootFS: true},
		{name: "restricted writable"},
		{name: "privileged read-only", privileged: true, readOnlyRootFS: true},
		{name: "privileged writable", privileged: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			opts := containersadapter.ContainerSecuritySpec(&containers.ContainerSecuritySpec{
				Privileged:     tt.privileged,
				ReadOnlyRootFS: tt.readOnlyRootFS,
			}).OCISpecOpts([]string{"CAP_CHOWN"})

			spec, err := oci.GenerateSpec(namespaces.WithNamespace(t.Context(), "test"), nil, &ctrdcontainers.Container{ID: "test"}, opts...)
			require.NoError(t, err)

			require.NotNil(t, spec.Root)
			assert.Equal(t, tt.readOnlyRootFS, spec.Root.Readonly)
		})
	}
}

func TestOCISpecOpts(t *testing.T) {
	t.Parallel()

	grantable := []string{"CAP_NET_BIND_SERVICE", "CAP_CHOWN", "CAP_SETFCAP"}

	tests := []struct {
		name       string
		spec       containers.ContainerSecuritySpec
		expectOpts int
	}{
		{
			name: "privileged mode",
			spec: containers.ContainerSecuritySpec{
				Privileged: true,
			},
			expectOpts: 3,
		},
		{
			name: "restricted mode",
			spec: containers.ContainerSecuritySpec{
				Privileged: false,
			},
			expectOpts: 1,
		},
		{
			name: "restricted mode with read-only rootfs",
			spec: containers.ContainerSecuritySpec{
				Privileged:     false,
				ReadOnlyRootFS: true,
			},
			expectOpts: 2,
		},
		{
			name: "privileged mode with read-only rootfs",
			spec: containers.ContainerSecuritySpec{
				Privileged:     true,
				ReadOnlyRootFS: true,
			},
			expectOpts: 4,
		},
		{
			name: "drop capabilities",
			spec: containers.ContainerSecuritySpec{
				CapabilitiesDrop: []string{"NET_RAW"},
			},
			expectOpts: 2,
		},
		{
			name: "drop all capabilities",
			spec: containers.ContainerSecuritySpec{
				CapabilitiesDrop: []string{"ALL"},
			},
			expectOpts: 2,
		},
		{
			name: "add capabilities",
			spec: containers.ContainerSecuritySpec{
				CapabilitiesAdd: []string{"NET_BIND_SERVICE", "CHOWN"},
			},
			expectOpts: 2,
		},
		{
			name: "drop and add capabilities",
			spec: containers.ContainerSecuritySpec{
				CapabilitiesDrop: []string{"NET_RAW", "SETFCAP"},
				CapabilitiesAdd:  []string{"NET_BIND_SERVICE"},
			},
			expectOpts: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			opts := containersadapter.ContainerSecuritySpec(&tt.spec).OCISpecOpts(grantable)
			assert.Equal(t, tt.expectOpts, len(opts))
		})
	}
}

func TestPrefixCapabilities(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    []string
		expected []string
	}{
		{
			input:    []string{},
			expected: []string{},
		},
		{
			input:    []string{"NET_BIND_SERVICE"},
			expected: []string{"CAP_NET_BIND_SERVICE"},
		},
		{
			input:    []string{"CHOWN", "SETFCAP", "NET_RAW"},
			expected: []string{"CAP_CHOWN", "CAP_SETFCAP", "CAP_NET_RAW"},
		},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			t.Parallel()

			result := containersadapter.PrefixCapabilities(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestCgroupResources(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		spec         containers.ContainerResourcesSpec
		expectMemory bool
		expectMax    *int64
		expectSwap   *int64
		// expectWeight is the cpu.weight; a container without a CPU limit gets the minimum.
		expectWeight uint64
		expectCPUMax cgroup2.CPUMax
	}{
		{
			name:         "no limits",
			expectWeight: 1,
		},
		{
			name:         "cpu only",
			spec:         containers.ContainerResourcesSpec{CPULimit: 1000},
			expectWeight: 39,
			expectCPUMax: "100000 100000",
		},
		{
			name:         "cpu below one share",
			spec:         containers.ContainerResourcesSpec{CPULimit: 1},
			expectWeight: 1,
			expectCPUMax: "100 100000",
		},
		{
			name:         "memory only",
			spec:         containers.ContainerResourcesSpec{MemoryLimit: 1 << 29},
			expectMemory: true,
			expectWeight: 1,
			expectMax:    new(int64(1 << 29)),
		},
		{
			// The swap ceiling needs no memory ceiling to go with it.
			name:         "swap only",
			spec:         containers.ContainerResourcesSpec{SwapLimit: new(uint64(0))},
			expectMemory: true,
			expectWeight: 1,
			expectSwap:   new(int64(0)),
		},
		{
			name:         "memory and swap",
			spec:         containers.ContainerResourcesSpec{MemoryLimit: 1 << 29, SwapLimit: new(uint64(1 << 28))},
			expectMemory: true,
			expectWeight: 1,
			expectMax:    new(int64(1 << 29)),
			expectSwap:   new(int64(1 << 28)),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resources := containersadapter.ContainerResourcesSpec(&tt.spec).CgroupResources()

			if assert.NotNil(t, resources.CPU) && assert.NotNil(t, resources.CPU.Weight) {
				assert.Equal(t, tt.expectWeight, *resources.CPU.Weight)
				assert.Equal(t, tt.expectCPUMax, resources.CPU.Max)
			}

			if !tt.expectMemory {
				assert.Nil(t, resources.Memory)

				return
			}

			if assert.NotNil(t, resources.Memory) {
				assert.Equal(t, tt.expectMax, resources.Memory.Max)
				assert.Equal(t, tt.expectSwap, resources.Memory.Swap)
			}
		})
	}
}
