// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cluster

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	configconfig "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

var errTopologySourceNotReady = errors.New("topology source is not ready")

// NodeTopologyController resolves the node topology.
type NodeTopologyController struct{}

// Name implements controller.Controller interface.
func (ctrl *NodeTopologyController) Name() string {
	return "cluster.NodeTopologyController"
}

// Inputs implements controller.Controller interface.
func (ctrl *NodeTopologyController) Inputs() []controller.Input {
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
			ID:        optional.Some(network.FilteredNodeAddressID(network.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s)),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: runtimeres.NamespaceName,
			Type:      runtimeres.PlatformMetadataType,
			ID:        optional.Some(runtimeres.PlatformMetadataID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *NodeTopologyController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: cluster.NodeTopologyType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *NodeTopologyController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		spec, err := ctrl.resolve(ctx, r, logger)
		if err != nil {
			if errors.Is(err, errTopologySourceNotReady) {
				// keep the current topology, so that it doesn't flip
				logger.Debug("waiting to resolve node topology", zap.Error(err))

				continue
			}

			return err
		}

		r.StartTrackingOutputs()

		if spec != nil {
			if err = safe.WriterModify(ctx, r, cluster.NewNodeTopology(), func(t *cluster.NodeTopology) error {
				*t.TypedSpec() = *spec

				return nil
			}); err != nil {
				return fmt.Errorf("error updating node topology: %w", err)
			}
		}

		if err = safe.CleanupOutputs[*cluster.NodeTopology](ctx, r); err != nil {
			return err
		}
	}
}

// resolve returns the topology from the first matching source, or nil if none matches.
//
//nolint:gocyclo
func (ctrl *NodeTopologyController) resolve(ctx context.Context, r controller.Reader, logger *zap.Logger) (*cluster.NodeTopologySpec, error) {
	cfg, err := safe.ReaderGetByID[*config.MachineConfig](ctx, r, config.ActiveID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return nil, nil
		}

		return nil, fmt.Errorf("error fetching machine configuration: %w", err)
	}

	topology := cfg.Config().TopologyConfig()
	if topology == nil {
		return nil, nil
	}

	addr, err := safe.ReaderGetByID[*network.NodeAddress](ctx, r, network.FilteredNodeAddressID(network.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s))
	if err != nil && !state.IsNotFoundError(err) {
		return nil, fmt.Errorf("error fetching node addresses: %w", err)
	}

	md, err := safe.ReaderGetByID[*runtimeres.PlatformMetadata](ctx, r, runtimeres.PlatformMetadataID)
	if err != nil && !state.IsNotFoundError(err) {
		return nil, fmt.Errorf("error fetching platform metadata: %w", err)
	}

	for _, src := range topology.SourceConfig() {
		spec, err := fromSource(logger, src, md, addr)
		if err != nil {
			return nil, err
		}

		if spec != nil {
			spec.LabelKubernetesNode = topology.LabelKubernetesNode().ValueOrZero()

			return spec, nil
		}
	}

	return nil, nil
}

func fromSource(
	logger *zap.Logger,
	src configconfig.TopologySourceConfig,
	md *runtimeres.PlatformMetadata,
	addr *network.NodeAddress,
) (*cluster.NodeTopologySpec, error) {
	switch {
	case src.Platform():
		if md == nil {
			return nil, fmt.Errorf("%w: no platform metadata", errTopologySourceNotReady)
		}

		return fromPlatform(md), nil
	case len(src.Network()) > 0:
		if addr == nil || len(addr.TypedSpec().Addresses) == 0 {
			return nil, fmt.Errorf("%w: no node addresses", errTopologySourceNotReady)
		}

		return fromNetwork(logger, src.Network(), addr.TypedSpec().Addresses), nil
	case src.Static().IsPresent():
		return fromStatic(src.Static().ValueOrZero()), nil
	default:
		return nil, nil
	}
}

func fromStatic(cfg configconfig.TopologyStaticConfig) *cluster.NodeTopologySpec {
	return &cluster.NodeTopologySpec{
		Provider: cfg.Provider(),
		Region:   cfg.Region(),
		Zone:     cfg.Zone(),
	}
}

func fromNetwork(
	logger *zap.Logger,
	cfg map[netip.Prefix]configconfig.TopologyStaticConfig,
	addrs []netip.Prefix,
) *cluster.NodeTopologySpec {
	var (
		best    netip.Prefix
		matched []netip.Prefix
	)

	for prefix := range cfg {
		for _, addr := range addrs {
			if !prefix.Contains(addr.Addr()) {
				continue
			}

			matched = append(matched, prefix)

			if !best.IsValid() || prefix.Compare(best) < 0 {
				best = prefix
			}

			break
		}
	}

	if !best.IsValid() {
		return nil
	}

	if len(matched) > 1 {
		logger.Warn("topology network source matched multiple prefixes, using the lowest network address",
			zap.Stringers("matched", matched),
			zap.Stringer("selected", best),
		)
	}

	return fromStatic(cfg[best])
}

func fromPlatform(md *runtimeres.PlatformMetadata) *cluster.NodeTopologySpec {
	if md.TypedSpec().Region == "" && md.TypedSpec().Zone == "" {
		return nil
	}

	return &cluster.NodeTopologySpec{
		Provider: md.TypedSpec().Platform,
		Region:   md.TypedSpec().Region,
		Zone:     md.TypedSpec().Zone,
	}
}
