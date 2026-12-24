// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jsimonetti/rtnetlink/v2"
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
		{
			name:     "host over path",
			network:  containersres.ContainerNetworkSpec{HostNetwork: true},
			path:     "/run/netns/x",
			expected: []specs.LinuxNamespace{},
		},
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

func TestNeedsAttach(t *testing.T) {
	t.Parallel()

	const bridgeIndex, otherIndex = 10, 20

	bridge := func(kind string) *rtnetlink.LinkMessage {
		msg := &rtnetlink.LinkMessage{Index: bridgeIndex, Attributes: &rtnetlink.LinkAttributes{Name: "br0"}}

		if kind != "" {
			msg.Attributes.Info = &rtnetlink.LinkInfo{Kind: kind}
		}

		return msg
	}

	host := func(master *uint32) *rtnetlink.LinkMessage {
		return &rtnetlink.LinkMessage{Index: 1, Attributes: &rtnetlink.LinkAttributes{Name: "tc0", Master: master}}
	}

	index := func(i uint32) *uint32 { return &i }

	for _, test := range []struct {
		name   string
		host   *rtnetlink.LinkMessage
		bridge *rtnetlink.LinkMessage
		want   bool
	}{
		{name: "released port", host: host(nil), bridge: bridge(containersres.BridgeLinkKind), want: true},
		{name: "port of another master", host: host(index(otherIndex)), bridge: bridge(containersres.BridgeLinkKind), want: true},
		{name: "already attached", host: host(index(bridgeIndex)), bridge: bridge(containersres.BridgeLinkKind)},
		{name: "no host end", bridge: bridge(containersres.BridgeLinkKind)},
		{name: "no bridge", host: host(nil)},
		{name: "not a bridge", host: host(nil), bridge: bridge("dummy")},
		{name: "unknown kind", host: host(nil), bridge: bridge("")},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, needsAttach(test.host, test.bridge))
		})
	}
}
