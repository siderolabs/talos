// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"context"
	"fmt"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

// NetworkController reports whether the host side of each container's network is ready.
//
// It keeps the node-wide LinkStatus churn away from InstanceController, which only watches the
// per-container ContainerNetworkStatus this writes.
type NetworkController struct{}

// Name implements controller.Controller interface.
func (ctrl *NetworkController) Name() string {
	return "containers.NetworkController"
}

// Inputs implements controller.Controller interface.
func (ctrl *NetworkController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: containers.NamespaceName,
			Type:      containers.ContainerSpecType,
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
func (ctrl *NetworkController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: containers.ContainerNetworkStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *NetworkController) Run(ctx context.Context, runtime controller.Runtime, logger *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-runtime.EventCh():
		}

		if err := ctrl.reconcile(ctx, runtime); err != nil {
			logger.Error("failed to reconcile container networks", zap.Error(err))

			return err
		}

		runtime.ResetRestartBackoff()
	}
}

func (ctrl *NetworkController) reconcile(ctx context.Context, runtime controller.Runtime) error {
	containerSpecs, err := safe.ReaderListAll[*containers.ContainerSpec](ctx, runtime)
	if err != nil {
		return fmt.Errorf("failed to list container specs: %w", err)
	}

	runtime.StartTrackingOutputs()

	for containerSpec := range containerSpecs.All() {
		containerSpecID := containerSpec.Metadata().ID()
		networkSpec := containerSpec.TypedSpec().Network

		waitingFor, err := networkSpec.BridgesReady(ctx, runtime)
		if err != nil {
			return err
		}

		if err := safe.WriterModify(ctx, runtime,
			containers.NewContainerNetworkStatus(containers.NamespaceName, containerSpecID),
			func(res *containers.ContainerNetworkStatus) error {
				res.TypedSpec().Ready = len(waitingFor) == 0
				res.TypedSpec().Links = networkSpec.Links()
				res.TypedSpec().WaitingFor = waitingFor

				return nil
			},
		); err != nil {
			return fmt.Errorf("failed to write network status %q: %w", containerSpecID, err)
		}
	}

	if err := safe.CleanupOutputs[*containers.ContainerNetworkStatus](ctx, runtime); err != nil {
		return fmt.Errorf("failed to clean up outputs: %w", err)
	}

	return nil
}
