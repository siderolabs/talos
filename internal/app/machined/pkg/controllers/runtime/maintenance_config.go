// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/siderolink"
)

// MaintenanceConfigController manages Maintenance Service config: which address it should listen on, etc.
type MaintenanceConfigController struct{}

// Name implements controller.Controller interface.
func (ctrl *MaintenanceConfigController) Name() string {
	return "runtime.MaintenanceConfigController"
}

// Inputs implements controller.Controller interface.
func (ctrl *MaintenanceConfigController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: config.NamespaceName,
			Type:      siderolink.ConfigType,
			ID:        optional.Some(siderolink.ConfigID),
		},
		{
			Namespace: network.NamespaceName,
			Type:      network.NodeAddressType,
			ID:        optional.Some(network.NodeAddressCurrentID),
		},
		{
			Namespace: config.NamespaceName,
			Type:      siderolink.StatusType,
			ID:        optional.Some(siderolink.StatusID),
		},
		{
			Namespace: network.NamespaceName,
			Type:      network.AddressStatusType,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *MaintenanceConfigController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: runtime.MaintenanceServiceConfigType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo
func (ctrl *MaintenanceConfigController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		nodeAddresses, err := safe.ReaderGetByID[*network.NodeAddress](ctx, r, network.NodeAddressCurrentID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("error getting node address: %w", err)
		}

		var (
			listenAddress       string
			reachableAddresses  []netip.Addr
			sideroLinkInterface *network.AddressStatus
		)

		if nodeAddresses != nil {
			reachableAddresses = nodeAddresses.TypedSpec().IPs()
		}

		_, err = safe.ReaderGetByID[*siderolink.Config](ctx, r, siderolink.ConfigID)

		// check if SideroLink config exists:
		switch {
		// * if it exists, wait for the SideroLink interface to be provisioned and listen only on it
		case err == nil:
			sideroLinkInterface, err = getSideroLinkAddress(ctx, r)
			if err != nil {
				return err
			}

			if sideroLinkInterface != nil {
				addr := sideroLinkInterface.TypedSpec().Address.Addr()

				listenAddress = nethelpers.JoinHostPort(addr.String(), constants.ApidPort)
				reachableAddresses = []netip.Addr{addr}
			}
		// * if it doesn't exist, listen on '*'
		case state.IsNotFoundError(err):
			listenAddress = fmt.Sprintf(":%d", constants.ApidPort)
		default:
			return fmt.Errorf("error getting siderolink config: %w", err)
		}

		if listenAddress == "" {
			// drop config
			if err = r.Destroy(ctx, runtime.NewMaintenanceServiceConfig().Metadata()); err != nil && !state.IsNotFoundError(err) {
				return fmt.Errorf("error destroying maintenance config: %w", err)
			}
		} else {
			// create/update config
			if err = safe.WriterModify(ctx, r, runtime.NewMaintenanceServiceConfig(),
				func(config *runtime.MaintenanceServiceConfig) error {
					config.TypedSpec().ListenAddress = listenAddress
					config.TypedSpec().ReachableAddresses = reachableAddresses

					if sideroLinkInterface != nil {
						config.TypedSpec().SideroLinkInterface = sideroLinkInterface.TypedSpec().LinkName
						config.TypedSpec().SideroLinkInterfaceIndex = sideroLinkInterface.TypedSpec().LinkIndex
					} else {
						config.TypedSpec().SideroLinkInterface = ""
						config.TypedSpec().SideroLinkInterfaceIndex = 0
					}

					return nil
				}); err != nil {
				return fmt.Errorf("error updating maintenance config: %w", err)
			}
		}

		r.ResetRestartBackoff()
	}
}

// getSideroLinkAddress returns the status of the node address on the SideroLink interface.
//
// The SideroLink interface name and the node address come from the SideroLink status, as provisioned.
// The address is never guessed by its shape, as anyone on the network might announce an address which looks like a SideroLink one.
//
// The address status is required to make sure the address is actually assigned, and to get the interface index:
// if the interface is re-created, the index changes.
func getSideroLinkAddress(ctx context.Context, r controller.Reader) (*network.AddressStatus, error) {
	status, err := safe.ReaderGetByID[*siderolink.Status](ctx, r, siderolink.StatusID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return nil, nil //nolint:nilnil
		}

		return nil, fmt.Errorf("error getting siderolink status: %w", err)
	}

	if status.TypedSpec().LinkName == "" || !status.TypedSpec().NodeAddress.IsValid() {
		// not provisioned yet
		return nil, nil //nolint:nilnil
	}

	address, err := safe.ReaderGetByID[*network.AddressStatus](ctx, r, network.AddressID(status.TypedSpec().LinkName, status.TypedSpec().NodeAddress))
	if err != nil {
		if state.IsNotFoundError(err) {
			// address is not assigned yet
			return nil, nil //nolint:nilnil
		}

		return nil, fmt.Errorf("error getting siderolink address status: %w", err)
	}

	if address.TypedSpec().LinkIndex == 0 {
		return nil, nil //nolint:nilnil
	}

	return address, nil
}
