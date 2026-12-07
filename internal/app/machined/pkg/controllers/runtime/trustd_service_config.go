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

	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// trustdNodeAddressID is the routed node addresses without the Kubernetes pod and service addresses (same as etcd).
var trustdNodeAddressID = network.FilteredNodeAddressID(network.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s)

// TrustdServiceConfigController publishes the addresses trustd listens on: the routed non-Kubernetes node addresses and loopback,
// not the wildcard, so other services can use the trustd port on the other addresses (e.g. Omni on SideroLink).
type TrustdServiceConfigController struct{}

// Name implements controller.Controller interface.
func (ctrl *TrustdServiceConfigController) Name() string {
	return "runtime.TrustdServiceConfigController"
}

// Inputs implements controller.Controller interface.
func (ctrl *TrustdServiceConfigController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: network.NamespaceName,
			Type:      network.NodeAddressType,
			ID:        optional.Some(trustdNodeAddressID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *TrustdServiceConfigController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: runtime.TrustdServiceConfigType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *TrustdServiceConfigController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		routed, err := safe.ReaderGetByID[*network.NodeAddress](ctx, r, trustdNodeAddressID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("error getting routed node addresses: %w", err)
		}

		r.StartTrackingOutputs()

		// without node addresses the config is unpublished, so trustd neither starts with an empty list nor keeps stale ones
		if routed != nil {
			if err = safe.WriterModify(ctx, r, runtime.NewTrustdServiceConfig(), func(cfg *runtime.TrustdServiceConfig) error {
				// 127.0.0.1 is dialed by the trustd health check;
				// ::1 is left out: no client uses it, and it doesn't exist if IPv6 is disabled
				cfg.TypedSpec().ListenAddresses = append([]netip.Addr{netip.MustParseAddr("127.0.0.1")}, routed.TypedSpec().IPs()...)

				return nil
			}); err != nil {
				return fmt.Errorf("error updating trustd service config: %w", err)
			}
		}

		if err = safe.CleanupOutputs[*runtime.TrustdServiceConfig](ctx, r); err != nil {
			return err
		}

		r.ResetRestartBackoff()
	}
}
