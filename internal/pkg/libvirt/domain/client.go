// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package domain manages transient QEMU domains owned by this machine.
package domain

import (
	"context"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	libvirt "github.com/digitalocean/go-libvirt"
	"github.com/digitalocean/go-libvirt/socket/dialers"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"libvirt.org/go/libvirtxml"

	"github.com/siderolabs/talos/pkg/machinery/constants"
)

const (
	// operationTimeout bounds connecting and each ordinary RPC of a bounded session.
	operationTimeout = 5 * time.Second
	// lifecycleOperationTimeout bounds a session which starts or stops domains.
	lifecycleOperationTimeout = 2 * time.Minute
	// mediaChangeTimeout bounds one medium change: libvirt waits on the guest to open its tray.
	mediaChangeTimeout = 15 * time.Second
)

// Connector opens bounded sessions against one modular QEMU daemon.
type Connector struct {
	socket string
	uri    string
}

// New configures the daemon endpoint without opening a connection.
func New(socket, uri string) *Connector {
	return &Connector{socket: socket, uri: uri}
}

// Open bounds dialing, handshake, operations, and disconnect. go-libvirt RPCs
// have no context argument, so cancellation closes the transport.
func (c *Connector) Open(ctx context.Context) (Client, error) {
	return c.openWithTimeout(ctx, operationTimeout)
}

// OpenLifecycle opens a session with the budget domain start and stop need.
func (c *Connector) OpenLifecycle(ctx context.Context) (Client, error) {
	return c.openWithTimeout(ctx, lifecycleOperationTimeout)
}

func (c *Connector) openWithTimeout(ctx context.Context, timeout time.Duration) (Client, error) {
	dialCtx, dialCancel := context.WithTimeout(ctx, timeout)
	defer dialCancel()

	conn, err := (&net.Dialer{}).DialContext(dialCtx, "unix", c.socket)
	if err != nil {
		return nil, err
	}

	stopDialClose := context.AfterFunc(dialCtx, func() { closeTransport(conn) })
	defer stopDialClose()

	// A watchdog rather than a deadline, so a slow operation can be granted more time via extend.
	sessionCtx, cancel := context.WithCancelCause(ctx)
	watchdog := time.AfterFunc(timeout, func() { cancel(errSessionTimedOut) })

	client, err := c.openConn(sessionCtx, conn, func() {
		watchdog.Stop()
		cancel(nil)
	})
	if err != nil {
		return nil, err
	}

	client.watchdog = watchdog
	client.budget = timeout

	return client, nil
}

// OpenPersistent opens one inventory session for an event-driven controller.
// Only connection establishment is time-bounded; the caller closes the session.
func (c *Connector) OpenPersistent(ctx context.Context) (Client, error) {
	startupCtx, startupCancel := context.WithTimeout(ctx, operationTimeout)
	defer startupCancel()

	conn, err := (&net.Dialer{}).DialContext(startupCtx, "unix", c.socket)
	if err != nil {
		return nil, err
	}

	stopStartupClose := context.AfterFunc(startupCtx, func() { closeTransport(conn) })
	defer stopStartupClose()

	sessionCtx, cancel := context.WithCancel(ctx)

	return c.OpenConn(sessionCtx, conn, cancel)
}

// OpenConn connects over an already-connected transport for this connector.
// It takes ownership of conn and cancel; ctx must bound the full session.
func (c *Connector) OpenConn(ctx context.Context, conn net.Conn, cancel context.CancelFunc) (Client, error) {
	client, err := c.openConn(ctx, conn, cancel)
	if err != nil {
		return nil, err
	}

	return client, nil
}

func (c *Connector) openConn(ctx context.Context, conn net.Conn, cancel context.CancelFunc) (*client, error) {
	rpc := libvirt.NewWithDialer(dialers.NewAlreadyConnected(conn))
	client := &client{rpc: rpc, conn: conn, ctx: ctx, cancel: cancel}

	client.stopClose = context.AfterFunc(ctx, func() { closeTransport(conn) })
	if err := rpc.ConnectToURI(libvirt.ConnectURI(c.uri)); err != nil {
		client.Close()

		return nil, err
	}

	client.disconnect = rpc.Disconnect

	return client, nil
}

// Changing the namespace changes ownership of all existing domains.
var namespace = uuid.NewHash(sha256.New(), uuid.NameSpaceURL, []byte("https://talos.dev/virtual-machine-domains"), 8)

// UUID derives a stable, host-specific domain identity from a validated machine UUID and name.
func UUID(machine uuid.UUID, name string) uuid.UUID {
	return uuid.NewHash(sha256.New(), namespace, append(machine[:], []byte(name)...), 8)
}

// ParseMachineUUID validates the machine UUID every domain of a host is named under, as published
// by SystemInformation. A nil UUID is refused: it would name every host's domains alike.
func ParseMachineUUID(machine string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(machine)
	if err != nil || parsed == uuid.Nil {
		return uuid.Nil, fmt.Errorf("invalid machine UUID %q", machine)
	}

	return parsed, nil
}

// Domain identifies a domain by name and UUID; it does not prove ownership.
type Domain struct {
	Name string
	UUID uuid.UUID
}

// Info holds selected fields from libvirt DomainGetInfo. Memory is in KiB.
type Info struct {
	State        uint32
	MaxMemoryKiB uint64
	MemoryKiB    uint64
	VCPUs        uint32
}

// GuestInterface is one network interface as reported by the qemu-guest-agent.
type GuestInterface struct {
	Name         string
	HardwareAddr string
	IPs          []netip.Prefix
}

// Client represents one bounded reconciliation session; callers must Close it.
type Client interface {
	Domains() ([]Domain, error)
	Active(Domain) (bool, error)
	Info(Domain) (Info, error)
	GuestInterfaces(Domain) ([]GuestInterface, error)
	Definition(Domain) (Definition, error)
	Start(Domain, string, ...StartOption) error
	Shutdown(Domain) error
	Reboot(Domain) error
	Remove(Domain) error
	Close()
}

type domainRPC interface {
	listRPC
	definitionRPC
	hotplugRPC
	lifecycleRPC
}

type listRPC interface {
	ConnectListAllDomains(int32, libvirt.ConnectListAllDomainsFlags) ([]libvirt.Domain, uint32, error)
	DomainLookupByName(string) (libvirt.Domain, error)
}

type definitionRPC interface {
	DomainGetXMLDesc(libvirt.Domain, libvirt.DomainXMLFlags) (string, error)
	DomainIsPersistent(libvirt.Domain) (int32, error)
	DomainCreateXML(string, libvirt.DomainCreateFlags) (libvirt.Domain, error)
}

// hotplugRPC changes a running domain in place, rather than replacing its definition.
type hotplugRPC interface {
	DomainUpdateDeviceFlags(libvirt.Domain, string, libvirt.DomainDeviceModifyFlags) error
	DomainSetMetadata(libvirt.Domain, int32, libvirt.OptString, libvirt.OptString, libvirt.OptString, libvirt.DomainModificationImpact) error
}

type lifecycleRPC interface {
	DomainIsActive(libvirt.Domain) (int32, error)
	DomainGetInfo(libvirt.Domain) (uint8, uint64, uint64, uint16, uint64, error)
	DomainInterfaceAddresses(libvirt.Domain, uint32, uint32) ([]libvirt.DomainInterface, error)
	DomainDestroy(libvirt.Domain) error
	DomainShutdownFlags(libvirt.Domain, libvirt.DomainShutdownFlagValues) error
	DomainReboot(libvirt.Domain, libvirt.DomainRebootFlagValues) error
	DomainHasManagedSaveImage(libvirt.Domain, uint32) (int32, error)
	DomainManagedSaveRemove(libvirt.Domain, uint32) error
	DomainUndefineFlags(libvirt.Domain, libvirt.DomainUndefineFlagsValues) error
}

type client struct {
	rpc  domainRPC
	conn net.Conn
	// ctx bounds the session; its cause tells a watchdog timeout from a caller cancel.
	ctx        context.Context //nolint:containedctx
	cancel     context.CancelFunc
	stopClose  func() bool
	disconnect func() error
	// watchdog cancels a bounded session which ran out of time. Nil for a persistent session.
	watchdog *time.Timer
	// budget is the time the session is given between operations.
	budget time.Duration
}

// errSessionTimedOut is the cause of a bounded session its watchdog ended.
var errSessionTimedOut = errors.New("libvirt session timed out")

// timedOut reports whether the watchdog ended this session.
func (c *client) timedOut() bool {
	return errors.Is(context.Cause(c.ctx), errSessionTimedOut)
}

// extend gives a bounded session d from now before it is ended. It reports false when the
// watchdog had already ended the session, so the extension came too late.
func (c *client) extend(d time.Duration) bool {
	if c.watchdog == nil {
		return true
	}

	return c.watchdog.Reset(d)
}

func (c *client) Close() {
	defer closeTransport(c.conn)
	defer c.cancel()
	defer c.stopClose()

	if c.disconnect != nil {
		if err := c.disconnect(); err != nil {
			zap.L().Debug("failed to disconnect from libvirt", zap.Error(err))
		}
	}
}

func closeTransport(conn net.Conn) {
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		zap.L().Debug("failed to close libvirt transport", zap.Error(err))
	}
}

func (c *client) Domains() ([]Domain, error) {
	// The first argument is need_results (1 = return the list), not a result limit.
	// Zero flags include both active and inactive domains.
	domains, _, err := c.rpc.ConnectListAllDomains(1, 0)
	if err != nil {
		return nil, err
	}

	result := make([]Domain, 0, len(domains))
	for _, d := range domains {
		result = append(result, Domain{Name: d.Name, UUID: uuid.UUID(d.UUID)})
	}

	return result, nil
}

func (c *client) Active(domain Domain) (bool, error) {
	found, exists, err := c.lookup(domain)
	if err != nil || !exists {
		return false, err
	}

	active, err := c.rpc.DomainIsActive(found)
	if err != nil {
		return false, err
	}

	return active == 1, nil
}

// Info reads raw libvirt domain state and counters for any domain in the inventory.
func (c *client) Info(domain Domain) (Info, error) {
	found, exists, err := c.lookup(domain)
	if err != nil {
		return Info{}, err
	}

	if !exists {
		return Info{}, fmt.Errorf("domain %q disappeared before reading info", domain.Name)
	}

	state, maxMemory, memory, vcpus, _, err := c.rpc.DomainGetInfo(found)
	if err != nil {
		return Info{}, err
	}

	info := Info{
		State:        uint32(state),
		MaxMemoryKiB: maxMemory,
		MemoryKiB:    memory,
		VCPUs:        uint32(vcpus),
	}

	return info, nil
}

// GuestInterfaces reports interfaces as seen by the qemu-guest-agent running inside the guest.
func (c *client) GuestInterfaces(domain Domain) ([]GuestInterface, error) {
	found, exists, err := c.lookup(domain)
	if err != nil {
		return nil, err
	}

	if !exists {
		return nil, fmt.Errorf("domain %q disappeared before reading guest interfaces", domain.Name)
	}

	raw, err := c.rpc.DomainInterfaceAddresses(found, uint32(libvirt.DomainInterfaceAddressesSrcAgent), 0)
	if err != nil {
		return nil, err
	}

	ifaces := make([]GuestInterface, 0, len(raw))

	for _, iface := range raw {
		converted := GuestInterface{
			Name: iface.Name,
		}

		if len(iface.Hwaddr) > 0 {
			converted.HardwareAddr = iface.Hwaddr[0]
		}

		for _, addr := range iface.Addrs {
			ip, err := netip.ParseAddr(addr.Addr)
			if err != nil {
				return nil, fmt.Errorf("parse guest interface %q address: %w", iface.Name, err)
			}

			prefix := netip.PrefixFrom(ip, int(addr.Prefix))
			if !prefix.IsValid() {
				return nil, fmt.Errorf("invalid guest interface %q prefix %s/%d", iface.Name, ip, addr.Prefix)
			}

			converted.IPs = append(converted.IPs, prefix)
		}

		ifaces = append(ifaces, converted)
	}

	return ifaces, nil
}

func (c *client) lookup(d Domain) (libvirt.Domain, bool, error) {
	found, err := c.rpc.DomainLookupByName(d.Name)
	if err != nil {
		if rpcErr, ok := errors.AsType[libvirt.Error](err); ok && rpcErr.Code == uint32(libvirt.ErrNoDomain) {
			return libvirt.Domain{}, false, nil
		}

		return libvirt.Domain{}, false, err
	}

	if found.UUID != libvirt.UUID(d.UUID) {
		return libvirt.Domain{}, false, fmt.Errorf("domain %q is not owned by this machine", d.Name)
	}

	return found, true, nil
}

func validateDomain(d Domain) error {
	if d.Name == "" || d.UUID == uuid.Nil {
		return errors.New("domain name and UUID must be nonempty")
	}

	return nil
}

type startOptions struct {
	admissions   []func() error
	deferMedia   bool
	restartMedia bool
}

func collectStartOptions(opts ...StartOption) startOptions {
	var o startOptions

	for _, opt := range opts {
		opt(&o)
	}

	return o
}

// StartOption configures one Start call.
type StartOption func(*startOptions)

// WithStartAdmission adds a check Start runs only when it is about to create or
// replace the domain: after an unchanged active domain has been left alone, and
// before an existing domain is removed. An error aborts Start and is returned
// as is, leaving any existing domain untouched.
func WithStartAdmission(check func() error) StartOption {
	return func(o *startOptions) {
		o.admissions = append(o.admissions, check)
	}
}

// Admit runs the admission checks of opts in order, stopping at the first error.
// Client implementations call it at the point Start would create or replace a domain.
func Admit(opts ...StartOption) error {
	for _, check := range collectStartOptions(opts...).admissions {
		if err := check(); err != nil {
			return err
		}
	}

	return nil
}

// WithDeferredMediaChange makes Start return ErrMediaChangeDeferred instead of changing a medium.
func WithDeferredMediaChange() StartOption {
	return func(o *startOptions) {
		o.deferMedia = true
	}
}

// WithMediaChangeRestart makes Start replace the domain to change a medium, for a guest which
// keeps its tray locked. The replace is admitted like any other.
func WithMediaChangeRestart() StartOption {
	return func(o *startOptions) {
		o.restartMedia = true
	}
}

// MediaChangeRestart reports whether opts ask Start to replace the domain to change a medium.
func MediaChangeRestart(opts ...StartOption) bool {
	return collectStartOptions(opts...).restartMedia
}

// MediaChangeDeferred reports whether opts ask Start to defer a medium change.
func MediaChangeDeferred(opts ...StartOption) bool {
	return collectStartOptions(opts...).deferMedia
}

// ErrMediaChangeDeferred is returned by Start for a deferred medium change.
var ErrMediaChangeDeferred = errors.New("medium change of a running domain deferred")

// Start creates a transient domain, changes media of a running one, or replaces it.
func (c *client) Start(d Domain, renderedXML string, opts ...StartOption) error {
	if err := validateDomain(d); err != nil {
		return err
	}

	desired, err := domainDefinition(d, renderedXML)
	if err != nil {
		return err
	}

	found, exists, err := c.lookup(d)
	if err != nil {
		return err
	}

	plan, changes, current, err := c.planChange(found, exists, desired)
	if err != nil {
		return err
	}

	switch plan {
	case changeNone:
		return nil
	case changeMedia:
		options := collectStartOptions(opts...)

		switch {
		case options.restartMedia:
			return c.replace(d, desired, exists, opts...)
		case options.deferMedia:
			return ErrMediaChangeDeferred
		}

		// Not admitted: a medium change takes nothing new from the host.
		return c.changeMedia(found, changes, current, desired)
	case changeRestart:
	}

	return c.replace(d, desired, exists, opts...)
}

// replace defines the domain, taking any existing one down first.
func (c *client) replace(d Domain, desired definition, exists bool, opts ...StartOption) error {
	if err := Admit(opts...); err != nil {
		return err
	}

	if exists {
		if err := c.Remove(d); err != nil {
			return err
		}
	}

	return c.createTransient(d, desired.text)
}

// ErrMediaChange marks a medium change the guest refused by not releasing its tray. Worth retrying.
var ErrMediaChange = errors.New("failed to change the medium of a running domain")

// changeMedia loads, swaps or ejects the medium of every hot-pluggable drive whose source moved.
func (c *client) changeMedia(found libvirt.Domain, changes []mediumChange, current definitionMetadata, desired definition) error {
	for _, change := range changes {
		name := change.desired.Alias.Name

		update, err := mediaChangeXML(change.current, change.desired)
		if err != nil {
			return err
		}

		// The session may have run out on the RPCs before this one. That is not the guest
		// holding its tray, so it must not read as a refusal.
		if !c.extend(mediaChangeTimeout) {
			return fmt.Errorf("failed to change the medium of drive %q of domain %q: session ended before the change: %w",
				name, found.Name, context.Cause(c.ctx))
		}

		// Live only: the domain is transient. Not forced, so a locked tray is not overruled.
		err = c.rpc.DomainUpdateDeviceFlags(found, update, libvirt.DomainDeviceModifyLive)
		c.extend(c.budget)

		switch {
		case err == nil:
		case c.timedOut():
			// The watchdog was armed for this change above, so it fired while the guest held the tray.
			return fmt.Errorf("%w: guest did not release the tray of drive %q of domain %q within %s: %w",
				ErrMediaChange, name, found.Name, mediaChangeTimeout, err)
		case trayRefused(err):
			return fmt.Errorf("%w: guest did not release the tray of drive %q of domain %q: %w",
				ErrMediaChange, name, found.Name, err)
		default:
			return fmt.Errorf("failed to change the medium of drive %q of domain %q: %w", name, found.Name, err)
		}
	}

	// Written last, so a partial change is retried.
	return c.setDefinitionMetadata(found, appliedDefinition(current, desired))
}

// appliedDefinition is desired after a medium change, keeping any running profile.
func appliedDefinition(current definitionMetadata, desired definition) definition {
	if current.Profile != "" && current.Profile == desired.profile {
		return desired
	}

	applied := desired
	applied.profile = current.Profile
	applied.full = pendingProfileDigest(desired.configuration, current.Profile)

	return applied
}

// pendingProfileDigest is the full digest of a domain awaiting a profile edit.
func pendingProfileDigest(configuration, profile string) string {
	return hexDigest([]byte("pending-profile\x00" + configuration + "\x00" + profile))
}

// mediumChange is one hot-pluggable drive whose running medium is not the desired one.
type mediumChange struct {
	current *libvirtxml.DomainDisk
	desired *libvirtxml.DomainDisk
}

// pendingMediaChanges lists hot-pluggable drives, matched by alias, whose medium differs.
func pendingMediaChanges(live libvirtxml.Domain, desired *libvirtxml.Domain) ([]mediumChange, error) {
	if desired == nil || desired.Devices == nil {
		return nil, nil
	}

	running := map[string]*libvirtxml.DomainDisk{}

	if live.Devices != nil {
		for i := range live.Devices.Disks {
			if disk := &live.Devices.Disks[i]; configOwned(disk.Alias) {
				running[disk.Alias.Name] = disk
			}
		}
	}

	var changes []mediumChange

	for i := range desired.Devices.Disks {
		disk := &desired.Devices.Disks[i]
		if !hotPluggableMedium(disk) {
			continue
		}

		current, present := running[disk.Alias.Name]
		if !present {
			return nil, fmt.Errorf("the running domain has no drive %q", disk.Alias.Name)
		}

		if mediumKey(current) != mediumKey(disk) {
			changes = append(changes, mediumChange{current: current, desired: disk})
		}
	}

	return changes, nil
}

// mediaChangeXML is the running device with the new medium; libvirt refuses other differences.
func mediaChangeXML(current, desired *libvirtxml.DomainDisk) (string, error) {
	update := *current
	update.Source = desired.Source
	update.Address = nil
	update.BackingStore = nil
	update.Mirror = nil

	// libvirt rejects the alias it assigned itself, so keep only ours.
	if !configOwned(update.Alias) {
		update.Alias = nil
	}

	text, err := xml.Marshal(&update)
	if err != nil {
		return "", fmt.Errorf("marshal disk update: %w", err)
	}

	return string(text), nil
}

// normalizeEmptySources drops empty drive sources, so they survive an XML round trip unchanged.
func normalizeEmptySources(desc *libvirtxml.Domain) {
	if desc.Devices == nil {
		return
	}

	for i := range desc.Devices.Disks {
		disk := &desc.Devices.Disks[i]
		if disk.Source != nil && disk.Source.File != nil && disk.Source.File.File == "" {
			disk.Source = nil
		}
	}
}

// mediumKey identifies the medium in a drive; empty when there is none.
func mediumKey(disk *libvirtxml.DomainDisk) string {
	switch source := disk.Source; {
	case source == nil:
		return ""
	case source.File != nil:
		if source.File.File == "" {
			return ""
		}

		return "file:" + source.File.File
	case foreignSource(source):
		return "foreign"
	default:
		return ""
	}
}

// foreignSource reports whether a source names a medium of a kind other than a file.
func foreignSource(source *libvirtxml.DomainDiskSource) bool {
	return source.Block != nil || source.Volume != nil || source.Network != nil || source.Dir != nil ||
		source.NVME != nil || source.VHostUser != nil || source.VHostVDPA != nil
}

// configOwned reports whether an alias is one DeviceAlias produced.
func configOwned(alias *libvirtxml.DomainAlias) bool {
	return alias != nil && strings.HasPrefix(alias.Name, aliasPrefix)
}

// hotPluggableMedium reports whether a drive is a configured cdrom.
func hotPluggableMedium(disk *libvirtxml.DomainDisk) bool {
	return configOwned(disk.Alias) && disk.Device == "cdrom"
}

func (c *client) createTransient(d Domain, desired string) error {
	found, err := c.rpc.DomainCreateXML(desired, 0)
	if err != nil {
		return err
	}

	if found.UUID != libvirt.UUID(d.UUID) {
		return fmt.Errorf("started domain %q has unexpected UUID", d.Name)
	}

	persistent, err := c.rpc.DomainIsPersistent(found)
	if err != nil {
		return err
	}

	if persistent != 0 {
		return fmt.Errorf("started domain %q is unexpectedly persistent", d.Name)
	}

	return nil
}

const (
	metadataNamespace = "https://talos.dev/libvirt/domain"
	metadataPrefix    = "talos"
)

// definitionMetadata is the marker Talos writes into a domain it owns.
type definitionMetadata struct {
	XMLName xml.Name `xml:"https://talos.dev/libvirt/domain definition"`
	// Configuration excludes the hardware profile.
	Configuration string `xml:"configuration,attr,omitempty"`
	// Core excludes the profile and hot-pluggable media; empty without such drives.
	Core string `xml:"core,attr,omitempty"`
	// Profile covers only the profile.
	Profile string `xml:"profile,attr,omitempty"`
	// Digest covers the whole definition.
	Digest string `xml:",chardata"`
}

// definition is one rendered domain XML, prepared for libvirt and digested.
type definition struct {
	desc          *libvirtxml.Domain // without the ownership marker
	text          string             // handed to libvirt, marker included
	full          string
	configuration string
	core          string
	profile       string
}

// changePlan is how a desired definition can be reached from what is running.
type changePlan int

const (
	changeNone    changePlan = iota // already matches
	changeMedia                     // only hot-pluggable media differ
	changeRestart                   // must be replaced
)

func domainDefinition(d Domain, renderedXML string) (definition, error) {
	var desc libvirtxml.Domain

	if err := desc.Unmarshal(renderedXML); err != nil {
		return definition{}, fmt.Errorf("invalid domain XML: %w", err)
	}

	if desc.Name != d.Name {
		return definition{}, fmt.Errorf("domain XML name %q does not match %q", desc.Name, d.Name)
	}

	desc.UUID = d.UUID.String()

	normalizeEmptySources(&desc)

	// Serial capture belongs to the owned backend definition, where the host-specific
	// identity is known. Keep the PTY for exclusive live attachment and let virtlogd
	// bound retention. Never accept a log path from the rendered input.
	setSerialCapture(&desc, d.UUID)

	// All digests are taken before the marker is added.
	full, err := marshalDigest(desc, "domain XML")
	if err != nil {
		return definition{}, err
	}

	// Topology, vCPU count, tuning, memory, devices and all other VM intent stay in this
	// digest, so a profile edit cannot hide an unrelated definition change.
	configuration, err := marshalDigest(withoutProfile(desc), "profile-independent domain XML")
	if err != nil {
		return definition{}, err
	}

	core, err := coreDigest(desc)
	if err != nil {
		return definition{}, err
	}

	profile, err := profileDigest(desc)
	if err != nil {
		return definition{}, err
	}

	result := definition{
		desc:          &desc,
		full:          full,
		configuration: configuration,
		core:          core,
		profile:       profile,
	}

	if result.text, err = markedDefinition(desc, result); err != nil {
		return definition{}, err
	}

	return result, nil
}

// markedDefinition marshals desc with the ownership marker added.
func markedDefinition(desc libvirtxml.Domain, digests definition) (string, error) {
	marker, err := definitionMarker(digests)
	if err != nil {
		return "", err
	}

	if desc.Metadata == nil {
		desc.Metadata = &libvirtxml.DomainMetadata{}
	} else {
		metadata := *desc.Metadata
		desc.Metadata = &metadata
	}

	desc.Metadata.XML += marker

	text, err := desc.Marshal()
	if err != nil {
		return "", fmt.Errorf("marshal domain metadata: %w", err)
	}

	return text, nil
}

// DefinitionDigest is the digest Start records for d rendered from renderedXML: it matches
// Definition.Digest once the running domain was started from exactly this definition.
func DefinitionDigest(d Domain, renderedXML string) (string, error) {
	desired, err := domainDefinition(d, renderedXML)

	return desired.full, err
}

func setSerialCapture(desc *libvirtxml.Domain, id uuid.UUID) {
	if desc.Devices == nil {
		return
	}

	for i := range desc.Devices.Serials {
		serial := &desc.Devices.Serials[i]
		if serial.Source != nil && serial.Source.Pty != nil {
			serial.Log = &libvirtxml.DomainChardevLog{
				File:   fmt.Sprintf("%s/vm-%s-serial%d.log", constants.LogMountPoint, id, i),
				Append: "on",
			}
		}
	}
}

// hexDigest is the hex-encoded SHA-256 of data.
func hexDigest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// marshalDigest is the hexDigest of a description's canonical XML.
func marshalDigest(desc libvirtxml.Domain, what string) (string, error) {
	canonical, err := desc.Marshal()
	if err != nil {
		return "", fmt.Errorf("marshal %s: %w", what, err)
	}

	return hexDigest([]byte(canonical)), nil
}

// withoutProfile is a shallow copy of desc with the fields a hardware profile controls left out.
func withoutProfile(desc libvirtxml.Domain) libvirtxml.Domain {
	if desc.OS != nil && desc.OS.Type != nil {
		os := *desc.OS
		kind := *os.Type
		kind.Machine = ""
		os.Type = &kind
		desc.OS = &os
	}

	if desc.CPU != nil {
		cpu := *desc.CPU
		cpu.Mode = ""
		cpu.Match = ""
		cpu.Check = ""
		cpu.Migratable = ""
		cpu.Model = nil
		cpu.Features = nil
		desc.CPU = &cpu
	}

	// Clock holds only the profile's timers and a fixed offset. Domains defined before
	// timers existed carry no <clock>, so it must not reach the digest at all.
	desc.Clock = nil

	return desc
}

// profileDigest hashes only the fields withoutProfile leaves out.
func profileDigest(desc libvirtxml.Domain) (string, error) {
	var fields struct {
		XMLName xml.Name                `xml:"profile"`
		Machine string                  `xml:"machine,attr,omitempty"`
		CPU     *libvirtxml.DomainCPU   `xml:"cpu"`
		Clock   *libvirtxml.DomainClock `xml:"clock"`
	}

	if desc.OS != nil && desc.OS.Type != nil {
		fields.Machine = desc.OS.Type.Machine
	}

	if desc.CPU != nil {
		fields.CPU = &libvirtxml.DomainCPU{
			Mode:       desc.CPU.Mode,
			Match:      desc.CPU.Match,
			Check:      desc.CPU.Check,
			Migratable: desc.CPU.Migratable,
			Model:      desc.CPU.Model,
			Features:   desc.CPU.Features,
		}
	}

	fields.Clock = desc.Clock

	canonical, err := xml.Marshal(&fields)
	if err != nil {
		return "", fmt.Errorf("marshal hardware profile: %w", err)
	}

	return hexDigest(canonical), nil
}

// coreDigest hashes the definition without hot-pluggable media and profile fields.
func coreDigest(desc libvirtxml.Domain) (string, error) {
	if desc.Devices == nil {
		return "", nil
	}

	// Masked on a copy rather than a reparse: libvirtxml round trips are not guaranteed stable.
	devices := *desc.Devices
	devices.Disks = slices.Clone(devices.Disks)
	masked := false

	for i := range devices.Disks {
		if hotPluggableMedium(&devices.Disks[i]) {
			devices.Disks[i].Source = nil
			masked = true
		}
	}

	if !masked {
		return "", nil
	}

	desc.Devices = &devices

	return marshalDigest(withoutProfile(desc), "masked domain XML")
}

// definitionMarker renders the ownership marker. Never empty: libvirt deletes empty metadata.
func definitionMarker(digests definition) (string, error) {
	if digests.full == "" {
		return "", errors.New("refusing to write an empty ownership marker")
	}

	text, err := xml.Marshal(definitionMetadata{
		Configuration: digests.configuration,
		Core:          digests.core,
		Profile:       digests.profile,
		Digest:        digests.full,
	})
	if err != nil {
		return "", fmt.Errorf("marshal domain metadata: %w", err)
	}

	return string(text), nil
}

// setDefinitionMetadata rewrites the ownership marker of a running domain in place.
func (c *client) setDefinitionMetadata(found libvirt.Domain, desired definition) error {
	marker, err := definitionMarker(desired)
	if err != nil {
		return err
	}

	// Matched by namespace, leaving other metadata alone. Live only: the domain is transient.
	if err = c.rpc.DomainSetMetadata(found, int32(libvirt.DomainMetadataElement),
		libvirt.OptString{marker}, libvirt.OptString{metadataPrefix}, libvirt.OptString{metadataNamespace},
		libvirt.DomainAffectLive,
	); err != nil {
		return fmt.Errorf("failed to record the definition of domain %q: %w", found.Name, err)
	}

	return nil
}

// planChange decides how the running domain reaches the desired definition.
func (c *client) planChange(found libvirt.Domain, exists bool, desired definition) (changePlan, []mediumChange, definitionMetadata, error) {
	if !exists {
		return changeRestart, nil, definitionMetadata{}, nil
	}

	live, current, err := c.liveDefinition(found)
	if err != nil {
		return changeRestart, nil, definitionMetadata{}, err
	}

	persistent, err := c.rpc.DomainIsPersistent(found)
	if err != nil || persistent != 0 {
		return changeRestart, nil, definitionMetadata{}, err
	}

	active, err := c.rpc.DomainIsActive(found)
	if err != nil || active == 0 {
		return changeRestart, nil, definitionMetadata{}, err
	}

	// A matching marker is trusted only once the running drives agree with it.
	changes, err := pendingMediaChanges(live, desired.desc)
	if err != nil {
		// A configured drive is missing from the running domain; only a replace can converge.
		return changeRestart, nil, definitionMetadata{}, nil //nolint:nilerr
	}

	return decideChange(current, desired, len(changes) == 0), changes, current, nil
}

// decideChange compares the ownership marker of an active domain with the desired definition.
func decideChange(current definitionMetadata, desired definition, inSync bool) changePlan {
	switch {
	case inSync && current.recorded().Runs(desired.recorded()):
		return changeNone
	case desired.core != "" && current.Core == desired.core:
		return changeMedia
	default:
		return changeRestart
	}
}

// liveDefinition reads a running domain and the ownership marker Talos left in it.
func (c *client) liveDefinition(found libvirt.Domain) (libvirtxml.Domain, definitionMetadata, error) {
	var current libvirtxml.Domain

	currentXML, err := c.rpc.DomainGetXMLDesc(found, 0)
	if err != nil {
		return current, definitionMetadata{}, err
	}

	if err = current.Unmarshal(currentXML); err != nil {
		return current, definitionMetadata{}, err
	}

	if current.Metadata == nil {
		return current, definitionMetadata{}, fmt.Errorf("domain %q %w", found.Name, errNotOwned)
	}

	var wrapper struct {
		Definition definitionMetadata `xml:"https://talos.dev/libvirt/domain definition"`
	}

	if err = xml.Unmarshal([]byte("<metadata>"+current.Metadata.XML+"</metadata>"), &wrapper); err != nil {
		return current, definitionMetadata{}, fmt.Errorf("invalid domain metadata: %w", err)
	}

	if wrapper.Definition.Digest == "" {
		return current, definitionMetadata{}, fmt.Errorf("domain %q %w", found.Name, errNotOwned)
	}

	return current, wrapper.Definition, nil
}

// errNotOwned marks a domain which carries no Talos ownership marker.
var errNotOwned = errors.New("has no Talos ownership metadata")

// Definition is what a domain records, in its ownership marker, about the definition it runs.
type Definition struct {
	// Digest covers the whole definition.
	Digest string
	// Configuration covers it with the fields a hardware profile controls left out.
	Configuration string
}

// recorded is the part of the marker which says what the domain runs.
func (m definitionMetadata) recorded() Definition {
	return Definition{Digest: m.Digest, Configuration: m.Configuration}
}

// Runs reports whether desired is running, ignoring a pending profile edit.
func (r Definition) Runs(desired Definition) bool {
	return r.Digest == desired.Digest || (r.Configuration != "" && r.Configuration == desired.Configuration)
}

// DefinitionOf is what a domain started on renderedXML records about the definition it runs.
func DefinitionOf(d Domain, renderedXML string) (Definition, error) {
	desired, err := domainDefinition(d, renderedXML)
	if err != nil {
		return Definition{}, err
	}

	return desired.recorded(), nil
}

// CoreDigest digests renderedXML without cdrom media and profile fields; empty without cdrom
// drives. Compare only digests taken for the same domain.
func CoreDigest(d Domain, renderedXML string) (string, error) {
	desired, err := domainDefinition(d, renderedXML)

	return desired.core, err
}

// recorded is what a domain started on this definition records.
func (d definition) recorded() Definition {
	return Definition{Digest: d.full, Configuration: d.configuration}
}

// Definition reads what a domain records about the definition it runs; zero for an unowned domain.
func (c *client) Definition(domain Domain) (Definition, error) {
	found, exists, err := c.lookup(domain)
	if err != nil {
		return Definition{}, err
	}

	if !exists {
		return Definition{}, fmt.Errorf("domain %q disappeared before reading its definition", domain.Name)
	}

	_, current, err := c.liveDefinition(found)
	if errors.Is(err, errNotOwned) {
		return Definition{}, nil
	}

	if err != nil {
		return Definition{}, err
	}

	return current.recorded(), nil
}

func (c *client) removeManagedSave(found libvirt.Domain) error {
	persistent, err := c.rpc.DomainIsPersistent(found)
	if err != nil || persistent == 0 {
		return err
	}

	saved, err := c.rpc.DomainHasManagedSaveImage(found, 0)
	if err != nil || saved == 0 {
		return err
	}

	return c.rpc.DomainManagedSaveRemove(found, 0)
}

func (c *client) stopIfActive(found libvirt.Domain) error {
	active, err := c.rpc.DomainIsActive(found)
	if err != nil || active == 0 {
		return err
	}

	return c.rpc.DomainDestroy(found)
}

// owned looks a claimed domain up and proves Talos defined it.
//
// It reports exists=false both when there is no such domain and when the domain went away between
// the inventory which named it and this call.
func (c *client) owned(d Domain) (libvirt.Domain, bool, error) {
	if err := validateDomain(d); err != nil {
		return libvirt.Domain{}, false, err
	}

	found, exists, err := c.lookup(d)
	if err != nil || !exists {
		return libvirt.Domain{}, false, err
	}

	if _, _, err = c.liveDefinition(found); err != nil {
		return libvirt.Domain{}, false, err
	}

	return found, true, nil
}

// hasCode reports whether err is a libvirt error with one of codes.
func hasCode(err error, codes ...libvirt.ErrorNumber) bool {
	rpcErr, ok := errors.AsType[libvirt.Error](err)

	return ok && slices.Contains(codes, libvirt.ErrorNumber(rpcErr.Code))
}

// trayRefused reports libvirt giving up on the guest opening its tray. Other operation failures,
// such as relabelling or opening the new image, are not the guest's doing and must surface.
func trayRefused(err error) bool {
	rpcErr, ok := errors.AsType[libvirt.Error](err)

	return ok && libvirt.ErrorNumber(rpcErr.Code) == libvirt.ErrOperationFailed &&
		strings.Contains(rpcErr.Message, "tray")
}

// Shutdown asks the guest of a claimed domain to power itself off by pressing the virtual ACPI
// power button.
//
// The request is delivered, not obeyed: a guest which ignores the button keeps running, and
// nothing here waits for or enforces an outcome. The domain is transient, so a guest which does
// power off takes its domain with it.
//
// A domain which is gone needs nothing pressed. One libvirt refuses the press for, such as a paused
// domain, reports ErrDomainNotRunning: nothing was delivered.
func (c *client) Shutdown(d Domain) error {
	found, exists, err := c.owned(d)
	if err != nil || !exists {
		return err
	}

	err = c.rpc.DomainShutdownFlags(found, libvirt.DomainShutdownAcpiPowerBtn)

	switch {
	case err == nil, hasCode(err, libvirt.ErrNoDomain):
		return nil
	case hasCode(err, libvirt.ErrOperationInvalid):
		return fmt.Errorf("%w: %w", ErrDomainNotRunning, err)
	default:
		return err
	}
}

// ErrDomainNotRunning says a domain exists but is not running, so a guest cannot be asked anything.
var ErrDomainNotRunning = errors.New("domain is not running")

// Reboot asks the guest of a claimed domain to restart itself through its virtual ACPI power
// button. As with Shutdown, the request is delivered rather than obeyed.
//
// The domain object, its definition and its ownership metadata all survive a reboot, so nothing
// downstream sees the definition change: that is libvirt's default
// <on_reboot>restart</on_reboot>, which nothing in the rendered definition overrides. Were it
// destroy instead, a reboot would read downstream as the domain going away, and the controller
// would cold-boot it from the definition which is live rather than leave it alone.
func (c *client) Reboot(d Domain) error {
	found, exists, err := c.owned(d)
	if err != nil {
		return err
	}

	if !exists {
		return ErrDomainNotRunning
	}

	active, err := c.rpc.DomainIsActive(found)
	if err != nil {
		return err
	}

	if active == 0 {
		return ErrDomainNotRunning
	}

	if err = c.rpc.DomainReboot(found, libvirt.DomainRebootAcpiPowerBtn); err != nil {
		if hasCode(err, libvirt.ErrNoDomain, libvirt.ErrOperationInvalid) {
			return ErrDomainNotRunning
		}

		return err
	}

	return nil
}

// Remove destroys a claimed domain. Previously defined persistent domains are
// also undefined so upgrading the controller cannot leave them behind.
func (c *client) Remove(d Domain) error {
	if err := validateDomain(d); err != nil {
		return err
	}

	found, exists, err := c.lookup(d)
	if err != nil || !exists {
		return err
	}

	if _, _, err = c.liveDefinition(found); err != nil {
		return err
	}

	persistent, err := c.rpc.DomainIsPersistent(found)
	if err != nil {
		return err
	}

	if err = c.stopIfActive(found); err != nil {
		return err
	}

	if persistent == 0 {
		return nil
	}

	if err = c.removeManagedSave(found); err != nil {
		return err
	}

	return c.rpc.DomainUndefineFlags(found, libvirt.DomainUndefineManagedSave|libvirt.DomainUndefineNvram)
}
