// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package dhcpparse_test

import (
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv6"
	"github.com/insomniacslk/dhcp/iana"
	"github.com/siderolabs/gen/xslices"
	"github.com/siderolabs/gen/xtesting/must"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network/operator/internal/dhcpparse"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

func TestParseDHCP6Reply(t *testing.T) {
	t.Parallel()

	iaNA := &dhcpv6.OptIANA{IaId: [4]byte{1, 2, 3, 4}}
	iaNA.Options.Add(&dhcpv6.OptIAAddress{
		IPv6Addr:          net.ParseIP("2001:db8:1:2::20"),
		PreferredLifetime: time.Hour,
		ValidLifetime:     2 * time.Hour,
	})

	msg := must.Value(dhcpv6.NewMessage(
		dhcpv6.WithOption(iaNA),
		dhcpv6.WithDNS(net.ParseIP("2001:db8::53"), net.ParseIP("2001:db8::54")),
		dhcpv6.WithDomainSearchList("example.com", "bad domain.com", "example.org", "example.com"),
		dhcpv6.WithOption(&dhcpv6.OptNTPServer{
			Suboptions: dhcpv6.Options{new(dhcpv6.NTPSuboptionSrvAddr(net.ParseIP("2001:db8::123")))},
		}),
		dhcpv6.WithFQDN(0, "node1.example.com"),
	))(t)

	// roundtrip the packet through the wire format, as a DHCPv6 server would send it
	msg = must.Value(dhcpv6.MessageFromBytes(msg.ToBytes()))(t)

	specs := dhcpparse.ParseDHCP6Reply(msg, "eth0", true)

	require.Len(t, specs.Addresses, 1)
	assert.Equal(t, netip.MustParsePrefix("2001:db8:1:2::20/128"), specs.Addresses[0].Address)
	assert.Equal(t, time.Hour, specs.RenewInterval)

	assert.Equal(t, []network.ResolverSpecSpec{
		{
			NameServers: []network.NameServerSpec{
				{Addr: netip.MustParseAddr("2001:db8::53")},
				{Addr: netip.MustParseAddr("2001:db8::54")},
			},
			SearchDomains: []string{"example.com", "example.org"},
			ConfigLayer:   network.ConfigOperator,
		},
	}, specs.Resolvers)

	assert.Equal(t, []network.TimeServerSpecSpec{
		{
			NTPServers:  []string{"2001:db8::123"},
			ConfigLayer: network.ConfigOperator,
		},
	}, specs.TimeServers)

	assert.Equal(t, []network.HostnameSpecSpec{
		{
			Hostname:    "node1",
			Domainname:  "example.com",
			ConfigLayer: network.ConfigOperator,
		},
	}, specs.Hostname)

	t.Run("search domains only", func(t *testing.T) {
		t.Parallel()

		msg := must.Value(dhcpv6.NewMessage(dhcpv6.WithDomainSearchList("example.com")))(t)
		msg = must.Value(dhcpv6.MessageFromBytes(msg.ToBytes()))(t)

		specs := dhcpparse.ParseDHCP6Reply(msg, "eth0", false)

		assert.Nil(t, specs.Addresses)
		assert.Zero(t, specs.RenewInterval)
		assert.Nil(t, specs.Hostname)
		assert.Nil(t, specs.TimeServers)

		require.Len(t, specs.Resolvers, 1)
		assert.Empty(t, specs.Resolvers[0].NameServers)
		assert.Equal(t, []string{"example.com"}, specs.Resolvers[0].SearchDomains)
	})

	t.Run("hostname ignored", func(t *testing.T) {
		t.Parallel()

		assert.Nil(t, dhcpparse.ParseDHCP6Reply(msg, "eth0", false).Hostname)
	})
}

func TestParseDHCP6IANA(t *testing.T) {
	t.Parallel()

	iaAddr := func(addr string, preferred, valid time.Duration, status ...iana.StatusCode) *dhcpv6.OptIAAddress {
		opt := &dhcpv6.OptIAAddress{
			IPv6Addr:          net.ParseIP(addr),
			PreferredLifetime: preferred,
			ValidLifetime:     valid,
		}

		for _, code := range status {
			opt.Options.Add(&dhcpv6.OptStatusCode{StatusCode: code})
		}

		return opt
	}

	for _, test := range []struct {
		name string

		t1        time.Duration
		addresses []*dhcpv6.OptIAAddress

		expectedAddresses     []string
		expectedRenewInterval time.Duration
	}{
		{
			name: "no addresses",
			t1:   time.Hour,
		},
		{
			name: "single address",
			addresses: []*dhcpv6.OptIAAddress{
				iaAddr("2001:db8:1:2::20", time.Hour, 2*time.Hour),
			},
			expectedAddresses:     []string{"2001:db8:1:2::20/128"},
			expectedRenewInterval: time.Hour,
		},
		{
			name: "GUA and ULA",
			t1:   21600 * time.Second,
			addresses: []*dhcpv6.OptIAAddress{
				iaAddr("2001:db8:1:2::20", 43200*time.Second, 43200*time.Second),
				iaAddr("fd00:1:2:3::20", 43200*time.Second, 43200*time.Second),
			},
			expectedAddresses:     []string{"2001:db8:1:2::20/128", "fd00:1:2:3::20/128"},
			expectedRenewInterval: 21600 * time.Second,
		},
		{
			name: "shortest lifetime wins",
			addresses: []*dhcpv6.OptIAAddress{
				iaAddr("2001:db8:1:2::20", 4*time.Hour, 4*time.Hour),
				iaAddr("fd00:1:2:3::20", time.Hour, 2*time.Hour),
			},
			expectedAddresses:     []string{"2001:db8:1:2::20/128", "fd00:1:2:3::20/128"},
			expectedRenewInterval: time.Hour,
		},
		{
			name: "shorter T1",
			t1:   10 * time.Minute,
			addresses: []*dhcpv6.OptIAAddress{
				iaAddr("2001:db8:1:2::20", time.Hour, 2*time.Hour),
			},
			expectedAddresses:     []string{"2001:db8:1:2::20/128"},
			expectedRenewInterval: 10 * time.Minute,
		},
		{
			name: "expired and rejected addresses",
			addresses: []*dhcpv6.OptIAAddress{
				iaAddr("2001:db8:1:2::10", 0, 0),
				iaAddr("2001:db8:1:2::20", time.Hour, 2*time.Hour),
				iaAddr("2001:db8:1:2::30", time.Hour, 2*time.Hour, iana.StatusNotOnLink),
				iaAddr("2001:db8:1:2::20", time.Hour, 2*time.Hour),
			},
			expectedAddresses:     []string{"2001:db8:1:2::20/128"},
			expectedRenewInterval: time.Hour,
		},
		{
			name: "only expired addresses",
			t1:   time.Hour,
			addresses: []*dhcpv6.OptIAAddress{
				iaAddr("2001:db8:1:2::10", 0, 0),
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			ia := &dhcpv6.OptIANA{IaId: [4]byte{1, 2, 3, 4}, T1: test.t1}

			for _, addr := range test.addresses {
				ia.Options.Add(addr)
			}

			// roundtrip the packet through the wire format, as a DHCPv6 server would send it
			msg := must.Value(dhcpv6.NewMessage(dhcpv6.WithOption(ia)))(t)
			msg = must.Value(dhcpv6.MessageFromBytes(msg.ToBytes()))(t)

			addresses, renewInterval := dhcpparse.ParseDHCP6IANA(msg.Options.OneIANA(), "eth0")

			if len(test.expectedAddresses) == 0 {
				assert.Nil(t, addresses)
			} else {
				assert.Equal(t, xslices.Map(test.expectedAddresses, func(addr string) network.AddressSpecSpec {
					return network.AddressSpecSpec{
						Address:     netip.MustParsePrefix(addr),
						LinkName:    "eth0",
						Family:      nethelpers.FamilyInet6,
						Scope:       nethelpers.ScopeGlobal,
						Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent),
						ConfigLayer: network.ConfigOperator,
					}
				}), addresses)
			}

			assert.Equal(t, test.expectedRenewInterval, renewInterval)
		})
	}

	t.Run("no IA_NA", func(t *testing.T) {
		t.Parallel()

		addresses, renewInterval := dhcpparse.ParseDHCP6IANA(nil, "eth0")

		assert.Nil(t, addresses)
		assert.Zero(t, renewInterval)
	})
}

func TestParseDHCP6FQDN(t *testing.T) {
	// roundtrip the packet through the wire format, as a DHCPv6 server would send it
	wire := func(t *testing.T, modifiers ...dhcpv6.Modifier) *dhcpv6.Message {
		t.Helper()

		msg := must.Value(dhcpv6.NewMessage(modifiers...))(t)

		return must.Value(dhcpv6.MessageFromBytes(msg.ToBytes()))(t)
	}

	t.Run("no FQDN", func(t *testing.T) {
		assert.Nil(t, dhcpparse.ParseDHCP6FQDN(wire(t).Options.FQDN()))
	})

	t.Run("valid FQDN", func(t *testing.T) {
		specs := dhcpparse.ParseDHCP6FQDN(wire(t, dhcpv6.WithFQDN(0, "node1.example.com")).Options.FQDN())

		require.Len(t, specs, 1)
		assert.Equal(t, "node1", specs[0].Hostname)
		assert.Equal(t, "example.com", specs[0].Domainname)
		assert.Equal(t, network.ConfigOperator, specs[0].ConfigLayer)
	})

	t.Run("partial name", func(t *testing.T) {
		// RFC 4704, section 4.2: a partial name has no terminating zero-length label
		var opt dhcpv6.OptFQDN

		require.NoError(t, opt.FromBytes([]byte("\x00\x05node1")))

		specs := dhcpparse.ParseDHCP6FQDN(&opt)

		require.Len(t, specs, 1)
		assert.Equal(t, "node1", specs[0].Hostname)
		assert.Empty(t, specs[0].Domainname)
	})

	t.Run("empty name", func(t *testing.T) {
		var opt dhcpv6.OptFQDN

		require.NoError(t, opt.FromBytes([]byte{0}))

		assert.Nil(t, dhcpparse.ParseDHCP6FQDN(&opt))
	})

	t.Run("FQDN with newline", func(t *testing.T) {
		assert.Nil(t, dhcpparse.ParseDHCP6FQDN(wire(t, dhcpv6.WithFQDN(0, "node1.example.com\nregistry.k8s.io")).Options.FQDN()))
	})
}
