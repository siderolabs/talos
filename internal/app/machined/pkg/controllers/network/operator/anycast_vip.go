// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package operator

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/state"
	"go.uber.org/zap"

	k8sadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

// AnycastVIP implements the anycast virtual IP network operator.
//
// The anycast VIP is assigned to the link while the local kube-apiserver is ready.
type AnycastVIP struct {
	logger *zap.Logger

	linkName string
	ip       netip.Addr

	state  state.State
	active bool

	mu sync.Mutex
}

// NewAnycastVIP creates anycast virtual IP operator.
func NewAnycastVIP(logger *zap.Logger, linkName string, spec network.AnycastVIPOperatorSpec, state state.State) *AnycastVIP {
	return &AnycastVIP{
		logger:   logger,
		linkName: linkName,
		ip:       spec.IP,
		state:    state,
	}
}

// Prefix returns unique operator prefix which gets prepended to each spec.
func (vip *AnycastVIP) Prefix() string {
	return fmt.Sprintf("anycast-vip/%s", vip.linkName)
}

// Run the operator loop.
func (vip *AnycastVIP) Run(ctx context.Context, notifyCh chan<- struct{}) {
	for {
		if err := vip.watchAPIServer(ctx, notifyCh); err != nil && !errors.Is(err, context.Canceled) {
			vip.logger.Warn("kube-apiserver watch failure", zap.Error(err), zap.String("link", vip.linkName))
		}

		select {
		case <-time.After(campaignRetryInterval):
		case <-ctx.Done():
			return
		}
	}
}

// watchAPIServer watches the kube-apiserver static pod status and marks the VIP as active while the pod is ready.
//
//nolint:gocyclo
func (vip *AnycastVIP) watchAPIServer(ctx context.Context, notifyCh chan<- struct{}) error {
	watchCh := make(chan state.Event)

	if err := vip.state.WatchKind(
		ctx,
		resource.NewMetadata(k8s.NamespaceName, k8s.StaticPodStatusType, "", resource.VersionUndefined),
		watchCh,
		state.WithBootstrapContents(true),
	); err != nil {
		return fmt.Errorf("error watching static pod statuses: %w", err)
	}

	// The pod ID might change so map the status to avoid old events overriding active pod status.
	readyPods := map[resource.ID]bool{}

	for {
		var event state.Event

		select {
		case <-ctx.Done():
			return ctx.Err()
		case event = <-watchCh:
		}

		switch event.Type {
		case state.Errored:
			return fmt.Errorf("static pod status watch error: %w", event.Error)
		case state.Created, state.Updated:
			if !k8s.IsAPIServerStaticPodStatusID(event.Resource.Metadata().ID()) {
				continue
			}

			staticPodStatus, ok := event.Resource.(*k8s.StaticPodStatus)
			if !ok {
				return fmt.Errorf("unexpected resource type %T", event.Resource)
			}

			ready, err := k8sadapter.StaticPodStatus(staticPodStatus).Ready()
			if err != nil {
				return fmt.Errorf("error parsing static pod status: %w", err)
			}

			readyPods[event.Resource.Metadata().ID()] = ready
		case state.Destroyed:
			delete(readyPods, event.Resource.Metadata().ID())
		case state.Bootstrapped, state.Noop:
			// nothing to update, but re-evaluate the state below
		}

		active := false

		for _, ready := range readyPods {
			active = active || ready
		}

		if err := vip.setActive(ctx, notifyCh, active); err != nil {
			return err
		}
	}
}

// setActive updates the active state and notifies the operator controller if it changed.
func (vip *AnycastVIP) setActive(ctx context.Context, notifyCh chan<- struct{}, active bool) error {
	vip.mu.Lock()
	changed := vip.active != active
	vip.active = active
	vip.mu.Unlock()

	if !changed {
		return nil
	}

	vip.logger.Info("anycast VIP state changed", zap.String("link", vip.linkName), zap.Bool("active", active))

	select {
	case <-ctx.Done():
		return ctx.Err()
	case notifyCh <- struct{}{}:
		return nil
	}
}

// AddressSpecs implements Operator interface.
func (vip *AnycastVIP) AddressSpecs() []network.AddressSpecSpec {
	vip.mu.Lock()
	defer vip.mu.Unlock()

	if !vip.active {
		return nil
	}

	return []network.AddressSpecSpec{virtualIPAddressSpec(vip.ip, vip.linkName, false)}
}

// LinkSpecs implements Operator interface.
func (vip *AnycastVIP) LinkSpecs() []network.LinkSpecSpec {
	return nil
}

// RouteSpecs implements Operator interface.
func (vip *AnycastVIP) RouteSpecs() []network.RouteSpecSpec {
	return nil
}

// HostnameSpecs implements Operator interface.
func (vip *AnycastVIP) HostnameSpecs() []network.HostnameSpecSpec {
	return nil
}

// ResolverSpecs implements Operator interface.
func (vip *AnycastVIP) ResolverSpecs() []network.ResolverSpecSpec {
	return nil
}

// TimeServerSpecs implements Operator interface.
func (vip *AnycastVIP) TimeServerSpecs() []network.TimeServerSpecSpec {
	return nil
}

// LLDPNeighborSpecs implements Operator interface.
func (vip *AnycastVIP) LLDPNeighborSpecs() []network.LLDPNeighborSpec {
	return nil
}
