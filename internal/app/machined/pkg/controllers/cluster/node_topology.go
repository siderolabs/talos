// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cluster

import (
	"context"
	"fmt"
	"iter"
	"net/netip"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	configconfig "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// NodeTopologyController watches the machine topology configuration.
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
			Type:      network.AddressStatusType,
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

		r.ResetRestartBackoff()
	}
}

// resolve walks topology sources in order and returns the first one that yields a topology.
//
// Returns nil if there is no topology config, or no source matched.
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

	addrs, err := safe.ReaderListAll[*network.AddressStatus](ctx, r)
	if err != nil {
		return nil, fmt.Errorf("error fetching address status: %w", err)
	}

	md, err := safe.ReaderGetByID[*runtimeres.PlatformMetadata](ctx, r, runtimeres.PlatformMetadataID)
	if err != nil && !state.IsNotFoundError(err) {
		return nil, fmt.Errorf("error fetching platform metadata: %w", err)
	}

	for _, src := range topology.SourceConfig() {
		if spec := fromSource(logger, src, md, addrs.All()); spec != nil {
			spec.LabelKubernetesNode = topology.LabelKubernetesNode()

			return spec, nil
		}
	}

	return nil, nil
}

// fromSource resolves a single topology source, returning nil if it yields no topology.
func fromSource(
	logger *zap.Logger,
	src configconfig.TopologySourceConfig,
	md *runtimeres.PlatformMetadata,
	addrs iter.Seq[*network.AddressStatus],
) *cluster.NodeTopologySpec {
	switch {
	case src.Platform():
		return fromPlatform(md)
	case len(src.Network()) > 0:
		return fromNetwork(logger, src.Network(), addrs)
	case src.Static().IsPresent():
		return fromStatic(src.Static().ValueOrZero())
	default:
		return nil
	}
}

func fromStatic(cfg configconfig.TopologyStaticConfig) *cluster.NodeTopologySpec {
	return &cluster.NodeTopologySpec{
		Provider: cfg.Provider(),
		Region:   cfg.Region(),
		Zone:     cfg.Zone(),
	}
}

// fromNetwork picks the configured prefix containing any of the node addresses.
//
// If several prefixes match, the longest one wins; among equally long prefixes the lowest address wins,
// so the result never depends on map iteration order.
func fromNetwork(
	logger *zap.Logger,
	cfg map[netip.Prefix]configconfig.TopologyStaticConfig,
	addrs iter.Seq[*network.AddressStatus],
) *cluster.NodeTopologySpec {
	var (
		best    netip.Prefix
		matched []netip.Prefix
	)

	for prefix := range cfg {
		for addr := range addrs {
			if !prefix.Contains(addr.TypedSpec().Address.Addr()) {
				continue
			}

			matched = append(matched, prefix)

			if !best.IsValid() || betterMatch(prefix, best) {
				best = prefix
			}

			break
		}
	}

	if !best.IsValid() {
		return nil
	}

	if len(matched) > 1 {
		logger.Warn("topology network source matched multiple prefixes, using the most specific one",
			zap.Stringers("matched", matched),
			zap.Stringer("selected", best),
		)
	}

	return fromStatic(cfg[best])
}

func betterMatch(a, b netip.Prefix) bool {
	if a.Bits() != b.Bits() {
		return a.Bits() > b.Bits()
	}

	return a.Addr().Less(b.Addr())
}

// fromPlatform uses platform metadata, if the platform reported a region or zone.
func fromPlatform(md *runtimeres.PlatformMetadata) *cluster.NodeTopologySpec {
	if md == nil || (md.TypedSpec().Region == "" && md.TypedSpec().Zone == "") {
		return nil
	}

	return &cluster.NodeTopologySpec{
		Provider: md.TypedSpec().Platform,
		Region:   md.TypedSpec().Region,
		Zone:     md.TypedSpec().Zone,
	}
}
