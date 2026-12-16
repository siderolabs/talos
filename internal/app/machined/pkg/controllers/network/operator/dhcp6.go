// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package operator

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/cosi-project/runtime/pkg/state"
	"github.com/insomniacslk/dhcp/dhcpv6"
	"github.com/insomniacslk/dhcp/dhcpv6/nclient6"
	"github.com/insomniacslk/dhcp/iana"
	"github.com/insomniacslk/dhcp/rfc1035label"
	"github.com/jsimonetti/rtnetlink/v2"
	"github.com/siderolabs/go-retry/retry"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network/operator/internal/dhcpparse"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

// DHCP6ClientFactory creates a DHCPv6 client for the link.
type DHCP6ClientFactory func(linkName string, opts ...nclient6.ClientOpt) (*nclient6.Client, error)

// dhcp6FQDNFlagN is the "N" bit of the Client FQDN option flags (RFC 4704, section 4.1).
const dhcp6FQDNFlagN = 1 << 2

// DHCP6 implements the DHCPv6 network operator.
type DHCP6 struct {
	logger        *zap.Logger
	state         state.State
	clientFactory DHCP6ClientFactory

	linkName            string
	clientIdentifier    network.ClientIdentifierSpec
	skipHostnameRequest bool

	mu          sync.Mutex
	addresses   []network.AddressSpecSpec
	hostname    []network.HostnameSpecSpec
	resolvers   []network.ResolverSpecSpec
	timeservers []network.TimeServerSpecSpec
}

// NewDHCP6 creates DHCPv6 operator.
//
// A nil client factory uses the UDP sockets on the link.
func NewDHCP6(logger *zap.Logger, linkName string, config network.DHCP6OperatorSpec, state state.State, clientFactory DHCP6ClientFactory) *DHCP6 {
	if clientFactory == nil {
		clientFactory = nclient6.New
	}

	return &DHCP6{
		logger:              logger,
		state:               state,
		clientFactory:       clientFactory,
		linkName:            linkName,
		clientIdentifier:    config.ClientIdentifier,
		skipHostnameRequest: config.SkipHostnameRequest,
	}
}

// Prefix returns unique operator prefix which gets prepended to each spec.
func (d *DHCP6) Prefix() string {
	return fmt.Sprintf("dhcp6/%s", d.linkName)
}

// Run the operator loop.
//
//nolint:gocyclo
func (d *DHCP6) Run(ctx context.Context, notifyCh chan<- struct{}) {
	iface, err := net.InterfaceByName(d.linkName)
	if err != nil {
		d.logger.Warn("link not found", zap.String("link", d.linkName))
	} else if err = d.waitIPv6LinkReady(ctx, iface); err != nil {
		d.logger.Warn("error waiting for IPv6 ready", zap.Error(err), zap.String("link", d.linkName))
	}

	const minRenewDuration = 5 * time.Second // protect from renewing too often

	renewInterval := minRenewDuration

	for {
		nextRenewInterval, err := d.renew(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			d.logger.Warn("renew failed", zap.Error(err), zap.String("link", d.linkName))
		}

		if err == nil {
			select {
			case notifyCh <- struct{}{}:
			case <-ctx.Done():
				return
			}
		}

		if nextRenewInterval > 0 {
			renewInterval = nextRenewInterval
		} else {
			renewInterval /= 2
		}

		renewInterval = max(renewInterval, minRenewDuration)

		select {
		case <-ctx.Done():
			return
		case <-time.After(renewInterval):
		}
	}
}

// AddressSpecs implements Operator interface.
func (d *DHCP6) AddressSpecs() []network.AddressSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.addresses
}

// LinkSpecs implements Operator interface.
func (d *DHCP6) LinkSpecs() []network.LinkSpecSpec {
	return nil
}

// RouteSpecs implements Operator interface.
func (d *DHCP6) RouteSpecs() []network.RouteSpecSpec {
	return nil
}

// HostnameSpecs implements Operator interface.
func (d *DHCP6) HostnameSpecs() []network.HostnameSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.hostname
}

// ResolverSpecs implements Operator interface.
func (d *DHCP6) ResolverSpecs() []network.ResolverSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.resolvers
}

// TimeServerSpecs implements Operator interface.
func (d *DHCP6) TimeServerSpecs() []network.TimeServerSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.timeservers
}

// LLDPNeighborSpecs implements Operator interface.
func (d *DHCP6) LLDPNeighborSpecs() []network.LLDPNeighborSpec {
	return nil
}

func (d *DHCP6) parseReply(reply *dhcpv6.Message) (renewInterval time.Duration) {
	specs := dhcpparse.ParseDHCP6Reply(reply, d.linkName, !d.skipHostnameRequest)

	d.mu.Lock()
	defer d.mu.Unlock()

	d.addresses = specs.Addresses
	d.hostname = specs.Hostname
	d.resolvers = specs.Resolvers
	d.timeservers = specs.TimeServers

	return specs.RenewInterval
}

func (d *DHCP6) renew(ctx context.Context) (time.Duration, error) {
	cli, err := d.clientFactory(d.linkName)
	if err != nil {
		return 0, err
	}

	defer cli.Close() //nolint:errcheck

	mods, err := GetDHCPv6ClientIdentifier(ctx, d.state, d.logger, d.linkName, d.clientIdentifier)
	if err != nil {
		return 0, fmt.Errorf("error getting DHCPv6 client identifier: %w", err)
	}

	if len(mods) == 0 {
		// RFC 8415, section 11: the DUID must not change over time.
		//
		// Left alone, the client generates a new DUID-LLT on every SOLICIT, as it is stamped with the current time.
		// Use a DUID-LL derived from the link address instead (RFC 8415, section 11.4), as there is no stable storage
		// to persist a DUID-LLT across operator restarts (e.g. on link flaps) and reboots.
		mods = append(mods, dhcpv6.WithClientID(&dhcpv6.DUIDLL{
			HWType:        iana.HWTypeEthernet,
			LinkLayerAddr: cli.InterfaceAddr(),
		}))
	}

	// The client requests the DNS servers and the domain search list by default.
	mods = append(mods, dhcpv6.WithRequestedOptions(dhcpv6.OptionNTPServer))

	if !d.skipHostnameRequest {
		// RFC 4704, section 5: the server only returns the FQDN if the client sends the option and requests it.
		// An empty name asks the server to provide one, and the "N" bit asks it to leave DNS alone,
		// as the node doesn't publish its hostname via DHCPv6.
		mods = append(
			mods,
			dhcpv6.WithRequestedOptions(dhcpv6.OptionFQDN),
			dhcpv6.WithOption(&dhcpv6.OptFQDN{
				Flags:      dhcp6FQDNFlagN,
				DomainName: &rfc1035label.Labels{},
			}),
		)
	}

	reply, err := cli.RapidSolicit(ctx, mods...)
	if err != nil {
		return 0, err
	}

	d.logger.Debug("DHCP6 REPLY", zap.String("link", d.linkName), zap.String("dhcp", collapseSummary(reply.Summary())))

	return d.parseReply(reply), nil
}

func (d *DHCP6) waitIPv6LinkReady(ctx context.Context, iface *net.Interface) error {
	conn, err := rtnetlink.Dial(nil)
	if err != nil {
		return err
	}

	defer conn.Close() //nolint:errcheck

	return retry.Constant(30*time.Second, retry.WithUnits(100*time.Millisecond)).RetryWithContext(ctx, func(ctx context.Context) error {
		ready, err := d.isIPv6LinkReady(iface, conn)
		if err != nil {
			return err
		}

		if !ready {
			return retry.ExpectedErrorf("IPv6 address is still tentative")
		}

		return nil
	})
}

// isIPv6LinkReady returns true if the interface has a link-local address
// which is not tentative.
func (d *DHCP6) isIPv6LinkReady(iface *net.Interface, conn *rtnetlink.Conn) (bool, error) {
	addrs, err := conn.Address.List()
	if err != nil {
		return false, err
	}

	for _, addr := range addrs {
		if addr.Index != uint32(iface.Index) {
			continue
		}

		if addr.Family != unix.AF_INET6 {
			continue
		}

		if addr.Attributes.Address.IsLinkLocalUnicast() && (addr.Flags&unix.IFA_F_TENTATIVE == 0) {
			if addr.Flags&unix.IFA_F_DADFAILED != 0 {
				d.logger.Warn("DAD failed, continuing", zap.Stringer("address", addr.Attributes.Address), zap.String("link", d.linkName))
			}

			return true, nil
		}
	}

	return false, nil
}
