// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package container

//docgen:jsonschema

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"unicode"

	"github.com/dustin/go-humanize"
	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/gen/xslices"
	"github.com/siderolabs/go-pointer"

	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

// validNetworkConditions are the network readiness conditions accepted in dependsOn.network.
//
// These mirror the conditions the network subsystem already reports.
var validNetworkConditions = []string{"addresses", "connectivity", "hostname", "etcfiles"}

// ContainerNetwork configures the container's network namespace.
type ContainerNetwork struct {
	//   description: |
	//     Network mode.
	//
	//     `none` gives the container its own empty network namespace with no host access.
	//     `host` shares the host network namespace, so the container sees every interface and
	//     can bind any port.
	//     `bridge` gives the container its own network namespace, with `interfaces` connected to
	//     host bridges.
	//   values:
	//     - none
	//     - host
	//     - bridge
	//   schema:
	//     type: string
	NetworkMode config.ContainerNetworkMode `yaml:"mode,omitempty"`
	//   description: |
	//     Interfaces of the container's network namespace, required with the `bridge` mode.
	//
	//     Each interface is a veth pair: one end is inside the container, the other is a port
	//     of the host bridge `link`.
	InterfacesConfig []ContainerNetworkInterface `yaml:"interfaces,omitempty" merge:"replace"`
}

// ContainerNetworkInterface is a container interface connected to a host bridge.
type ContainerNetworkInterface struct {
	//   description: |
	//     Name of the interface inside the container.
	//
	//     Must not be one the kernel creates in every network namespace: `lo`, or a tunnel fallback
	//     device such as `sit0`, `tunl0` or `gre0`.
	//   examples:
	//     - value: '"eth0"'
	InterfaceName string `yaml:"name"`
	//   description: |
	//     Name of the host bridge to connect the interface to.
	//   examples:
	//     - value: '"br0"'
	InterfaceLink string `yaml:"link"`
	//   description: |
	//     Addressing of the interface.
	AddressingConfig ContainerAddressing `yaml:"addressing"`
}

// ContainerAddressing configures the addressing of a container interface.
type ContainerAddressing struct {
	//   description: |
	//     Static addresses and routes.
	StaticConfig *ContainerStaticAddressing `yaml:"static,omitempty"`
}

// ContainerStaticAddressing configures static addresses and routes.
type ContainerStaticAddressing struct {
	//   description: |
	//     Addresses with their prefix length.
	//   examples:
	//     - value: >
	//         []meta.Prefix{{Prefix: netip.MustParsePrefix("10.5.0.10/24")}}
	//   schema:
	//     type: array
	//     items:
	//       type: string
	//       pattern: ^[0-9a-f.:]+/\d{1,3}$
	AddressesConfig []meta.Prefix `yaml:"addresses,omitempty"`
	//   description: |
	//     Routes via the interface, added in order.
	//
	//     No two routes of the container may share a destination, nor share one with the prefix route
	//     the kernel adds for an IPv4 address of an earlier or the same interface.
	RoutesConfig []ContainerRoute `yaml:"routes,omitempty"`
}

// ContainerRoute is a route via a container interface.
type ContainerRoute struct {
	//   description: |
	//     Destination prefix; the default route for the gateway's address family if empty.
	//   examples:
	//     - value: >
	//         meta.Prefix{Prefix: netip.MustParsePrefix("10.0.0.0/8")}
	//   schema:
	//     type: string
	//     pattern: ^[0-9a-f.:]+/\d{1,3}$
	RouteDestination meta.Prefix `yaml:"destination,omitempty"`
	//   description: |
	//     Gateway address; an on-link route if empty.
	//
	//     Must be on-link: covered by an address of the interface or by an earlier route without a
	//     gateway, unless it is an IPv6 link-local address.
	//   examples:
	//     - value: >
	//         meta.Addr{Addr: netip.MustParseAddr("10.5.0.1")}
	//   schema:
	//     type: string
	//     pattern: ^[0-9a-f.:]+$
	RouteGateway meta.Addr `yaml:"gateway,omitempty"`
}

// Check interfaces.
var (
	_ config.ContainerNetworkConfig          = &ContainerNetwork{}
	_ config.ContainerNetworkInterfaceConfig = ContainerNetworkInterface{}
	_ config.ContainerAddressingConfig       = ContainerAddressing{}
	_ config.ContainerStaticAddressingConfig = ContainerStaticAddressing{}
	_ config.ContainerRouteConfig            = ContainerRoute{}
	_ config.ContainerResourcesConfig        = &ContainerResources{}
	_ config.ContainerDependsOnConfig        = &ContainerDependsOn{}
)

// Mode implements config.ContainerNetworkConfig interface.
func (n *ContainerNetwork) Mode() config.ContainerNetworkMode {
	if n.NetworkMode == "" {
		return config.ContainerNetworkModeNone
	}

	return n.NetworkMode
}

// Interfaces implements config.ContainerNetworkConfig interface.
func (n *ContainerNetwork) Interfaces() []config.ContainerNetworkInterfaceConfig {
	return xslices.Map(n.InterfacesConfig, func(i ContainerNetworkInterface) config.ContainerNetworkInterfaceConfig { return i })
}

// Name implements config.ContainerNetworkInterfaceConfig interface.
func (i ContainerNetworkInterface) Name() string { return i.InterfaceName }

// Link implements config.ContainerNetworkInterfaceConfig interface.
func (i ContainerNetworkInterface) Link() string { return i.InterfaceLink }

// Addressing implements config.ContainerNetworkInterfaceConfig interface.
func (i ContainerNetworkInterface) Addressing() config.ContainerAddressingConfig {
	return i.AddressingConfig
}

// Static implements config.ContainerAddressingConfig interface.
func (a ContainerAddressing) Static() optional.Optional[config.ContainerStaticAddressingConfig] {
	if a.StaticConfig == nil {
		return optional.None[config.ContainerStaticAddressingConfig]()
	}

	return optional.Some[config.ContainerStaticAddressingConfig](*a.StaticConfig)
}

// Addresses implements config.ContainerStaticAddressingConfig interface.
func (s ContainerStaticAddressing) Addresses() []netip.Prefix {
	return xslices.Map(s.AddressesConfig, func(p meta.Prefix) netip.Prefix { return p.Prefix })
}

// Routes implements config.ContainerStaticAddressingConfig interface.
func (s ContainerStaticAddressing) Routes() []config.ContainerRouteConfig {
	return xslices.Map(s.RoutesConfig, func(r ContainerRoute) config.ContainerRouteConfig { return r })
}

// Destination implements config.ContainerRouteConfig interface.
func (r ContainerRoute) Destination() netip.Prefix { return r.RouteDestination.Prefix }

// Gateway implements config.ContainerRouteConfig interface.
func (r ContainerRoute) Gateway() netip.Addr { return r.RouteGateway.Addr }

// Validate checks the network settings.
func (n *ContainerNetwork) Validate() error {
	switch n.Mode() {
	case config.ContainerNetworkModeNone, config.ContainerNetworkModeHost:
		if len(n.InterfacesConfig) > 0 {
			return fmt.Errorf("network.interfaces is only supported with the %q mode", config.ContainerNetworkModeBridge)
		}

		return nil
	case config.ContainerNetworkModeBridge:
	default:
		return fmt.Errorf("unsupported network mode %q, expected none, host or bridge", n.NetworkMode)
	}

	if len(n.InterfacesConfig) == 0 {
		return fmt.Errorf("network.interfaces is required with the %q mode", config.ContainerNetworkModeBridge)
	}

	var validationErrors error

	seen := map[string]struct{}{}

	for idx, iface := range n.InterfacesConfig {
		field := fmt.Sprintf("network.interfaces[%d]", idx)

		if err := validateLinkName(field+".name", iface.InterfaceName); err != nil {
			validationErrors = errors.Join(validationErrors, err)
		} else if slices.Contains(constants.NetNSInterfaceNames, iface.InterfaceName) {
			validationErrors = errors.Join(validationErrors,
				fmt.Errorf("%s.name %q is reserved: the kernel may create it in every network namespace", field, iface.InterfaceName))
		}

		if _, duplicate := seen[iface.InterfaceName]; duplicate {
			validationErrors = errors.Join(validationErrors, fmt.Errorf("%s.name %q is used more than once", field, iface.InterfaceName))
		}

		seen[iface.InterfaceName] = struct{}{}

		validationErrors = errors.Join(validationErrors,
			validateLinkName(field+".link", iface.InterfaceLink),
			iface.AddressingConfig.validate(field+".addressing"),
		)
	}

	return errors.Join(validationErrors, n.validateRouteDestinations())
}

// validateRouteDestinations rejects two routes to the same destination: they all go to the main
// table with the same metric, so the kernel refuses the second one.
//
// That includes the prefix route the kernel adds for an IPv4 address, which has the same metric. It
// counts once its address is added: the interfaces are set up in order, each address before any
// route. The kernel adds its own routes alongside an existing one rather than failing, so a route
// added before the address is no clash, and neither are two addresses in one prefix. IPv6 prefix
// routes have a metric of their own.
func (n *ContainerNetwork) validateRouteDestinations() error {
	var validationErrors error

	// destination to the field it comes from, or the address the kernel adds it for
	seen := map[netip.Prefix]string{}

	for ifaceIdx, iface := range n.InterfacesConfig {
		if iface.AddressingConfig.StaticConfig == nil {
			continue
		}

		iface.AddressingConfig.StaticConfig.addPrefixRoutes(fmt.Sprintf("network.interfaces[%d].addressing.static", ifaceIdx), seen)

		for routeIdx, route := range iface.AddressingConfig.StaticConfig.RoutesConfig {
			destination, ok := route.effectiveDestination()
			if !ok {
				continue
			}

			field := fmt.Sprintf("network.interfaces[%d].addressing.static.routes[%d]", ifaceIdx, routeIdx)

			if previous, duplicate := seen[destination]; duplicate {
				validationErrors = errors.Join(validationErrors,
					fmt.Errorf("%s has the same destination %s as %s", field, destination, previous))

				continue
			}

			seen[destination] = field
		}
	}

	return validationErrors
}

// addPrefixRoutes records the prefix routes the kernel adds for the IPv4 addresses, unless there is
// a route to the same destination already.
func (s ContainerStaticAddressing) addPrefixRoutes(field string, seen map[netip.Prefix]string) {
	for idx, address := range s.AddressesConfig {
		// a /32 gets no prefix route
		if !address.IsValid() || !address.Addr().Is4() || address.Bits() == 32 {
			continue
		}

		if _, exists := seen[address.Masked()]; !exists {
			seen[address.Masked()] = fmt.Sprintf("the prefix route of %s.addresses[%d]", field, idx)
		}
	}
}

// effectiveDestination is the destination a route is installed for: a route without one is a
// default route of its gateway's family.
func (r ContainerRoute) effectiveDestination() (netip.Prefix, bool) {
	destination, gateway := r.Destination(), r.Gateway()

	switch {
	case destination.IsValid():
		return destination.Masked(), true
	case gateway.Is4():
		return netip.PrefixFrom(netip.IPv4Unspecified(), 0), true
	case gateway.Is6():
		return netip.PrefixFrom(netip.IPv6Unspecified(), 0), true
	default:
		return netip.Prefix{}, false
	}
}

func (a ContainerAddressing) validate(field string) error {
	if a.StaticConfig == nil {
		return fmt.Errorf("%s.static is required", field)
	}

	field += ".static"

	if len(a.StaticConfig.AddressesConfig) == 0 && len(a.StaticConfig.RoutesConfig) == 0 {
		return fmt.Errorf("%s must have at least one address or route", field)
	}

	var validationErrors error

	// Prefixes the interface reaches on-link: those of its addresses, then of each gateway-less route
	// as it is added. Routes are added in order, so only earlier ones count.
	var onLink []netip.Prefix

	for idx, address := range a.StaticConfig.AddressesConfig {
		if !address.IsValid() {
			validationErrors = errors.Join(validationErrors, fmt.Errorf("%s.addresses[%d] is not a valid prefix", field, idx))

			continue
		}

		onLink = append(onLink, address.Masked())
	}

	for idx, route := range a.StaticConfig.RoutesConfig {
		routeField := fmt.Sprintf("%s.routes[%d]", field, idx)

		if err := route.validate(routeField); err != nil {
			validationErrors = errors.Join(validationErrors, err)

			continue
		}

		if !route.Gateway().IsValid() {
			onLink = append(onLink, route.Destination().Masked())

			continue
		}

		validationErrors = errors.Join(validationErrors, route.validateGatewayOnLink(routeField, onLink))
	}

	return validationErrors
}

// validateGatewayOnLink checks the gateway is covered by one of the on-link prefixes: the kernel
// refuses a gateway it can't reach directly.
func (r ContainerRoute) validateGatewayOnLink(field string, onLink []netip.Prefix) error {
	gateway := r.Gateway()

	// every IPv6 interface has a link-local address of its own, so fe80::/64 is always on-link
	if gateway.Is6() && gateway.IsLinkLocalUnicast() {
		return nil
	}

	if slices.ContainsFunc(onLink, func(p netip.Prefix) bool { return p.Contains(gateway) }) {
		return nil
	}

	return fmt.Errorf("%s.gateway %s is not on-link: no address or earlier gateway-less route of the interface covers it", field, gateway)
}

func (r ContainerRoute) validate(field string) error {
	destination, gateway := r.Destination(), r.Gateway()

	switch {
	case !destination.IsValid() && !gateway.IsValid():
		return fmt.Errorf("%s must have a destination or a gateway", field)
	case destination.IsValid() && gateway.IsValid() && destination.Addr().Is4() != gateway.Is4():
		return fmt.Errorf("%s destination and gateway address families differ", field)
	default:
		return nil
	}
}

// validateLinkName checks a link name against the kernel's rules (dev_valid_name).
func validateLinkName(field, name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%s is required", field)
	case len(name) > 15:
		return fmt.Errorf("%s %q must not exceed 15 bytes", field, name)
	case name == "." || name == "..":
		return fmt.Errorf("%s must not be %q", field, name)
	case strings.ContainsAny(name, "/:"):
		return fmt.Errorf("%s %q must not contain '/' or ':'", field, name)
	}

	for _, r := range name {
		if !unicode.IsPrint(r) || unicode.IsSpace(r) {
			return fmt.Errorf("%s %q must not contain whitespace or non-printable characters", field, name)
		}
	}

	return nil
}

// ContainerResources configures cgroup v2 resource limits.
type ContainerResources struct {
	//   description: |
	//     Hard ceilings the container cannot exceed.
	Limits *ContainerResourceLimits `yaml:"limits,omitempty"`
}

// ContainerResourceLimits are hard ceilings.
type ContainerResourceLimits struct {
	//   description: |
	//     CPU ceiling in millicores, mapped onto cgroup v2 `cpu.max`.
	//
	//     `1000m` is one core.
	//   examples:
	//     - value: '"1500m"'
	//   schema:
	//     type: string
	CPU string `yaml:"cpu,omitempty"`
	//   description: |
	//     Memory ceiling, mapped onto cgroup v2 `memory.max`.
	//
	//     Exceeding it OOM-kills the container.
	//   examples:
	//     - value: '"512MiB"'
	//   schema:
	//     type: string
	Memory string `yaml:"memory,omitempty"`
	//   description: |
	//     Swap ceiling, mapped onto cgroup v2 `memory.swap.max`.
	//
	//     `0` keeps the container's memory out of swap entirely, so its memory ceiling is enforced
	//     by the OOM killer rather than by swapping. Unset leaves the container free to use the
	//     node's swap.
	//   examples:
	//     - value: '"0"'
	//   schema:
	//     type: string
	Swap string `yaml:"swap,omitempty"`
}

// MemoryLimit implements config.ContainerResourcesConfig interface.
func (r *ContainerResources) MemoryLimit() optional.Optional[uint64] {
	if r.Limits == nil || r.Limits.Memory == "" {
		return optional.None[uint64]()
	}

	size, err := humanize.ParseBytes(r.Limits.Memory)
	if err != nil {
		return optional.None[uint64]()
	}

	return optional.Some(size)
}

// SwapLimit implements config.ContainerResourcesConfig interface.
func (r *ContainerResources) SwapLimit() optional.Optional[uint64] {
	if r.Limits == nil || r.Limits.Swap == "" {
		return optional.None[uint64]()
	}

	size, err := humanize.ParseBytes(r.Limits.Swap)
	if err != nil {
		return optional.None[uint64]()
	}

	return optional.Some(size)
}

// CPULimit implements config.ContainerResourcesConfig interface.
func (r *ContainerResources) CPULimit() optional.Optional[uint64] {
	if r.Limits == nil || r.Limits.CPU == "" {
		return optional.None[uint64]()
	}

	millicores, err := meta.ParseMillicores(r.Limits.CPU)
	if err != nil {
		return optional.None[uint64]()
	}

	return optional.Some(millicores)
}

// Validate checks the resource settings.
func (r *ContainerResources) Validate() error {
	var validationErrors error

	if r.Limits == nil {
		return validationErrors
	}

	if r.Limits.Memory != "" {
		if _, err := humanize.ParseBytes(r.Limits.Memory); err != nil {
			validationErrors = errors.Join(validationErrors,
				fmt.Errorf("limits.memory %q is not a valid size: %w", r.Limits.Memory, err))
		}
	}

	if r.Limits.Swap != "" {
		if _, err := humanize.ParseBytes(r.Limits.Swap); err != nil {
			validationErrors = errors.Join(validationErrors,
				fmt.Errorf("limits.swap %q is not a valid size: %w", r.Limits.Swap, err))
		}
	}

	if r.Limits.CPU != "" {
		if _, err := meta.ParseMillicores(r.Limits.CPU); err != nil {
			validationErrors = errors.Join(validationErrors, fmt.Errorf("limits.cpu %w", err))
		}
	}

	return validationErrors
}

// ContainerDependsOn gates container startup on external conditions.
type ContainerDependsOn struct {
	//   description: |
	//     Host paths which must exist before the container starts.
	//
	//     Polled, so a path that never appears leaves the container waiting indefinitely.
	//   examples:
	//     - value: '[]string{"/var/mnt/web-content"}'
	PathsConfig []string `yaml:"paths,omitempty"`
	//   description: |
	//     Network readiness conditions which must be satisfied.
	//   values:
	//     - addresses
	//     - connectivity
	//     - hostname
	//     - etcfiles
	NetworkConfig []string `yaml:"network,omitempty"`
	// docgen:nodoc
	//
	// Deprecated: Use `network` instead.
	NetworksConfig []string `yaml:"networks,omitempty"`
	//   description: |
	//     Whether the clock must be synchronized before the container starts.
	TimeConfig *bool `yaml:"time,omitempty"`
	//   description: |
	//     Other containers, by document name, which must be running first, or have succeeded.
	//
	//     An entry is either the name of a container which must be running and healthy, or a name with
	//     a condition.
	//
	//     On shutdown, reboot and upgrade, the container is stopped before them, as long as that fits
	//     into the time the shutdown gives the containers. The order applies to the containers on the
	//     same node only.
	//
	//     Cycles are rejected when the machine configuration is applied.
	//   examples:
	//     - value: >
	//         []ContainerDependency{{DependencyName: "migrate", DependencyCondition: config.ContainerDependencyConditionSucceeded}, {DependencyName: "db"}}
	//   schema:
	//     type: array
	//     items:
	//       oneOf:
	//         - type: string
	//         - $ref: "#/$defs/container.ContainerDependency"
	ContainersConfig []ContainerDependency `yaml:"containers,omitempty"`
}

// ContainerDependency is a container which must be running, or have succeeded, first.
type ContainerDependency struct {
	//   description: |
	//     Name of the ContainerConfig document.
	DependencyName string `yaml:"name"`
	//   description: |
	//     `running` (the default) waits for the container to be running and healthy, `succeeded` for
	//     it to have exited with code 0 and not to be restarted, e.g. a container preparing what this one
	//     needs. It is checked again on every boot, as the containers run again.
	//   values:
	//     - running
	//     - succeeded
	//   schema:
	//     type: string
	DependencyCondition config.ContainerDependencyCondition `yaml:"condition,omitempty"`
}

var _ config.ContainerDependencyConfig = ContainerDependency{}

// Name implements config.ContainerDependencyConfig interface.
func (d ContainerDependency) Name() string { return d.DependencyName }

// Condition implements config.ContainerDependencyConfig interface.
func (d ContainerDependency) Condition() config.ContainerDependencyCondition {
	if d.DependencyCondition == "" {
		return config.ContainerDependencyConditionRunning
	}

	return d.DependencyCondition
}

// UnmarshalYAML accepts a plain name as well.
func (d *ContainerDependency) UnmarshalYAML(unmarshal func(any) error) error {
	var name string

	if err := unmarshal(&name); err == nil {
		*d = ContainerDependency{DependencyName: name}

		return nil
	}

	type containerDependency ContainerDependency

	return unmarshal((*containerDependency)(d))
}

// MarshalYAML writes a dependency without a condition as a plain name.
func (d ContainerDependency) MarshalYAML() (any, error) {
	if d.DependencyCondition == "" {
		return d.DependencyName, nil
	}

	type containerDependency ContainerDependency

	return containerDependency(d), nil
}

// Paths implements config.ContainerDependsOnConfig interface.
func (d *ContainerDependsOn) Paths() []string { return d.PathsConfig }

// Network implements config.ContainerDependsOnConfig interface.
//
// The deprecated `networks` key is used only when `network` is empty.
func (d *ContainerDependsOn) Network() []string {
	if len(d.NetworkConfig) > 0 {
		return d.NetworkConfig
	}

	return d.NetworksConfig
}

// Time implements config.ContainerDependsOnConfig interface.
func (d *ContainerDependsOn) Time() bool {
	return pointer.SafeDeref(d.TimeConfig)
}

// Containers implements config.ContainerDependsOnConfig interface.
func (d *ContainerDependsOn) Containers() []config.ContainerDependencyConfig {
	return xslices.Map(d.ContainersConfig, func(d ContainerDependency) config.ContainerDependencyConfig { return d })
}

// Validate checks the dependency settings.
//
// selfName is the name of the owning document, used to reject self-dependency.
func (d *ContainerDependsOn) Validate(selfName string) error {
	var validationErrors error

	for _, path := range d.PathsConfig {
		validationErrors = errors.Join(validationErrors, ValidateAbsPath("dependsOn.paths entry", path))
	}

	for _, condition := range d.Network() {
		if !slices.Contains(validNetworkConditions, condition) {
			validationErrors = errors.Join(validationErrors,
				fmt.Errorf("unsupported dependsOn.network condition %q", condition))
		}
	}

	seen := map[string]struct{}{}

	for _, dependency := range d.ContainersConfig {
		name := dependency.DependencyName

		if name == "" {
			validationErrors = errors.Join(validationErrors, errors.New("dependsOn.containers entry must not be empty"))

			continue
		}

		if name == selfName {
			validationErrors = errors.Join(validationErrors,
				fmt.Errorf("container %q cannot depend on itself", selfName))
		}

		if _, duplicate := seen[name]; duplicate {
			validationErrors = errors.Join(validationErrors, fmt.Errorf("dependsOn.containers lists %q more than once", name))
		}

		seen[name] = struct{}{}

		switch dependency.Condition() {
		case config.ContainerDependencyConditionRunning, config.ContainerDependencyConditionSucceeded:
		default:
			validationErrors = errors.Join(validationErrors,
				fmt.Errorf("unsupported dependsOn.containers condition %q, expected running or succeeded", dependency.DependencyCondition))
		}
	}

	return validationErrors
}
