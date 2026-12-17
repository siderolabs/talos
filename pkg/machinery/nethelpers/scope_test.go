// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package nethelpers_test

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
)

func TestIPv6AddressScope(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		addr     string
		expected nethelpers.Scope
	}{
		{"fe80::1", nethelpers.ScopeLink},
		{"fe80::b1", nethelpers.ScopeLink},
		{"febf:ffff::1", nethelpers.ScopeLink},
		{"fec0::1", nethelpers.ScopeSite},
		{"feff::1", nethelpers.ScopeSite},
		{"fe00::1", nethelpers.ScopeGlobal},
		{"::1", nethelpers.ScopeHost},
		{"::", nethelpers.ScopeGlobal},
		{"::2", nethelpers.ScopeGlobal},
		{"::ffff:10.0.0.1", nethelpers.ScopeGlobal},
		{"fd00::1", nethelpers.ScopeGlobal},
		{"2001:db8::1", nethelpers.ScopeGlobal},
		{"ff01::1", nethelpers.ScopeHost},
		{"ff02::1", nethelpers.ScopeLink},
		{"ff12::1", nethelpers.ScopeLink},
		{"ff05::1", nethelpers.ScopeSite},
		{"ff0e::1", nethelpers.ScopeGlobal},
	} {
		t.Run(tt.addr, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, nethelpers.IPv6AddressScope(netip.MustParseAddr(tt.addr)))
		})
	}
}
