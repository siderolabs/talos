// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package config

import (
	"net/netip"
	"time"

	"github.com/siderolabs/gen/optional"

	"github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
)

// NetworkRuleConfig defines the interface to access network firewall configuration.
type NetworkRuleConfig interface {
	NetworkRuleConfigRules
	NetworkRuleConfigDefaultAction
}

// NetworkRuleConfigRules defines the interface to access network firewall configuration.
type NetworkRuleConfigRules interface {
	Rules() []NetworkRule
}

// NetworkRuleConfigDefaultAction defines the interface to access network firewall configuration.
type NetworkRuleConfigDefaultAction interface {
	DefaultAction() nethelpers.DefaultAction
}

// NetworkRuleConfigSignal is used to signal documents which implement either of the NetworkRuleConfig interfaces.
type NetworkRuleConfigSignal interface {
	NetworkRuleConfigSignal()
}

// NetworkRule defines a network firewall rule.
type NetworkRule interface {
	Protocol() nethelpers.Protocol
	PortRanges() [][2]uint16
	Subnets() []netip.Prefix
	ExceptSubnets() []netip.Prefix
}

// WrapNetworkRuleConfigList wraps a list of NetworkConfig into a single NetworkConfig aggregating the results.
func WrapNetworkRuleConfigList(configs ...NetworkRuleConfigSignal) NetworkRuleConfig {
	return networkRuleConfigWrapper(configs)
}

type networkRuleConfigWrapper []NetworkRuleConfigSignal

func (w networkRuleConfigWrapper) DefaultAction() nethelpers.DefaultAction {
	// DefaultAction zero value is 'accept' which is the default config value as well.
	return findFirstValue(
		filterDocuments[NetworkRuleConfigDefaultAction](w),
		func(c NetworkRuleConfigDefaultAction) nethelpers.DefaultAction {
			return c.DefaultAction()
		},
	)
}

func (w networkRuleConfigWrapper) Rules() []NetworkRule {
	return aggregateValues(
		filterDocuments[NetworkRuleConfigRules](w),
		func(c NetworkRuleConfigRules) []NetworkRule {
			return c.Rules()
		},
	)
}

// NetworkLinkIngressConfig defines an ingress filtering configuration for a single link.
type NetworkLinkIngressConfig interface {
	NamedDocument
	DestinationAddresses() []netip.Prefix
}

// EthernetConfig defines a network interface configuration.
type EthernetConfig interface {
	NamedDocument
	Rings() EthernetRingsConfig
	Channels() EthernetChannelsConfig
	Features() map[string]bool
	WakeOnLAN() []nethelpers.WOLMode
	FlowControl() EthernetFlowControlConfig
	LinkSelector() cel.Expression
}

// EthernetRingsConfig defines a configuration for Ethernet link rings.
type EthernetRingsConfig struct {
	RX           *uint32
	TX           *uint32
	RXMini       *uint32
	RXJumbo      *uint32
	RXBufLen     *uint32
	CQESize      *uint32
	TXPush       *bool
	RXPush       *bool
	TXPushBufLen *uint32
	TCPDataSplit *bool
}

// EthernetChannelsConfig defines a configuration for Ethernet link channels.
type EthernetChannelsConfig struct {
	RX       *uint32
	TX       *uint32
	Other    *uint32
	Combined *uint32
}

// EthernetFlowControlConfig defines a configuration for Ethernet link flow control.
type EthernetFlowControlConfig struct {
	RX      *bool
	TX      *bool
	Autoneg *bool
}

// NetworkStaticHostConfig defines a static host configuration.
type NetworkStaticHostConfig interface {
	IP() string
	Aliases() []string
}

// NetworkHostnameConfig defines a hostname configuration.
type NetworkHostnameConfig interface {
	Hostname() string
	AutoHostname() nethelpers.AutoHostnameKind
}

// NetworkResolver is a single instance of a DNS resolver configuration.
type NetworkResolver struct {
	Addr          netip.Addr
	Protocol      nethelpers.DNSProtocol
	TLSServerName string
}

// NetworkResolverConfig defines a resolver configuration.
type NetworkResolverConfig interface {
	Resolvers() []NetworkResolver
	// SearchDomains returns the configured search domains.
	//
	// An absent value means search domains are not configured (inherit from other layers);
	// a present (possibly empty) value overrides search domains from DHCP or platform.
	SearchDomains() optional.Optional[[]string]
	DisableSearchDomain() bool
}

// NetworkTimeSyncConfig defines the requirements for a config that pertains to time related
// options.
type NetworkTimeSyncConfig interface {
	Disabled() bool
	Servers() []string
	BootTimeout() time.Duration
	UseNTS() bool
}

// NetworkPhysicalLinkConfig defines a physical network link configuration.
type NetworkPhysicalLinkConfig interface {
	PhysicalLinkConfig()
	NetworkCommonLinkConfig
}

// NetworkDummyLinkConfig defines a dummy network link configuration.
type NetworkDummyLinkConfig interface {
	DummyLinkConfig()
	NetworkHardwareAddressConfig
	NetworkCommonLinkConfig
}

// NetworkVethConfig defines a veth pair configuration.
type NetworkVethConfig interface {
	NetworkCommonLinkConfig

	NetworkVethConfigSignal()
	Peer() NetworkCommonLinkConfig
}

// NetworkHardwareAddressConfig defines a hardware (MAC) address configuration.
type NetworkHardwareAddressConfig interface {
	HardwareAddress() optional.Optional[nethelpers.HardwareAddr]
}

// NetworkCommonLinkConfig defines common configuration for network links.
type NetworkCommonLinkConfig interface {
	NamedDocument
	Up() optional.Optional[bool]
	MTU() optional.Optional[uint32]
	Addresses() []NetworkAddressConfig
	Routes() []NetworkRouteConfig
	Multicast() optional.Optional[bool]
}

// NetworkAdditionalLinkConfigs defines additional link configurations for a network link.
// This is used for links that can have multiple configurations, such as veth pairs.
type NetworkAdditionalLinkConfigs interface {
	AdditionalLinkConfigs() []NetworkCommonLinkConfig
}

// NetworkAddressConfig defines a network address configuration.
type NetworkAddressConfig interface {
	Address() netip.Prefix
	RoutePriority() optional.Optional[uint32]
	Scope() nethelpers.Scope
}

// NetworkRouteConfig defines a network route configuration.
type NetworkRouteConfig interface {
	Destination() optional.Optional[netip.Prefix]
	Gateway() optional.Optional[netip.Addr]
	Source() optional.Optional[netip.Addr]
	MTU() optional.Optional[uint32]
	Metric() optional.Optional[uint32]
	Table() optional.Optional[nethelpers.RoutingTable]
}

// NetworkLinkAliasConfig defines a network link alias configuration.
type NetworkLinkAliasConfig interface {
	NamedDocument
	LinkSelector() cel.Expression
	IsPatternAlias() bool
}

// NetworkDHCPConfig defines a DHCP configuration for a network link.
type NetworkDHCPConfig interface {
	NamedDocument
	NetworkDHCPConfig()
}

// NetworkDHCPv4Config defines a DHCPv4 configuration for a network link.
type NetworkDHCPv4Config interface {
	NamedDocument
	NetworkDHCPConfig
	NetworkDHCPv4Config() // signal method
	RouteMetric() optional.Optional[uint32]
	IgnoreHostname() optional.Optional[bool]
	IgnoreRoutes() optional.Optional[bool]
	ClientIdentifier() nethelpers.ClientIdentifier
	DUIDRaw() optional.Optional[nethelpers.HardwareAddr]
}

// NetworkDHCPv6Config defines a DHCPv6 configuration for a network link.
type NetworkDHCPv6Config interface {
	NamedDocument
	NetworkDHCPConfig
	NetworkDHCPv6Config() // signal method
	RouteMetric() optional.Optional[uint32]
	IgnoreHostname() optional.Optional[bool]
	ClientIdentifier() nethelpers.ClientIdentifier
	DUIDRaw() optional.Optional[nethelpers.HardwareAddr]
}

// NetworkVirtualIPConfig defines a common virtual IP configuration.
//
//nolint:iface
type NetworkVirtualIPConfig interface {
	NamedDocument
	Link() string
	VIP() netip.Addr
}

// NetworkLayer2VIPConfig defines a Layer 2 VIP configuration.
//
//nolint:iface
type NetworkLayer2VIPConfig interface {
	NetworkVirtualIPConfig
}

// NetworkHCloudVIPConfig defines a Hetzner Cloud VIP configuration.
type NetworkHCloudVIPConfig interface {
	NetworkVirtualIPConfig
	HCloudAPIToken() string
}

// NetworkAnycastVIPConfig defines an anycast VIP configuration.
//
// Ddoesn't satisfy NetworkVirtualIPConfig,
// as anycast VIPs must not be picked up by the Layer 2 VIP operator.
type NetworkAnycastVIPConfig interface {
	NamedDocument
	AnycastVIPConfig() // signal method
	Link() string
	Address() netip.Addr
}

// NetworkVLANConfig defines a VLAN link configuration.
type NetworkVLANConfig interface {
	NamedDocument
	NetworkCommonLinkConfig
	VLANConfig()
	VLANID() uint16
	ParentLink() string
	VLANMode() optional.Optional[nethelpers.VLANProtocol]
}

// NetworkBondConfig defines a bond link configuration.
//
//nolint:interfacebloat
type NetworkBondConfig interface {
	NamedDocument
	NetworkCommonLinkConfig
	NetworkHardwareAddressConfig
	BondConfig()
	Links() []string
	Mode() nethelpers.BondMode
	MIIMon() optional.Optional[uint32]
	UpDelay() optional.Optional[uint32]
	DownDelay() optional.Optional[uint32]
	UseCarrier() optional.Optional[bool]
	XmitHashPolicy() optional.Optional[nethelpers.BondXmitHashPolicy]
	ARPInterval() optional.Optional[uint32]
	ARPIPTargets() []netip.Addr
	NSIP6Targets() []netip.Addr
	ARPValidate() optional.Optional[nethelpers.ARPValidate]
	ARPAllTargets() optional.Optional[nethelpers.ARPAllTargets]
	LACPRate() optional.Optional[nethelpers.LACPRate]
	FailOverMAC() optional.Optional[nethelpers.FailOverMAC]
	ADSelect() optional.Optional[nethelpers.ADSelect]
	ADActorSysPrio() optional.Optional[uint16]
	ADUserPortKey() optional.Optional[uint16]
	ADLACPActive() optional.Optional[nethelpers.ADLACPActive]
	Primary() optional.Optional[string]
	PrimaryReselect() optional.Optional[nethelpers.PrimaryReselect]
	ResendIGMP() optional.Optional[uint32]
	MinLinks() optional.Optional[uint32]
	LPInterval() optional.Optional[uint32]
	PacketsPerSlave() optional.Optional[uint32]
	NumPeerNotif() optional.Optional[uint8]
	TLBDynamicLB() optional.Optional[uint8]
	AllSlavesActive() optional.Optional[uint8]
	PeerNotifyDelay() optional.Optional[uint32]
	MissedMax() optional.Optional[uint8]
}

// NetworkBridgeConfig defines a bridge link configuration.
type NetworkBridgeConfig interface {
	NamedDocument
	NetworkCommonLinkConfig
	NetworkHardwareAddressConfig
	BridgeConfig()
	Links() []string
	STP() BridgeSTPConfig
	VLAN() BridgeVLANConfig
}

// BridgeSTPConfig is a bridge STP (Spanning Tree Protocol) configuration.
type BridgeSTPConfig interface {
	Enabled() optional.Optional[bool]
}

// BridgeVLANConfig is a bridge VLAN configuration.
type BridgeVLANConfig interface {
	FilteringEnabled() optional.Optional[bool]
}

// NetworkVRFConfig defines a vrf link configuration.
type NetworkVRFConfig interface {
	NamedDocument
	NetworkCommonLinkConfig
	NetworkHardwareAddressConfig
	VRFConfig()
	Links() []string
	Table() nethelpers.RoutingTable
}

// NetworkVXLANConfig defines a vxlan link configuration.
type NetworkVXLANConfig interface {
	NamedDocument
	NetworkCommonLinkConfig
	NetworkHardwareAddressConfig
	VXLANConfig()
	ID() uint32
	Local() optional.Optional[netip.Addr]
	Group() optional.Optional[netip.Addr]
	Parent() string
	Port() optional.Optional[uint16]
	Learning() optional.Optional[bool]
}

// NetworkWireguardConfig defines a Wireguard link configuration.
type NetworkWireguardConfig interface {
	NamedDocument
	NetworkCommonLinkConfig
	WireguardConfig()
	PrivateKey() string
	ListenPort() optional.Optional[int]
	FirewallMark() optional.Optional[int]
	Peers() []NetworkWireguardPeerConfig
}

// NetworkMacVLANConfig defines a macvlan link configuration.
type NetworkMacVLANConfig interface {
	NamedDocument
	NetworkCommonLinkConfig
	NetworkHardwareAddressConfig
	MacVLANConfig()
	Parent() string
	Mode() optional.Optional[nethelpers.MacvlanMode]
}

// NetworkWireguardPeerConfig defines a Wireguard peer configuration.
type NetworkWireguardPeerConfig interface {
	PublicKey() string
	PresharedKey() optional.Optional[string]
	Endpoint() optional.Optional[string]
	AllowedIPs() []netip.Prefix
	PersistentKeepalive() optional.Optional[time.Duration]
}

// NetworkKubeSpanConfig configures KubeSpan feature.
type NetworkKubeSpanConfig interface {
	Enabled() bool
	ForceRouting() bool
	AdvertiseKubernetesNetworks() bool
	HarvestExtraEndpoints() bool
	MTU() uint32
	Filters() NetworkKubeSpanFilters
}

// NetworkKubeSpanFilters configures KubeSpan filters.
type NetworkKubeSpanFilters interface {
	Endpoints() []string
	PeerEndpoints() []string
	ExcludeAdvertisedNetworks() []netip.Prefix
}

// NetworkCommonProbeConfig defines a network connectivity probe configuration.
type NetworkCommonProbeConfig interface {
	NamedDocument
	Interval() time.Duration
	FailureThreshold() int
}

// NetworkTCPProbeConfig defines a TCP probe configuration.
type NetworkTCPProbeConfig interface {
	NetworkCommonProbeConfig
	Endpoint() string
	Timeout() time.Duration
}

// NetworkBlackholeRouteConfig defines a blackhole route configuration.
type NetworkBlackholeRouteConfig interface {
	NamedDocument
	BlackholeRouteConfig()
	Metric() optional.Optional[uint32]
}

// NetworkRoutingRuleConfig defines a policy routing rule configuration.
//
//nolint:interfacebloat
type NetworkRoutingRuleConfig interface {
	NamedDocument
	RoutingRuleConfig()
	Src() optional.Optional[netip.Prefix]
	Dst() optional.Optional[netip.Prefix]
	Table() nethelpers.RoutingTable
	Action() nethelpers.RoutingRuleAction
	Priority() uint32
	IIFName() string
	OIFName() string
	FwMark() uint32
	FwMask() uint32
}

// NetworkHostDNSConfig defines a host DNS configuration.
type NetworkHostDNSConfig interface {
	HostDNSEnabled() bool
	ForwardKubeDNSToHost() bool
	ResolveMemberNames() bool
	LogLevel() string
}

// NetworkHTTPProbeConfig defines an HTTP probe configuration.
type NetworkHTTPProbeConfig interface {
	NetworkCommonProbeConfig
	URL() meta.URL
	Timeout() time.Duration
}

// NetworkBGPInstanceConfig defines a native BGP routing instance configuration.
//
//nolint:interfacebloat
type NetworkBGPInstanceConfig interface {
	NamedDocument
	// BGPInstanceConfigSignal is a signal method for documents implementing this interface.
	BGPInstanceConfigSignal()
	// VRF is the Linux VRF link used by the instance; empty means the default routing domain.
	VRF() string
	// LocalASN is the local autonomous system number.
	LocalASN() uint32
	// RouterID is the BGP router-id; zero value means derive it from an advertised address.
	RouterID() netip.Addr
	// RouteSource is the preferred source address set on BGP-installed routes (kernel src / RTA_PREFSRC);
	// zero value lets the kernel select the source.
	RouteSource() netip.Addr
	// AdvertiseLinks lists link names or aliases whose addresses are originated as connected networks using their configured prefix lengths.
	AdvertiseLinks() []string
	// Multipath enables ECMP (multiple best paths) for received routes.
	Multipath() bool
	// MaxPaths caps the number of installed ECMP next-hops; zero installs all best paths.
	MaxPaths() uint8
	// InstallRoutes reports whether neighbor-learned routes should be installed into the Linux FIB.
	InstallRoutes() bool
	// ImportRoutes lists one-way route imports from other BGP instances.
	ImportRoutes() []NetworkBGPImportRoute
	// Neighbors lists the configured BGP neighbors.
	Neighbors() []NetworkBGPNeighbor
}

// NetworkBGPImportRoute defines selected routes imported from another BGP instance.
type NetworkBGPImportRoute interface {
	// BGPInstance is the name of the source BGP instance.
	BGPInstance() string
	// Prefixes lists covering selectors for routes learned by the source instance.
	Prefixes() []netip.Prefix
}

// NetworkBGPNeighbor defines a single BGP neighbor.
type NetworkBGPNeighbor interface {
	// Address is the neighbor IP for a numbered session; zero value when the session is unnumbered.
	Address() netip.Addr
	// Link is the link name for an unnumbered (IPv6 link-local) session; empty when numbered.
	Link() string
	// PeerASN is the expected peer ASN; zero means accept any ASN (eBGP "external").
	PeerASN() uint32
	// LocalASN is the local ASN override; zero means use the instance ASN.
	LocalASN() uint32
	// Passive reports whether the local speaker waits for the neighbor to connect.
	Passive() bool
	// HoldTime is the BGP hold timer; zero means use the implementation default.
	HoldTime() time.Duration
	// BFD returns this neighbor's BFD configuration, or nil when BFD is disabled.
	BFD() NetworkBGPBFD
	// AuthPassword is the TCP MD5 signature password; empty disables authentication.
	AuthPassword() string
	// EBGPMultiHop will enable eBGP with multi hope feature (setting the TTL of the BGP packet to higher than 1).
	EBGPMultiHop() uint32
	// GracefulRestart returns this neighbor's graceful restart helper configuration, or nil when graceful restart is disabled.
	GracefulRestart() NetworkBGPGracefulRestart
}

// NetworkBGPGracefulRestart defines BGP graceful restart helper parameters for a BGP neighbor.
type NetworkBGPGracefulRestart interface {
	// Notification reports whether routes are also retained when the session ends with a NOTIFICATION message (RFC 8538 N-bit).
	Notification() bool
}

// NetworkBGPBFD defines BFD parameters for a BGP neighbor.
type NetworkBGPBFD interface {
	// TransmitInterval is the desired minimum transmit interval.
	TransmitInterval() time.Duration
	// ReceiveInterval is the required minimum receive interval.
	ReceiveInterval() time.Duration
	// DetectMultiplier is the BFD detection multiplier; zero means use the implementation default.
	DetectMultiplier() uint8
}
