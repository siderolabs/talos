// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package operator

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/insomniacslk/dhcp/dhcpv4/nclient4"
	"github.com/siderolabs/gen/channel"
	"github.com/siderolabs/gen/xslices"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network/operator/internal/dhcpparse"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

// DHCP4ClientFactory creates a DHCPv4 client for the link.
//
// serverAddr is the destination for the client's packets, or nil to use
// the broadcast default. unicastAddr, when non-nil, is the local address
// the client socket must be bound to for unicast renewals; creating that
// socket is the factory's responsibility, so test factories only ever
// receive the destination settings and never create real sockets.
type DHCP4ClientFactory func(linkName string, serverAddr, unicastAddr *net.UDPAddr) (*nclient4.Client, error)

// defaultDHCP4ClientFactory creates a client on the link's raw sockets.
func defaultDHCP4ClientFactory(linkName string, serverAddr, unicastAddr *net.UDPAddr) (*nclient4.Client, error) {
	var opts []nclient4.ClientOpt

	if serverAddr != nil {
		opts = append(opts, nclient4.WithServerAddr(serverAddr))
	}

	// WithUnicast must be specified manually, WithServerAddr is not enough.
	if unicastAddr != nil {
		opts = append(opts, nclient4.WithUnicast(unicastAddr))
	}

	return nclient4.New(linkName, opts...)
}

// DHCP4 implements the DHCPv4 network operator.
type DHCP4 struct {
	logger        *zap.Logger
	state         state.State
	clientFactory DHCP4ClientFactory

	linkName            string
	routeMetric         uint32
	clientIdentifier    network.ClientIdentifierSpec
	skipHostnameRequest bool
	skipRoutes          bool
	requestMTU          bool

	lease *nclient4.Lease

	mu          sync.Mutex
	addresses   []network.AddressSpecSpec
	links       []network.LinkSpecSpec
	routes      []network.RouteSpecSpec
	hostname    []network.HostnameSpecSpec
	resolvers   []network.ResolverSpecSpec
	timeservers []network.TimeServerSpecSpec
}

// NewDHCP4 creates DHCPv4 operator.
//
// A nil client factory uses the raw sockets on the link.
func NewDHCP4(
	logger *zap.Logger, linkName string, config network.DHCP4OperatorSpec, platform runtime.Platform, state state.State, clientFactory DHCP4ClientFactory,
) *DHCP4 {
	if clientFactory == nil {
		clientFactory = defaultDHCP4ClientFactory
	}

	return &DHCP4{
		logger:              logger,
		state:               state,
		clientFactory:       clientFactory,
		linkName:            linkName,
		routeMetric:         config.RouteMetric,
		skipHostnameRequest: config.SkipHostnameRequest,
		skipRoutes:          config.SkipRoutes,
		clientIdentifier:    config.ClientIdentifier,
		// <3 azure
		// When including dhcp.OptionInterfaceMTU we don't get a dhcp offer back on azure.
		// So we'll need to explicitly exclude adding this option for azure.
		requestMTU: platform.Name() != "azure",
	}
}

// Prefix returns unique operator prefix which gets prepended to each spec.
func (d *DHCP4) Prefix() string {
	return fmt.Sprintf("dhcp4/%s", d.linkName)
}

// extractHostname extracts a hostname from the given resource if it is a valid network.HostnameStatus.
func extractHostname(res resource.Resource) network.HostnameStatusSpec {
	if res, ok := res.(*network.HostnameStatus); ok {
		return *res.TypedSpec()
	}

	return network.HostnameStatusSpec{}
}

// setupHostnameWatch returns the initial hostname and a channel that outputs all events related to hostname changes.
func (d *DHCP4) setupHostnameWatch(ctx context.Context) (<-chan state.Event, error) {
	hostnameWatchCh := make(chan state.Event)
	if err := d.state.Watch(ctx, resource.NewMetadata(
		network.NamespaceName,
		network.HostnameStatusType,
		network.HostnameID,
		resource.VersionUndefined,
	), hostnameWatchCh); err != nil {
		return nil, err
	}

	return hostnameWatchCh, nil
}

// knownHostname checks if the given hostname has been defined by this operator.
func (d *DHCP4) knownHostname(hostname network.HostnameStatusSpec) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	for i := range d.hostname {
		if d.hostname[i].FQDN() == hostname.FQDN() {
			return true
		}
	}

	return false
}

// waitForNetworkReady waits for the network to be ready and the leased address to
// be assigned to the associated so that unicast operations can bind successfully.
func (d *DHCP4) waitForNetworkReady(ctx context.Context, renewAt time.Time) error {
	if !renewAt.IsZero() {
		var cancel context.CancelFunc

		ctx, cancel = context.WithDeadline(ctx, renewAt)
		defer cancel()
	}

	// If an IP address has been registered, wait for the address association to be ready
	if addresses := d.AddressSpecs(); len(addresses) > 0 {
		_, err := d.state.WatchFor(
			ctx,
			resource.NewMetadata(
				network.NamespaceName,
				network.AddressStatusType,
				network.AddressID(d.linkName, addresses[0].Address),
				resource.VersionUndefined,
			),
			state.WithPhases(resource.PhaseRunning),
		)
		if err != nil {
			return fmt.Errorf("failed to wait for the address association to be ready: %w", err)
		}
	}

	// Wait for the network (address and connectivity) to be ready
	if err := network.NewReadyCondition(d.state, network.AddressReady, network.ConnectivityReady).Wait(ctx); err != nil {
		return fmt.Errorf("failed to wait for the network address and connectivity to be ready: %w", err)
	}

	return nil
}

const minDHCP4RenewDuration = 5 * time.Second // Protect from renewing too often.

type dhcp4Timers struct {
	renew, rebind, expires time.Time
}

// Interpret server timers relative to the ACK, even if applying the address takes time.
// A renewal or rebind can omit both options without canceling lease expiry.
func dhcp4LeaseTimers(lease *nclient4.Lease, lifetime time.Duration, keepExpiry bool) dhcp4Timers {
	t1 := lease.ACK.IPAddressRenewalTime(0)
	t2 := lease.ACK.IPAddressRebindingTime(0)

	if t1 >= lifetime || t2 >= lifetime || (t2 != 0 && t1 >= t2) {
		t1, t2 = 0, 0
	}

	// Keep the original discovery behavior for leases that never had usable timers.
	if lifetime <= 0 || (t1 == 0 && t2 == 0 && !keepExpiry) {
		return dhcp4Timers{}
	}

	return dhcp4RenewalTimers(lease.CreationTime, lifetime, t1, t2)
}

func dhcp4RenewalTimers(start time.Time, lifetime, t1, t2 time.Duration) dhcp4Timers {
	expires := start.Add(lifetime)
	if lifetime <= minDHCP4RenewDuration {
		// There is no time to renew. Bound both the readiness wait and the
		// next wakeup by expiry, even for a lease shorter than the minimum.
		return dhcp4Timers{renew: expires, expires: expires}
	}

	// If we cannot renew before T2, use the default schedule but keep expiry.
	if t2 != 0 && t2 <= minDHCP4RenewDuration {
		t1, t2 = 0, 0
	}

	// RFC 2131, section 4.4.5: prefer the default for an omitted timer
	// unless that would violate the server's other timer.
	if t1 == 0 {
		t1 = lifetime / 2
		if t2 != 0 && t1 >= t2 {
			t1 = t2 / 2
		}
	}

	if t2 == 0 {
		t2 = lifetime - lifetime/8
		if t2 <= t1 {
			t2 = t1 + (lifetime-t1)/2
		}
	}

	return dhcp4Timers{
		renew:   start.Add(max(t1, minDHCP4RenewDuration)),
		rebind:  start.Add(t2),
		expires: expires,
	}
}

// Run the operator loop.
//
//nolint:gocyclo,cyclop
func (d *DHCP4) Run(ctx context.Context, notifyCh chan<- struct{}) {
	const nakRestartDelay = 10 * time.Second // RFC 2131, section 3.1: wait at least ten seconds after a DHCPNAK.

	dhcpStartTime := time.Now() // Time when client began address acquisition or renewal process
	renewInterval := minDHCP4RenewDuration

	// Never send the hostname on the first iteration, to have a chance to query the hostname from the DHCP server.
	// If the DHCP server doesn't provide a hostname, or if the hostname is overridden e.g. via machine config.
	// we'll restart the sequence and send the hostname.
	var hostname network.HostnameStatusSpec

	var timers dhcp4Timers

	hostnameWatchCh, err := d.setupHostnameWatch(ctx)
	if err != nil && !errors.Is(err, context.Canceled) {
		d.logger.Warn("failed to watch for hostname changes", zap.Error(err))
	}

	for {
		// A timed-out renewal can still be retried, but an expired address
		// must no longer be used (RFC 2131, section 4.4.5).
		if !timers.expires.IsZero() && !time.Now().Before(timers.expires) {
			d.lease = nil
			d.clearAddressConfig()

			timers = dhcp4Timers{}
			dhcpStartTime = time.Now()
			renewInterval = minDHCP4RenewDuration

			if !channel.SendWithContext(ctx, notifyCh, struct{}{}) {
				return
			}
		}

		deadline := timers.rebind

		rebind := !deadline.IsZero() && !time.Now().Before(deadline)
		if rebind || d.lease == nil {
			deadline = timers.expires
		}

		// Track if we need to acquire a new lease
		newLease := d.lease == nil

		// Perform a lease request or renewal
		leaseTime, err := d.requestRenew(ctx, hostname, uint16(time.Since(dhcpStartTime).Seconds()), deadline, rebind)
		if err != nil && !errors.Is(err, context.Canceled) {
			d.logger.Warn("DHCP request/renew failed", zap.Error(err), zap.String("link", d.linkName))
		}

		nak := isNak(err)

		if err == nil || nak {
			if nak {
				timers = dhcp4Timers{}
			} else {
				timers = dhcp4LeaseTimers(d.lease, leaseTime, !newLease && !timers.expires.IsZero())
			}

			// Notify the underlying controller about the new lease (or about the rejected one being dropped)
			if !channel.SendWithContext(ctx, notifyCh, struct{}{}) {
				return
			}

			if err == nil && newLease {
				// Wait for networking to be established before transitioning to unicast operations
				if err = d.waitForNetworkReady(ctx, timers.renew); err != nil && !errors.Is(err, context.Canceled) {
					d.logger.Warn("failed to wait for networking to become ready", zap.Error(err))
				}
			}
		}

		var next time.Time

		switch {
		case leaseTime > 0:
			renewInterval = leaseTime / 2
			next = timers.renew
		case nak:
			// RFC 2131, section 3.1: if the client receives a DHCPNAK message, the client restarts the configuration process.
			renewInterval = nakRestartDelay
			dhcpStartTime = time.Now()
		case !deadline.IsZero():
			// Retry halfway to T2 or expiry, at least a minute apart,
			// without delaying the next state transition (RFC 2131, section 4.4.5).
			next = time.Now().Add(max(time.Until(deadline)/2, time.Minute))
			if next.After(deadline) {
				next = deadline
			}
		default:
			renewInterval /= 2
		}

		if next.IsZero() {
			renewInterval = max(renewInterval, minDHCP4RenewDuration)
			next = time.Now().Add(renewInterval)
		}

		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(next)):
				if leaseTime != 0 {
					// set the dhcpStartTime as the process of renewal has begun.
					dhcpStartTime = time.Now()
				}
			case event := <-hostnameWatchCh:
				// Attempt to drain the hostname watch channel coalescing multiple events into a single
				// change to the DHCP.
			drainLoop:
				for time.Now().Before(next) {
					select {
					case event = <-hostnameWatchCh:
					case <-ctx.Done():
						return
					case <-time.After(min(time.Second, time.Until(next))):
						break drainLoop
					}
				}

				// If the hostname resource was deleted entirely, we must still inform the DHCP
				// server that the node has no hostname anymore. `extractHostname` will return a
				// blank hostname for a Tombstone resource generated by a deletion event.
				oldHostname := hostname
				hostname = extractHostname(event.Resource)

				d.logger.Debug(
					"detected hostname change",
					zap.String("old", oldHostname.FQDN()),
					zap.String("new", hostname.FQDN()),
				)

				// If, on first invocation, the DHCP server has given a new hostname for the node,
				// and the `network.HostnameSpecController` decides to apply it as a preferred
				// hostname, this operator would unnecessarily drop the lease and restart DHCP
				// discovery. Thus, if the selected hostname has been sourced from this operator,
				// we don't need to do anything.
				if (oldHostname == network.HostnameStatusSpec{} && d.knownHostname(hostname)) || oldHostname == hostname {
					continue
				}

				// While updating the hostname together with a RENEW request works with dnsmasq, it
				// doesn't work with the Windows Server DHCP + DNS. A hostname update via an
				// INIT-REBOOT request also gets ignored. Thus, the only reliable way to update the
				// hostname seems to be to forget the old release and initiate a new DISCOVER flow
				// with the new hostname. RFC 2131 doesn't define any better way to do this, and,
				// as a DISCOVER request cannot be targeted at the previous lessor according to the
				// spec, the node may switch DHCP servers on hostname change. However, this is not
				// a major concern, since a single network should not host multiple competing DHCP
				// servers in the first place.
				d.lease = nil
				timers = dhcp4Timers{expires: timers.expires}

				d.logger.Debug(
					"restarting DHCP sequence due to hostname change",
					zap.Strings("dhcp_hostname", xslices.Map(d.HostnameSpecs(), func(spec network.HostnameSpecSpec) string {
						return spec.Hostname
					})),
				)
				// set the dhcpStartTime as the DHCP sequence has begun.
				dhcpStartTime = time.Now()
			}

			break
		}
	}
}

// AddressSpecs implements Operator interface.
func (d *DHCP4) AddressSpecs() []network.AddressSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.addresses
}

// LinkSpecs implements Operator interface.
func (d *DHCP4) LinkSpecs() []network.LinkSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.links
}

// RouteSpecs implements Operator interface.
func (d *DHCP4) RouteSpecs() []network.RouteSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.routes
}

// HostnameSpecs implements Operator interface.
func (d *DHCP4) HostnameSpecs() []network.HostnameSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.hostname
}

// ResolverSpecs implements Operator interface.
func (d *DHCP4) ResolverSpecs() []network.ResolverSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.resolvers
}

// TimeServerSpecs implements Operator interface.
func (d *DHCP4) TimeServerSpecs() []network.TimeServerSpecSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.timeservers
}

// LLDPNeighborSpecs implements Operator interface.
func (d *DHCP4) LLDPNeighborSpecs() []network.LLDPNeighborSpec {
	return nil
}

func (d *DHCP4) parseNetworkConfigFromAck(ack *dhcpv4.DHCPv4, useHostname bool) {
	specs := dhcpparse.ParseDHCP4Ack(ack, d.linkName, d.routeMetric, useHostname, !d.skipRoutes)

	d.mu.Lock()
	defer d.mu.Unlock()

	d.addresses = specs.Addresses
	d.links = specs.Links
	d.routes = specs.Routes
	d.hostname = specs.Hostname
	d.resolvers = specs.Resolvers
	d.timeservers = specs.TimeServers
}

// isNak returns true if the error is a DHCPNAK response from the server.
func isNak(err error) bool {
	return errors.As(err, new(*nclient4.ErrNak))
}

// clearAddressConfig drops the leased address and the routes depending on it.
func (d *DHCP4) clearAddressConfig() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.addresses = nil
	d.routes = nil
}

func (d *DHCP4) newClient(rebind bool) (*nclient4.Client, error) {
	var serverAddr, unicastAddr *net.UDPAddr

	// We have an existing lease, target the server with unicast.
	if !rebind && d.lease != nil && d.lease.ACK.ServerIdentifier() != nil {
		// RFC 2131, section 4.3.2:
		//     DHCPREQUEST generated during RENEWING state:
		//     ... This message will be unicast, so no relay
		//     agents will be involved in its transmission.
		serverAddr = &net.UDPAddr{
			IP:   d.lease.ACK.ServerIdentifier(),
			Port: nclient4.ServerPort,
		}
		unicastAddr = &net.UDPAddr{
			IP:   d.lease.ACK.YourIPAddr,
			Port: nclient4.ClientPort,
		}
	}

	// Create a new client, the caller is responsible for closing it
	return d.clientFactory(d.linkName, serverAddr, unicastAddr)
}

// At T2 broadcast a DHCPREQUEST with ciaddr set. Client.Renew filters
// replies by the original server identifier, but any server may now answer.
func (d *DHCP4) rebind(ctx context.Context, client *nclient4.Client, mods []dhcpv4.Modifier) (*nclient4.Lease, error) {
	req, err := dhcpv4.NewRenewFromAck(d.lease.ACK, dhcpv4.PrependModifiers(mods,
		dhcpv4.WithOption(dhcpv4.OptMaxMessageSize(nclient4.MaxMessageSize)))...)
	if err != nil {
		return nil, err
	}

	resp, err := client.SendAndRead(ctx, nclient4.DefaultServers, req, func(reply *dhcpv4.DHCPv4) bool {
		return reply.ServerIdentifier() != nil && (reply.MessageType() == dhcpv4.MessageTypeNak ||
			(reply.MessageType() == dhcpv4.MessageTypeAck && reply.YourIPAddr.Equal(req.ClientIPAddr)))
	})
	if err != nil {
		return nil, err
	}

	if resp.MessageType() == dhcpv4.MessageTypeNak {
		return nil, &nclient4.ErrNak{Offer: d.lease.Offer, Nak: resp}
	}

	// Future renewals must match the server that acknowledged the rebind.
	return &nclient4.Lease{Offer: resp, ACK: resp, CreationTime: time.Now()}, nil
}

//nolint:gocyclo,cyclop
func (d *DHCP4) requestRenew(ctx context.Context, hostname network.HostnameStatusSpec, secs uint16, deadline time.Time, rebind bool) (time.Duration, error) {
	if !deadline.IsZero() {
		var cancel context.CancelFunc

		ctx, cancel = context.WithDeadline(ctx, deadline)
		defer cancel()
	}

	opts := []dhcpv4.OptionCode{
		dhcpv4.OptionClasslessStaticRoute,
		dhcpv4.OptionDomainNameServer,
		dhcpv4.OptionDNSDomainSearchList,
		dhcpv4.OptionNTPServers,
		dhcpv4.OptionRenewTimeValue,
		dhcpv4.OptionRebindingTimeValue,
	}

	if d.requestMTU {
		opts = append(opts, dhcpv4.OptionInterfaceMTU)
	}

	sendHostnameRequest := !d.skipHostnameRequest
	if hostname.Hostname != "" && !d.knownHostname(hostname) {
		// If we are supposed to publish a hostname, don't request one from the DHCP server.
		//
		// DHCP hostname parroting protection: if, e.g., `dnsmasq` receives a request that both
		// sends a hostname and requests one, it will "parrot" the sent hostname back if no other
		// name has been defined for the requesting host. This causes update anomalies, since
		// removing a hostname defined previously by, e.g., the configuration layer, causes a copy
		// of that hostname to live on in a spec defined by this operator, even though it isn't
		// sourced from DHCP.
		//
		// To avoid this issue, never send and request a hostname in the same operation. When
		// negotiating a new lease, first send the current hostname when acquiring the lease, and
		// then follow up with a dedicated INFORM request asking the server for a DHCP-defined
		// hostname. When renewing a lease, we're free to always request a hostname with an INFORM
		// (to detect server-side changes), since any changes to the node hostname will cause a
		// lease invalidation and re-start the negotiation process. More details below.
		sendHostnameRequest = false
	}

	if sendHostnameRequest {
		opts = append(opts, dhcpv4.OptionHostName, dhcpv4.OptionDomainName)
	}

	mods := []dhcpv4.Modifier{dhcpv4.WithRequestedOptions(opts...), WithNumSeconds(secs)}

	if !sendHostnameRequest {
		// If the node has a hostname, always send it to the DHCP
		// server with option 12 during lease acquisition and renewal
		if len(hostname.Hostname) > 0 {
			mods = append(mods, dhcpv4.WithOption(dhcpv4.OptHostName(hostname.Hostname)))
		}

		if len(hostname.Domainname) > 0 {
			mods = append(mods, dhcpv4.WithOption(dhcpv4.OptDomainName(hostname.Domainname)))
		}
	}

	clientIdentifierModes, err := GetDHCP4ClientIdentifier(ctx, d.state, d.logger, d.linkName, d.clientIdentifier)
	if err != nil {
		return 0, fmt.Errorf("failed to get client identifier: %w", err)
	}

	mods = append(mods, clientIdentifierModes...)

	client, err := d.newClient(rebind)
	if err != nil {
		return 0, err
	}

	//nolint:errcheck
	defer client.Close()

	addresses := d.AddressSpecs()
	previous := d.lease

	switch {
	case rebind:
		d.logger.Debug("DHCP REBIND", zap.String("link", d.linkName))
		d.lease, err = d.rebind(ctx, client, mods)
	case d.lease != nil && d.lease.ACK.ServerIdentifier() != nil:
		d.logger.Debug("DHCP RENEW", zap.String("link", d.linkName))
		d.lease, err = client.Renew(ctx, d.lease, mods...)
	case d.lease != nil && d.lease.Offer != nil:
		d.logger.Debug("DHCP REQUEST FROM OFFER", zap.String("link", d.linkName))
		d.lease, err = client.RequestFromOffer(ctx, d.lease.Offer, mods...)
	case len(addresses) >= 1:
		previousIPAddress := net.IP(addresses[0].Address.Addr().AsSlice())

		d.logger.Debug("DHCP REQUEST with previous IP", zap.String("link", d.linkName), zap.Stringer("previous_ip", previousIPAddress))

		// The previous IP is only a hint for the DISCOVER (RFC 2131, section 4.4.1),
		// the REQUEST must carry the address from the OFFER (RFC 2131, section 4.3.2),
		// so we can't use client.Request, as it applies the modifiers to both messages.
		var offer *dhcpv4.DHCPv4

		offer, err = client.DiscoverOffer(ctx, dhcpv4.PrependModifiers(
			mods,
			dhcpv4.WithOption(dhcpv4.OptRequestedIPAddress(previousIPAddress)),
		)...)
		if err != nil {
			err = fmt.Errorf("unable to receive an offer: %w", err)

			break
		}

		d.lease, err = client.RequestFromOffer(ctx, offer, mods...)
	default:
		d.logger.Debug("DHCP REQUEST", zap.String("link", d.linkName))
		d.lease, err = client.Request(ctx, mods...)
	}

	if err != nil {
		d.lease = nil

		// The server explicitly rejected the lease, so the address (and the routes sourced from it)
		// must no longer be used, and the previous address should not be requested again.
		//
		// On other errors (e.g. timeout) keep the network configuration, as the DHCP server might be temporarily down.
		if isNak(err) {
			d.clearAddressConfig()
		} else if !deadline.IsZero() {
			// A timeout is not a rejection. Keep ciaddr through T2 and up to expiry.
			d.lease = previous
		}

		return 0, err
	}

	d.logger.Debug("DHCP ACK", zap.String("link", d.linkName), zap.String("dhcp", collapseSummary(d.lease.ACK.Summary())))

	d.parseNetworkConfigFromAck(d.lease.ACK, sendHostnameRequest)

	return d.lease.ACK.IPAddressLeaseTime(time.Minute * 30), nil
}

func collapseSummary(summary string) string {
	lines := strings.Split(summary, "\n")[1:]

	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}

	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	return strings.Join(lines, ", ")
}

// WithNumSeconds sets the secs field of a DHCPv4 packet.
func WithNumSeconds(secs uint16) dhcpv4.Modifier {
	return func(d *dhcpv4.DHCPv4) {
		d.NumSeconds = secs
	}
}
