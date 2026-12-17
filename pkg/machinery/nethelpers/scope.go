// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package nethelpers

import "net/netip"

// Scope is an address scope.
type Scope uint8

// Scope constants.
//
//structprotogen:gen_enum
const (
	ScopeGlobal  Scope = 0   // global
	ScopeSite    Scope = 200 // site
	ScopeLink    Scope = 253 // link
	ScopeHost    Scope = 254 // host
	ScopeNowhere Scope = 255 // nowhere
)

// IPv6AddressScope returns the scope the Linux kernel assigns to the IPv6 address.
//
// The kernel ignores the scope requested for an IPv6 address, and derives it
// from the address itself (see __ipv6_addr_type in net/ipv6/addrconf_core.c).
func IPv6AddressScope(addr netip.Addr) Scope {
	b := addr.As16()

	switch {
	case b[0] == 0xff: // multicast: scope comes from the address scope field
		switch b[1] & 0x0f {
		case 0x1: // interface-local
			return ScopeHost
		case 0x2: // link-local
			return ScopeLink
		case 0x5: // site-local
			return ScopeSite
		default:
			return ScopeGlobal
		}
	case b[0] == 0xfe && b[1]&0xc0 == 0x80: // fe80::/10
		return ScopeLink
	case b[0] == 0xfe && b[1]&0xc0 == 0xc0: // fec0::/10 (deprecated site-local)
		return ScopeSite
	case addr == netip.IPv6Loopback():
		return ScopeHost
	default:
		return ScopeGlobal
	}
}
