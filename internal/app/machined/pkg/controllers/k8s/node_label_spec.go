// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8s

import (
	"context"
	"fmt"
	"maps"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/labels"
	"github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// NodeLabelSpecController manages k8s.NodeLabelsConfig based on configuration.
type NodeLabelSpecController struct{}

// Name implements controller.Controller interface.
func (ctrl *NodeLabelSpecController) Name() string {
	return "k8s.NodeLabelSpecController"
}

// Inputs implements controller.Controller interface.
func (ctrl *NodeLabelSpecController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: config.NamespaceName,
			Type:      config.MachineConfigType,
			ID:        optional.Some(config.ActiveID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: runtime.NamespaceName,
			Type:      runtime.ExtensionStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: cluster.NamespaceName,
			Type:      cluster.NodeTopologyType,
			ID:        optional.Some(cluster.LocalNodeTopology),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *NodeLabelSpecController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: k8s.NodeLabelSpecType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo
func (ctrl *NodeLabelSpecController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		cfg, err := safe.ReaderGetByID[*config.MachineConfig](ctx, r, config.ActiveID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("error getting config: %w", err)
		}

		topo, err := safe.ReaderGetByID[*cluster.NodeTopology](ctx, r, cluster.LocalNodeTopology)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("error getting node topology: %w", err)
		}

		r.StartTrackingOutputs()

		nodeLabels := map[string]string{}

		// topology goes first, so that labels from the machine configuration take precedence
		if topo != nil && topo.TypedSpec().LabelKubernetesNode {
			topologyToNodeLabels(logger, nodeLabels, topo.TypedSpec())
		}

		if cfg != nil && cfg.Config().K8sNodeConfig() != nil {
			maps.Copy(nodeLabels, cfg.Config().K8sNodeConfig().Labels())
		}

		if err = extensionsToNodeKV(
			ctx, r, nodeLabels,
			func(labelValue string) bool {
				return labels.ValidateLabelValue(labelValue) == nil
			},
		); err != nil {
			return fmt.Errorf("error converting extensions to node labels: %w", err)
		}

		for key, value := range nodeLabels {
			if err = safe.WriterModify(ctx, r, k8s.NewNodeLabelSpec(key), func(k *k8s.NodeLabelSpec) error {
				k.TypedSpec().Key = key
				k.TypedSpec().Value = value

				return nil
			}); err != nil {
				return fmt.Errorf("error updating node label spec: %w", err)
			}
		}

		if err = safe.CleanupOutputs[*k8s.NodeLabelSpec](ctx, r); err != nil {
			return err
		}
	}
}

// topologyToNodeLabels adds well-known topology labels, skipping empty and invalid values.
//
// Platform metadata is not validated by the config, so values are checked here.
func topologyToNodeLabels(logger *zap.Logger, nodeLabels map[string]string, topo *cluster.NodeTopologySpec) {
	for key, value := range map[string]string{
		constants.LabelTopologyRegion: topo.Region,
		constants.LabelTopologyZone:   topo.Zone,
	} {
		if value == "" {
			continue
		}

		if err := labels.ValidateLabelValue(value); err != nil {
			logger.Warn("skipping invalid topology label", zap.String("label", key), zap.Error(err))

			continue
		}

		nodeLabels[key] = value
	}
}

func extensionsToNodeKV(ctx context.Context, r controller.Reader, spec map[string]string, valueFilter func(string) bool) error {
	extensionStatuses, err := safe.ReaderListAll[*runtime.ExtensionStatus](ctx, r)
	if err != nil {
		return fmt.Errorf("error listing extension statuses: %w", err)
	}

	for extensionStatus := range extensionStatuses.All() {
		if extensionStatus.TypedSpec().Metadata.Name == "" {
			continue
		}

		name := constants.K8sExtensionPrefix + extensionStatus.TypedSpec().Metadata.Name
		value := extensionStatus.TypedSpec().Metadata.Version

		if labels.ValidateQualifiedName(name) == nil && valueFilter(value) {
			spec[name] = value
		}
	}

	return nil
}
