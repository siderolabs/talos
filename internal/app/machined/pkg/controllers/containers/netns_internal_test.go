// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"os"
	"path/filepath"
	"testing"

	specs "github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	containersres "github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

func TestHostVethName(t *testing.T) {
	t.Parallel()

	name := hostVethName("a-very-long-container-instance-id", "eth0")

	assert.Len(t, name, 15)
	assert.Equal(t, name, hostVethName("a-very-long-container-instance-id", "eth0"))
	assert.NotEqual(t, name, hostVethName("a-very-long-container-instance-id", "eth1"))
	assert.NotEqual(t, name, hostVethName("another-instance-id", "eth0"))
}

func TestHostVethAddr(t *testing.T) {
	t.Parallel()

	addr := hostVethAddr("tc0123456789abc")

	assert.Len(t, addr, 6)
	assert.Equal(t, byte(0xfe), addr[0])
	assert.Equal(t, addr, hostVethAddr("tc0123456789abc"))
}

func TestNetworkNamespaceOpt(t *testing.T) {
	t.Parallel()

	assert.Nil(t, networkNamespaceOpt(containersres.ContainerNetworkSpec{}, ""))

	for _, test := range []struct {
		name     string
		network  containersres.ContainerNetworkSpec
		path     string
		expected []specs.LinuxNamespace
	}{
		{name: "host", network: containersres.ContainerNetworkSpec{HostNetwork: true}, expected: []specs.LinuxNamespace{}},
		{name: "bridge", path: "/run/netns/x", expected: []specs.LinuxNamespace{{Type: specs.NetworkNamespace, Path: "/run/netns/x"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			spec := &specs.Spec{Linux: &specs.Linux{Namespaces: []specs.LinuxNamespace{{Type: specs.NetworkNamespace}}}}

			require.NoError(t, networkNamespaceOpt(test.network, test.path)(t.Context(), nil, nil, spec))
			assert.Equal(t, test.expected, spec.Linux.Namespaces)
		})
	}
}

// TestPinnedInterfacesOfPlainFile covers a pin left behind before its namespace was mounted on it:
// there is nothing to list, and nothing to fail on either.
func TestPinnedInterfacesOfPlainFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "pin")

	require.NoError(t, os.WriteFile(path, nil, 0o444))

	assert.Empty(t, pinnedInterfaces(path))
	assert.Empty(t, pinnedInterfaces(filepath.Join(t.TempDir(), "missing")))
}
