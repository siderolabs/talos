// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package dhcpparse

import (
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv6"
	"github.com/insomniacslk/dhcp/iana"
	"github.com/siderolabs/gen/xslices"

	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

// DHCP6ReplySpecs holds the network configuration parsed out of a DHCPv6 REPLY.
//
// All slices are nil when the REPLY carries no data of that kind, so assigning
// the whole struct fully replaces previous lease state.
type DHCP6ReplySpecs struct {
	Addresses   []network.AddressSpecSpec
	Hostname    []network.HostnameSpecSpec
	Resolvers   []network.ResolverSpecSpec
	TimeServers []network.TimeServerSpecSpec

	// RenewInterval is the time after which the lease should be renewed, zero if no address was leased.
	RenewInterval time.Duration
}

// ParseDHCP6Reply converts a DHCPv6 REPLY packet into network configuration specs.
func ParseDHCP6Reply(reply *dhcpv6.Message, linkName string, useHostname bool) DHCP6ReplySpecs {
	var specs DHCP6ReplySpecs

	specs.Addresses, specs.RenewInterval = ParseDHCP6IANA(reply.Options.OneIANA(), linkName)

	if useHostname {
		specs.Hostname = ParseDHCP6FQDN(reply.Options.FQDN())
	}

	searchDomains := dhcp6SearchDomains(reply)

	if len(reply.Options.DNS()) > 0 || len(searchDomains) > 0 {
		specs.Resolvers = []network.ResolverSpecSpec{
			{
				NameServers: xslices.Map(reply.Options.DNS(), func(ip net.IP) network.NameServerSpec {
					addr, _ := netip.AddrFromSlice(ip)

					return network.NameServerSpec{Addr: addr}
				}),
				SearchDomains: searchDomains,
				ConfigLayer:   network.ConfigOperator,
			},
		}
	}

	if len(reply.Options.NTPServers()) > 0 {
		specs.TimeServers = []network.TimeServerSpecSpec{
			{
				NTPServers: xslices.Map(reply.Options.NTPServers(), func(ip net.IP) string {
					addr, _ := netip.AddrFromSlice(ip)

					return addr.String()
				}),
				ConfigLayer: network.ConfigOperator,
			},
		}
	}

	return specs
}

// dhcp6SearchDomains returns search domains from the DHCPv6 Domain Search List option (RFC 3646).
//
// Search domains which contain whitespace or control characters are skipped, as they
// would allow to inject extra content into /etc/resolv.conf.
func dhcp6SearchDomains(reply *dhcpv6.Message) []string {
	labels := reply.Options.DomainSearchList()
	if labels == nil {
		return nil
	}

	var searchDomains []string

	for _, domain := range labels.Labels {
		if domain != "" && nethelpers.ValidateDNSNameChars(domain) == nil && !slices.Contains(searchDomains, domain) {
			searchDomains = append(searchDomains, domain)
		}
	}

	return searchDomains
}

// ParseDHCP6IANA converts the addresses of a DHCPv6 IA_NA option into address specs.
//
// Every IA Address option of the IA_NA is returned (RFC 8415, section 21.4), except for
// the ones the server marks as no longer valid (zero valid lifetime) or rejects with a status code.
//
// The returned renew interval is half of the shortest valid lifetime of the returned addresses,
// or the T1 of the IA_NA if the server set a shorter one. It is zero if no address is returned.
func ParseDHCP6IANA(ia *dhcpv6.OptIANA, linkName string) (addresses []network.AddressSpecSpec, renewInterval time.Duration) {
	if ia == nil {
		return nil, 0
	}

	var minValidLifetime time.Duration

	for _, iaAddr := range ia.Options.Addresses() {
		spec, ok := dhcp6AddressSpec(iaAddr, linkName)
		if !ok || slices.ContainsFunc(addresses, func(other network.AddressSpecSpec) bool { return other.Address == spec.Address }) {
			continue
		}

		addresses = append(addresses, spec)

		if minValidLifetime == 0 || iaAddr.ValidLifetime < minValidLifetime {
			minValidLifetime = iaAddr.ValidLifetime
		}
	}

	if len(addresses) == 0 {
		return nil, 0
	}

	renewInterval = minValidLifetime / 2

	if ia.T1 > 0 && ia.T1 < renewInterval {
		renewInterval = ia.T1
	}

	return addresses, renewInterval
}

// dhcp6AddressSpec converts an IA Address option into an address spec.
//
// It returns false if the server marks the address as no longer valid, or rejects it with a status code.
func dhcp6AddressSpec(iaAddr *dhcpv6.OptIAAddress, linkName string) (network.AddressSpecSpec, bool) {
	if iaAddr.ValidLifetime == 0 {
		return network.AddressSpecSpec{}, false
	}

	if status := iaAddr.Options.Status(); status != nil && status.StatusCode != iana.StatusSuccess {
		return network.AddressSpecSpec{}, false
	}

	addr, ok := netip.AddrFromSlice(iaAddr.IPv6Addr)
	if !ok || !addr.Is6() || addr.Is4In6() {
		return network.AddressSpecSpec{}, false
	}

	return network.AddressSpecSpec{
		Address:     netip.PrefixFrom(addr, addr.BitLen()),
		LinkName:    linkName,
		Family:      nethelpers.FamilyInet6,
		Scope:       nethelpers.ScopeGlobal,
		Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent),
		ConfigLayer: network.ConfigOperator,
	}, true
}

// ParseDHCP6FQDN converts a DHCPv6 Client FQDN option (RFC 4704) into hostname specs.
//
// It returns nil if the option is missing or the name is not valid, or if the hostname contains whitespace or
// control characters, as they would allow to inject extra content into /etc/hosts and /etc/resolv.conf.
func ParseDHCP6FQDN(fqdn *dhcpv6.OptFQDN) []network.HostnameSpecSpec {
	if fqdn == nil || fqdn.DomainName == nil || len(fqdn.DomainName.Labels) == 0 {
		return nil
	}

	spec := network.HostnameSpecSpec{
		ConfigLayer: network.ConfigOperator,
	}

	// the option carries a single name, which the label parser returns as one dotted entry
	if spec.ParseFQDN(fqdn.DomainName.Labels[0]) != nil || spec.ValidateChars() != nil {
		return nil
	}

	return []network.HostnameSpecSpec{spec}
}
