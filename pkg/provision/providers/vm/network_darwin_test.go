// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package vm_test

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/pkg/provision/providers/vm"
)

func TestVmnetRange(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		gateway string
		cidr    string
		start   string
		end     string
	}{
		{name: "default /24", gateway: "10.5.0.1", cidr: "10.5.0.0/24", start: "10.5.0.1", end: "10.5.0.254"},
		{name: "custom /24", gateway: "10.42.0.1", cidr: "10.42.0.0/24", start: "10.42.0.1", end: "10.42.0.254"},
		{name: "/16", gateway: "172.20.0.1", cidr: "172.20.0.0/16", start: "172.20.0.1", end: "172.20.255.254"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			start, end := vm.VmnetRange(netip.MustParseAddr(tc.gateway), netip.MustParsePrefix(tc.cidr))

			assert.Equal(t, netip.MustParseAddr(tc.start), start)
			assert.Equal(t, netip.MustParseAddr(tc.end), end)
		})
	}
}
