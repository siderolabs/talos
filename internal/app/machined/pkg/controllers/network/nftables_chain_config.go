// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package network

import (
	"cmp"
	"context"
	"encoding/binary"
	"fmt"
	"net/netip"
	"slices"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/gen/xslices"
	"go.uber.org/zap"

	cfg "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

// Chain names.
const (
	IngressChainName    = "ingress"
	PreroutingChainName = "prerouting"
)

// NfTablesChainConfigController generates nftables rules based on machine configuration.
type NfTablesChainConfigController struct{}

// Name implements controller.Controller interface.
func (ctrl *NfTablesChainConfigController) Name() string {
	return "network.NfTablesChainConfigController"
}

// Inputs implements controller.Controller interface.
func (ctrl *NfTablesChainConfigController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: config.NamespaceName,
			Type:      config.MachineConfigType,
			ID:        optional.Some(config.ActiveID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: network.NamespaceName,
			Type:      network.NodeAddressType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: network.NamespaceName,
			Type:      network.LinkStatusType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *NfTablesChainConfigController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: network.NfTablesChainType,
			Kind: controller.OutputShared,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo
func (ctrl *NfTablesChainConfigController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) (err error) {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		cfg, err := safe.ReaderGetByID[*config.MachineConfig](ctx, r, config.ActiveID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("error getting machine config: %w", err)
		}

		// try first to get filtered node addresses, if not available, use non-filtered one
		// this handles case of being part of Kubernetes cluster and not being part of it as well
		nodeAddresses, err := safe.ReaderGetByID[*network.NodeAddress](ctx, r, network.FilteredNodeAddressID(network.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s))
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("error getting filtered node addresses: %w", err)
		}

		if nodeAddresses == nil {
			nodeAddresses, err = safe.ReaderGetByID[*network.NodeAddress](ctx, r, network.NodeAddressRoutedID)
			if err != nil && !state.IsNotFoundError(err) {
				return fmt.Errorf("error getting node addresses: %w", err)
			}
		}

		r.StartTrackingOutputs()

		if cfg != nil {
			acceptAllIngress := cfg.Config().NetworkRules().DefaultAction() == nethelpers.DefaultActionAccept && cfg.Config().NetworkRules().Rules() == nil
			if !acceptAllIngress {
				if err = safe.WriterModify(ctx, r, network.NewNfTablesChain(network.NamespaceName, IngressChainName), ctrl.buildIngressChain(cfg)); err != nil {
					return err
				}
			}

			noPreroutingChain := acceptAllIngress && len(cfg.Config().NetworkLinkIngressConfigs()) == 0
			if !noPreroutingChain {
				linkStatuses, err := safe.ReaderListAll[*network.LinkStatus](ctx, r)
				if err != nil {
					return fmt.Errorf("error listing link statuses: %w", err)
				}

				linkNameResolver := network.NewLinkResolver(linkStatuses.All)

				if err = safe.WriterModify(ctx, r, network.NewNfTablesChain(network.NamespaceName, PreroutingChainName), ctrl.buildPreroutingChain(cfg, nodeAddresses, linkNameResolver)); err != nil {
					return err
				}
			}
		}

		if err = safe.CleanupOutputs[*network.NfTablesChain](ctx, r); err != nil {
			return err
		}
	}
}

func (ctrl *NfTablesChainConfigController) buildIngressChain(cfg *config.MachineConfig) func(*network.NfTablesChain) error {
	return func(chain *network.NfTablesChain) error {
		spec := chain.TypedSpec()

		spec.Type = nethelpers.ChainTypeFilter
		spec.Hook = nethelpers.ChainHookInput
		spec.Priority = nethelpers.ChainPriorityMangle + 10
		spec.Policy = nethelpers.VerdictAccept

		// preamble
		spec.Rules = []network.NfTablesRule{
			// trusted interfaces: loopback, siderolink (both plain Wireguard and Wireguard-over-gRPC tunnel) and kubespan
			{
				MatchIIfName: &network.NfTablesIfNameMatch{
					InterfaceNames: []string{
						"lo",
						constants.SideroLinkName,
						constants.SideroLinkTunnelName,
						constants.KubeSpanLinkName,
					},
					Operator: nethelpers.OperatorEqual,
				},
				AnonCounter: true,
				Verdict:     new(nethelpers.VerdictAccept),
			},
			// conntrack: accept established and related traffic, drop invalid traffic.
			//
			// This applies to both default-accept and default-block modes; otherwise
			// replies to connections initiated by the machine itself might be dropped.
			{
				MatchConntrackState: &network.NfTablesConntrackStateMatch{
					States: []nethelpers.ConntrackState{
						nethelpers.ConntrackStateEstablished,
						nethelpers.ConntrackStateRelated,
					},
				},
				AnonCounter: true,
				Verdict:     new(nethelpers.VerdictAccept),
			},
			{
				MatchConntrackState: &network.NfTablesConntrackStateMatch{
					States: []nethelpers.ConntrackState{
						nethelpers.ConntrackStateInvalid,
					},
				},
				AnonCounter: true,
				Verdict:     new(nethelpers.VerdictDrop),
			},
		}

		defaultAction := cfg.Config().NetworkRules().DefaultAction()

		if defaultAction == nethelpers.DefaultActionBlock {
			spec.Policy = nethelpers.VerdictDrop

			spec.Rules = append(
				spec.Rules,
				// CVE-1999-0524 mitigation: drop timestamp and address mask ICMP requests
				network.NfTablesRule{
					MatchLayer4: &network.NfTablesLayer4Match{
						Protocol: nethelpers.ProtocolICMP,
						MatchICMPType: &network.NfTablesICMPTypeMatch{
							Types: []nethelpers.ICMPType{
								nethelpers.ICMPTypeTimestampRequest,
								nethelpers.ICMPTypeTimestampReply,
								nethelpers.ICMPTypeAddressMaskRequest,
								nethelpers.ICMPTypeAddressMaskReply,
							},
						},
					},
					AnonCounter: true,
					Verdict:     new(nethelpers.VerdictDrop),
				},
				// allow ICMPv6 Neighbor Discovery without a rate limit
				//
				// Neighbor Discovery is not tracked by conntrack, so without this rule it would share the rate limit
				// below with the rest of ICMPv6 traffic. On a busy link the limit gets exhausted by the solicitations
				// for other hosts sharing the solicited-node multicast group, starving address resolution for the machine itself.
				//
				// Genuine Neighbor Discovery messages are always sent with the hop limit of 255 (RFC 4861),
				// so they can only come from the same link.
				network.NfTablesRule{
					MatchLayer4: &network.NfTablesLayer4Match{
						Protocol: nethelpers.ProtocolICMPv6,
						MatchICMPType: &network.NfTablesICMPTypeMatch{
							Types: []nethelpers.ICMPType{
								nethelpers.ICMPv6TypeRouterSolicitation,
								nethelpers.ICMPv6TypeRouterAdvertisement,
								nethelpers.ICMPv6TypeNeighborSolicitation,
								nethelpers.ICMPv6TypeNeighborAdvertisement,
								nethelpers.ICMPv6TypeRedirect,
							},
						},
					},
					MatchHopLimit: &network.NfTablesHopLimitMatch{
						HopLimit: 255,
					},
					AnonCounter: true,
					Verdict:     new(nethelpers.VerdictAccept),
				},
				// allow the rest of ICMP and ICMPv6 with a rate limit
				network.NfTablesRule{
					MatchLayer4: &network.NfTablesLayer4Match{
						Protocol: nethelpers.ProtocolICMP,
					},
					MatchLimit: &network.NfTablesLimitMatch{
						PacketRatePerSecond: 5,
					},
					AnonCounter: true,
					Verdict:     new(nethelpers.VerdictAccept),
				},
				network.NfTablesRule{
					MatchLayer4: &network.NfTablesLayer4Match{
						Protocol: nethelpers.ProtocolICMPv6,
					},
					MatchLimit: &network.NfTablesLimitMatch{
						PacketRatePerSecond: 5,
					},
					AnonCounter: true,
					Verdict:     new(nethelpers.VerdictAccept),
				},
			)

			if hostDNSConfig := cfg.Config().NetworkHostDNSConfig(); hostDNSConfig != nil {
				if hostDNSConfig.ForwardKubeDNSToHost() {
					if k8sNetwork := cfg.Config().K8sNetworkConfig(); k8sNetwork != nil {
						// allow traffic to host DNS
						for _, protocol := range []nethelpers.Protocol{nethelpers.ProtocolUDP, nethelpers.ProtocolTCP} {
							spec.Rules = append(
								spec.Rules,
								network.NfTablesRule{
									MatchSourceAddress: &network.NfTablesAddressMatch{
										IncludeSubnets: slices.Concat(
											k8sNetwork.PodCIDRs(),
											k8sNetwork.ServiceCIDRs(),
										),
									},
									MatchDestinationAddress: &network.NfTablesAddressMatch{
										IncludeSubnets: hostDNSSubnets(k8sNetwork),
									},
									MatchLayer4: &network.NfTablesLayer4Match{
										Protocol: protocol,
										MatchDestinationPort: &network.NfTablesPortMatch{
											Ranges: []network.PortRange{{Lo: 53, Hi: 53}},
										},
									},
									AnonCounter: true,
									Verdict:     new(nethelpers.VerdictAccept),
								},
							)
						}
					}
				}
			}

			if k8sNetwork := cfg.Config().K8sNetworkConfig(); k8sNetwork != nil {
				spec.Rules = append(
					spec.Rules,
					// allow Kubernetes pod/service traffic
					network.NfTablesRule{
						MatchSourceAddress: &network.NfTablesAddressMatch{
							IncludeSubnets: slices.Concat(
								k8sNetwork.PodCIDRs(),
								k8sNetwork.ServiceCIDRs(),
							),
						},
						MatchDestinationAddress: &network.NfTablesAddressMatch{
							IncludeSubnets: slices.Concat(
								k8sNetwork.PodCIDRs(),
								k8sNetwork.ServiceCIDRs(),
							),
						},
						AnonCounter: true,
						Verdict:     new(nethelpers.VerdictAccept),
					},
				)
			}
		}

		for _, rule := range cfg.Config().NetworkRules().Rules() {
			portRanges := rule.PortRanges()

			// sort port ranges, machine config validation ensures that there are no overlaps
			slices.SortFunc(portRanges, func(a, b [2]uint16) int {
				return cmp.Compare(a[0], b[0])
			})

			// if default accept, drop anything that doesn't match the rule
			verdict := nethelpers.VerdictDrop

			if defaultAction == nethelpers.DefaultActionBlock {
				verdict = nethelpers.VerdictAccept
			}

			spec.Rules = append(
				spec.Rules,
				network.NfTablesRule{
					MatchSourceAddress: &network.NfTablesAddressMatch{
						IncludeSubnets: rule.Subnets(),
						ExcludeSubnets: rule.ExceptSubnets(),
						Invert:         defaultAction == nethelpers.DefaultActionAccept,
					},
					MatchLayer4: &network.NfTablesLayer4Match{
						Protocol: rule.Protocol(),
						MatchDestinationPort: &network.NfTablesPortMatch{
							Ranges: xslices.Map(portRanges, func(pr [2]uint16) network.PortRange {
								return network.PortRange{Lo: pr[0], Hi: pr[1]}
							}),
						},
					},
					AnonCounter: true,
					Verdict:     new(verdict),
				},
			)
		}

		return nil
	}
}

func (ctrl *NfTablesChainConfigController) buildPreroutingChain(
	cfg *config.MachineConfig,
	nodeAddresses *network.NodeAddress,
	linkNameResolver *network.LinkResolver,
) func(*network.NfTablesChain) error {
	// convert CIDRs to /32 (/128) prefixes matching only the address itself
	var myAddresses, mySubnetBroadcasts []netip.Prefix

	// built the chain even if the node addresses are not known yet,
	// so that link ingress filtering fails closed in that window
	if nodeAddresses != nil {
		myAddresses = xslices.Map(
			nodeAddresses.TypedSpec().Addresses,
			func(addr netip.Prefix) netip.Prefix {
				return netip.PrefixFrom(addr.Addr(), addr.Addr().BitLen())
			},
		)

		mySubnetBroadcasts = subnetBroadcasts(nodeAddresses.TypedSpec().Addresses)
	}

	defaultLinkIngressDestinations := slices.Concat(myAddresses, mySubnetBroadcasts, implicitLinkIngressDestinations)

	return func(chain *network.NfTablesChain) error {
		spec := chain.TypedSpec()

		spec.Type = nethelpers.ChainTypeFilter
		spec.Hook = nethelpers.ChainHookPrerouting
		spec.Priority = nethelpers.ChainPriorityNATDest - 10
		spec.Policy = nethelpers.VerdictAccept

		defaultAction := cfg.Config().NetworkRules().DefaultAction()

		// preamble
		spec.Rules = []network.NfTablesRule{
			// trusted interfaces: loopback, siderolink (both plain Wireguard and Wireguard-over-gRPC tunnel) and kubespan
			{
				MatchIIfName: &network.NfTablesIfNameMatch{
					InterfaceNames: []string{
						"lo",
						constants.SideroLinkName,
						constants.SideroLinkTunnelName,
						constants.KubeSpanLinkName,
					},
					Operator: nethelpers.OperatorEqual,
				},
				AnonCounter: true,
				Verdict:     new(nethelpers.VerdictAccept),
			},
		}

		for _, linkIngress := range cfg.Config().NetworkLinkIngressConfigs() {
			spec.Rules = append(spec.Rules, networkLinkIngressRule(linkIngress, defaultLinkIngressDestinations, linkNameResolver))
		}

		// ignore (forward) traffic not addressed to the machine unless it was explicitly blocked by the ingress rules above
		spec.Rules = append(spec.Rules,
			network.NfTablesRule{
				MatchDestinationAddress: &network.NfTablesAddressMatch{
					IncludeSubnets: myAddresses,
					Invert:         true,
				},
				AnonCounter: true,
				Verdict:     new(nethelpers.VerdictAccept),
			})

		// drop any 'new' connections to ports outside of the allowed ranges
		for _, rule := range cfg.Config().NetworkRules().Rules() {
			portRanges := rule.PortRanges()

			// sort port ranges, machine config validation ensures that there are no overlaps
			slices.SortFunc(portRanges, func(a, b [2]uint16) int {
				return cmp.Compare(a[0], b[0])
			})

			verdict := nethelpers.VerdictDrop

			if defaultAction == nethelpers.DefaultActionBlock {
				verdict = nethelpers.VerdictAccept
			}

			spec.Rules = append(
				spec.Rules,
				network.NfTablesRule{
					MatchConntrackState: &network.NfTablesConntrackStateMatch{
						States: []nethelpers.ConntrackState{
							nethelpers.ConntrackStateNew,
						},
					},
					MatchSourceAddress: &network.NfTablesAddressMatch{
						IncludeSubnets: rule.Subnets(),
						ExcludeSubnets: rule.ExceptSubnets(),
						Invert:         defaultAction == nethelpers.DefaultActionAccept,
					},
					MatchLayer4: &network.NfTablesLayer4Match{
						Protocol: rule.Protocol(),
						MatchDestinationPort: &network.NfTablesPortMatch{
							Ranges: xslices.Map(portRanges, func(pr [2]uint16) network.PortRange {
								return network.PortRange{Lo: pr[0], Hi: pr[1]}
							}),
						},
					},
					AnonCounter: true,
					Verdict:     new(verdict),
				},
			)
		}

		if defaultAction == nethelpers.DefaultActionBlock {
			// drop any TCP/UDP new connections
			spec.Rules = append(
				spec.Rules,
				network.NfTablesRule{
					MatchConntrackState: &network.NfTablesConntrackStateMatch{
						States: []nethelpers.ConntrackState{
							nethelpers.ConntrackStateNew,
						},
					},
					MatchLayer4: &network.NfTablesLayer4Match{
						Protocol: nethelpers.ProtocolTCP,
					},
					AnonCounter: true,
					Verdict:     new(nethelpers.VerdictDrop),
				},
				network.NfTablesRule{
					MatchConntrackState: &network.NfTablesConntrackStateMatch{
						States: []nethelpers.ConntrackState{
							nethelpers.ConntrackStateNew,
						},
					},
					MatchLayer4: &network.NfTablesLayer4Match{
						Protocol: nethelpers.ProtocolUDP,
					},
					AnonCounter: true,
					Verdict:     new(nethelpers.VerdictDrop),
				},
			)
		}

		return nil
	}
}

// networkLinkIngressRule builds a rule dropping the packets arriving on the link which are not
// destined to one of the allowed destination addresses.
func networkLinkIngressRule(linkIngress cfg.NetworkLinkIngressConfig, defaultDestinations []netip.Prefix, linkNameResolver *network.LinkResolver) network.NfTablesRule {
	destinations := linkIngress.DestinationAddresses()

	if destinations == nil {
		destinations = defaultDestinations
	}

	return network.NfTablesRule{
		MatchIIfName: &network.NfTablesIfNameMatch{
			InterfaceNames: []string{linkNameResolver.Resolve(linkIngress.Name())},
			Operator:       nethelpers.OperatorEqual,
		},
		MatchDestinationAddress: &network.NfTablesAddressMatch{
			IncludeSubnets: destinations,
			Invert:         true,
		},
		AnonCounter: true,
		Verdict:     new(nethelpers.VerdictDrop),
	}
}

func hostDNSSubnets(k8sNetwork cfg.K8sNetworkConfig) []netip.Prefix {
	result := []netip.Addr{hostDNSIPv4}

	for _, podCIDR := range k8sNetwork.PodCIDRs() {
		if podCIDR.Addr().Is6() {
			result = append(result, hostDNSIPv6)
		}
	}

	return xslices.Map(result, func(a netip.Addr) netip.Prefix { return netip.PrefixFrom(a, a.BitLen()) })
}

// subnetBroadcasts returns the directed broadcast addresses of the IPv4 subnets.
func subnetBroadcasts(subnets []netip.Prefix) []netip.Prefix {
	var broadcasts []netip.Prefix

	for _, subnet := range subnets {
		if !subnet.Addr().Is4() || subnet.Bits() >= 31 {
			continue
		}

		addr := subnet.Masked().Addr().As4()

		networkAddr := binary.BigEndian.Uint32(addr[:])
		hostBits := (^uint32(0)) >> subnet.Bits() // all ones, shifted right past the network bits, e.g. 0x000000ff for /24

		binary.BigEndian.PutUint32(addr[:], networkAddr|hostBits)

		broadcasts = append(broadcasts, netip.PrefixFrom(netip.AddrFrom4(addr), 32))
	}

	return broadcasts
}

var (
	hostDNSIPv4 = netip.MustParseAddr(constants.HostDNSAddress)
	hostDNSIPv6 = netip.MustParseAddr(constants.HostDNSAddressV6)

	implicitLinkIngressDestinations = []netip.Prefix{
		netip.MustParsePrefix("255.255.255.255/32"), // IPv4 broadcast
		netip.MustParsePrefix("224.0.0.0/4"),        // IPv4 multicast
		netip.MustParsePrefix("ff00::/8"),           // IPv6 multicast
		netip.MustParsePrefix("fe80::/10"),          // IPv6 link-local
	}
)
