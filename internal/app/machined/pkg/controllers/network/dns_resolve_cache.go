// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package network

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/cenkalti/backoff/v7"
	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/gen/xiter"
	"github.com/thejerf/suture/v4"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/pkg/dns"
	"github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

// DNSResolveCacheController starts dns server on both udp and tcp ports based on finalized network configuration.
type DNSResolveCacheController struct {
	State  state.State
	Logger *zap.Logger

	mx                 sync.Mutex
	manager            *dns.Manager
	dnsManagerLogLevel zap.AtomicLevel
	reconcile          chan struct{}
}

// Name implements controller.Controller interface.
func (ctrl *DNSResolveCacheController) Name() string {
	return "network.DNSResolveCacheController"
}

// Inputs implements controller.Controller interface.
func (ctrl *DNSResolveCacheController) Inputs() []controller.Input {
	return []controller.Input{
		safe.Input[*network.DNSUpstream](controller.InputWeak),
		{
			Namespace: network.NamespaceName,
			Type:      network.HostDNSConfigType,
			ID:        optional.Some(network.HostDNSConfigID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *DNSResolveCacheController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: network.DNSResolveCacheType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo
func (ctrl *DNSResolveCacheController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) error {
	ctrl.init(ctx)

	ctrl.mx.Lock()
	defer ctrl.mx.Unlock()

	defer func() {
		if err := ctrl.manager.ClearAll(ctx.Err() == nil); err != nil {
			ctrl.Logger.Error("error stopping dns runners", zap.Error(err))
		}

		if ctx.Err() != nil {
			ctrl.Logger.Info("manager finished", zap.Error(<-ctrl.manager.Done()))
		}
	}()

	retryBackoff := backoff.NewExponentialBackOff()

	var retryCh <-chan time.Time

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		case <-ctrl.reconcile:
		case <-retryCh:
			retryCh = nil
		}

		retry, err := ctrl.run(ctx, r)
		if err != nil {
			return err
		}

		// Listeners which failed to start are retried here: the address to listen on might not be assigned yet
		// (e.g. the host DNS address on lo is still being set up), and nothing else would trigger a reconcile
		// once it shows up.
		//
		// Reconciles triggered by other events retry the failed listeners as well, but they should neither
		// postpone a pending retry nor advance the backoff.
		if retry {
			if retryCh == nil {
				retryCh = time.After(retryBackoff.NextBackOff())
			}
		} else {
			retryBackoff.Reset()

			retryCh = nil
		}
	}
}

//nolint:gocyclo
func (ctrl *DNSResolveCacheController) run(ctx context.Context, r controller.Runtime) (retry bool, resErr error) {
	r.StartTrackingOutputs()
	defer cleanupOutputs(ctx, r, &resErr)

	cfg, err := safe.ReaderGetByID[*network.HostDNSConfig](ctx, r, network.HostDNSConfigID)

	switch {
	case state.IsNotFoundError(err):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("error getting host dns config: %w", err)
	}

	ctrl.setLogLevel(cfg.TypedSpec().LogLevel)
	ctrl.manager.AllowNodeResolving(cfg.TypedSpec().ResolveMemberNames)

	if !cfg.TypedSpec().Enabled {
		return false, ctrl.manager.ClearAll(false)
	}

	pairs := allAddressPairs(cfg.TypedSpec().ListenAddresses)
	forwardKubeDNSToHost := cfg.TypedSpec().ServiceHostDNSAddress.IsValid() || cfg.TypedSpec().ServiceHostDNSAddressV6.IsValid()

	for runCfg, runErr := range ctrl.manager.RunAll(pairs, forwardKubeDNSToHost) {
		switch {
		case runErr != nil && isIPv6Network(runCfg.Network) && errors.Is(runErr, unix.EAFNOSUPPORT):
			// IPv6 is disabled in the kernel, there is no point in retrying
			ctrl.Logger.Warn("ignoring ipv6 dns runner error", zap.Error(runErr))

			continue
		case runErr != nil && errors.Is(runErr, dns.ErrCreatingRunner):
			// failed to listen, e.g. the address is not assigned yet, retry later
			ctrl.Logger.Warn("failed to start dns runner, will retry", zap.Stringer("runner", runCfg.AddressPair), zap.Error(runErr))

			retry = true

			continue
		case runErr != nil:
			return false, fmt.Errorf("error updating dns runner '%v': %w", runCfg, runErr)
		case runCfg.Status == dns.StatusRemoved:
			// Removed runned, no reason to update status
			continue
		}

		if err = ctrl.writeDNSStatus(ctx, r, runCfg.AddressPair); err != nil {
			return false, fmt.Errorf("error writing dns status: %w", err)
		}
	}

	upstreams, err := safe.ReaderListAll[*network.DNSUpstream](ctx, r)
	if err != nil {
		return false, fmt.Errorf("error getting resolver status: %w", err)
	}

	prxs := xiter.Map(
		// We are using iterator here to preserve finalizer on
		func(upstream *network.DNSUpstream) dns.Upstream {
			return upstream.TypedSpec().Value.Conn.Proxy().(dns.Upstream)
		},
		upstreams.All(),
	)

	if ctrl.manager.SetUpstreams(prxs) {
		ctrl.Logger.Info("updated dns server nameservers", zap.Array("addrs", addrsArr(upstreams)))
	}

	return retry, nil
}

func isIPv6Network(network string) bool {
	return network == "tcp6" || network == "udp6"
}

func cleanupOutputs(ctx context.Context, r controller.Runtime, resErr *error) {
	if err := safe.CleanupOutputs[*network.DNSResolveCache](ctx, r); err != nil {
		*resErr = cmp.Or(*resErr, fmt.Errorf("error cleaning up dns resolve cache: %w", err))
	}
}

func (ctrl *DNSResolveCacheController) writeDNSStatus(ctx context.Context, r controller.Runtime, config dns.AddressPair) error {
	res := network.NewDNSResolveCache(fmt.Sprintf("%s-%s", config.Network, config.Addr))

	return safe.WriterModify(ctx, r, res, func(drc *network.DNSResolveCache) error {
		drc.TypedSpec().Status = "running"

		return nil
	})
}

func (ctrl *DNSResolveCacheController) init(ctx context.Context) {
	if ctrl.manager == nil {
		// The DNS manager log level defaults to debug, and it can be raised via the host DNS configuration.
		ctrl.dnsManagerLogLevel = zap.NewAtomicLevelAt(zapcore.DebugLevel)
		managerLogger := ctrl.Logger.WithOptions(zap.IncreaseLevel(ctrl.dnsManagerLogLevel))

		ctrl.manager = dns.NewManager(
			&memberReader{st: ctrl.State},
			&staticHostReader{st: ctrl.State},
			func(event suture.Event) { ctrl.eventHook(managerLogger, event) },
			managerLogger,
		)

		// Ensure we stop all runners when the context is canceled, no matter where we are currently.
		// For example if we are in Controller runtime sleeping after error and ctx is canceled, we should stop all runners
		// but, we will never call Run method again, so we need to ensure this happens regardless of the current state.
		context.AfterFunc(ctx, func() {
			ctrl.mx.Lock()
			defer ctrl.mx.Unlock()

			if err := ctrl.manager.ClearAll(false); err != nil {
				ctrl.Logger.Error("error ctx stopping dns runners", zap.Error(err))
			}
		})
	}

	ctrl.manager.ServeBackground(ctx)
}

func (ctrl *DNSResolveCacheController) setLogLevel(level string) {
	newLevel := zapcore.DebugLevel

	if level != "" {
		parsed, err := zapcore.ParseLevel(level)
		if err != nil {
			ctrl.Logger.Warn("invalid host dns log level, using debug", zap.String("level", level), zap.Error(err))
		} else {
			newLevel = parsed
		}
	}

	if newLevel == ctrl.dnsManagerLogLevel.Level() {
		return
	}

	ctrl.Logger.Info("setting host dns log level", zap.Stringer("level", newLevel))
	ctrl.dnsManagerLogLevel.SetLevel(newLevel)
}

func (ctrl *DNSResolveCacheController) eventHook(logger *zap.Logger, event suture.Event) {
	logger.Info("dns-resolve-cache-runners event", zap.String("event", event.String()))

	select {
	case ctrl.reconcile <- struct{}{}:
	default:
	}
}

type memberReader struct{ st state.State }

func (m *memberReader) ReadMembers(ctx context.Context) (iter.Seq[*cluster.Member], error) {
	list, err := safe.ReaderListAll[*cluster.Member](ctx, m.st)
	if err != nil {
		return nil, err
	}

	return list.All(), nil
}

type staticHostReader struct{ st state.State }

func (m *staticHostReader) ReadStaticHosts(ctx context.Context, name string) (iter.Seq[netip.Addr], error) {
	entry, err := safe.ReaderGetByID[*network.StaticHost](ctx, m.st, name)
	if err != nil {
		return nil, err
	}

	return slices.Values(entry.TypedSpec().Addresses), nil
}

type addrsArr safe.List[*network.DNSUpstream]

func (a addrsArr) MarshalLogArray(encoder zapcore.ArrayEncoder) error {
	list := safe.List[*network.DNSUpstream](a)

	for u := range list.All() {
		encoder.AppendString(u.TypedSpec().Value.Conn.Addr())
	}

	return nil
}

func allAddressPairs(addresses []netip.AddrPort) iter.Seq[dns.AddressPair] {
	return func(yield func(dns.AddressPair) bool) {
		for _, addr := range addresses {
			networks := [...]string{"udp", "tcp"}
			if addr.Addr().Is6() {
				networks = [...]string{"udp6", "tcp6"}
			}

			for _, netwk := range networks {
				if !yield(dns.AddressPair{
					Network: netwk,
					Addr:    addr,
				}) {
					return
				}
			}
		}
	}
}
