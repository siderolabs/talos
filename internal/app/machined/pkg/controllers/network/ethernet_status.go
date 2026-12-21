// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package network

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/jsimonetti/rtnetlink/v2"
	"github.com/mdlayher/ethtool"
	"github.com/siderolabs/gen/xslices"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/internal/trigger"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network/watch"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

// EthernetStatusController reports Ethernet link statuses.
type EthernetStatusController struct{}

// Name implements controller.Controller interface.
func (ctrl *EthernetStatusController) Name() string {
	return "network.EthernetStatusController"
}

// Inputs implements controller.Controller interface.
func (ctrl *EthernetStatusController) Inputs() []controller.Input {
	return nil
}

// Outputs implements controller.Controller interface.
func (ctrl *EthernetStatusController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: network.EthernetStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *EthernetStatusController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	// wait for udevd to be healthy, which implies that all link renames are done
	if err := runtime.WaitForDevicesReady(
		ctx, r,
		[]controller.Input{
			{
				Namespace: network.NamespaceName,
				Type:      network.LinkSpecType,
				Kind:      controller.InputWeak,
			},
		},
	); err != nil {
		return err
	}

	// create watch connections to ethtool via genetlink
	// these connections are used only to join multicast groups and receive notifications on changes
	// other connections are used to send requests and receive responses, as we can't mix the notifications and request/responses
	ethtoolWatcher, err := watch.NewEthtool(trigger.NewDefaultRateLimitedTrigger(ctx, r))
	if err != nil {
		logger.Warn("ethtool watcher failed to start", zap.Error(err))

		return nil
	}

	defer ethtoolWatcher.Done()

	conn, err := rtnetlink.Dial(nil)
	if err != nil {
		return fmt.Errorf("error dialing rtnetlink socket: %w", err)
	}

	defer conn.Close() //nolint:errcheck

	ethClient, err := ethtool.New()
	if err != nil {
		logger.Warn("error dialing ethtool socket", zap.Error(err))

		return nil
	}

	defer ethClient.Close() //nolint:errcheck

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		r.StartTrackingOutputs()

		if err = ctrl.reconcile(ctx, r, logger, conn, ethClient); err != nil {
			return err
		}

		if err = safe.CleanupOutputs[*network.EthernetStatus](ctx, r); err != nil {
			return err
		}
	}
}

// reconcile function runs for every reconciliation loop querying the ethtool state and updating resources.
//
//nolint:gocyclo,cyclop
func (ctrl *EthernetStatusController) reconcile(
	ctx context.Context,
	r controller.Runtime,
	logger *zap.Logger,
	conn *rtnetlink.Conn,
	ethClient *ethtool.Client,
) error {
	// links are listed via rtnetlink and queried one by one, as an ethtool dump of link info
	// aborts completely on the first link which fails to report its link settings
	links, err := conn.Link.List()
	if err != nil {
		return fmt.Errorf("error listing links: %w", err)
	}

	for _, link := range links {
		iface := ethtool.Interface{
			Index: int(link.Index),
		}

		lgger := logger.With(zap.String("interface", link.Attributes.Name))

		linkInfo, err := ethClient.LinkInfo(iface)

		var linkSettingsUnavailable bool

		switch {
		case err == nil:
		case errors.Is(err, unix.ENODEV):
			// link settings are not available right now, e.g. the driver detached the PHY as the link is down (r8169),
			// or the link is gone; the rest of the status might still be available
			linkSettingsUnavailable = true
		case errors.Is(err, os.ErrNotExist):
			// not supported by ethtool, skip the link
			continue
		default:
			lgger.Warn("error getting link info", zap.Error(err))

			continue
		}

		linkState, err := ethClient.LinkState(iface)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			lgger.Warn("error getting link state", zap.Error(err))
		}

		linkMode, err := ethClient.LinkMode(iface)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			lgger.Warn("error getting link mode", zap.Error(err))
		}

		rings, err := ethClient.Rings(iface)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			lgger.Warn("error getting rings", zap.Error(err))
		}

		features, err := ethClient.Features(iface)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			lgger.Warn("error getting features", zap.Error(err))
		}

		channels, err := ethClient.Channels(iface)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			lgger.Warn("error getting channels", zap.Error(err))
		}

		wolMode, err := ethClient.WakeOnLAN(iface)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			lgger.Warn("error getting Wake-on-LAN", zap.Error(err))
		}

		pause, err := ethClient.Pause(iface)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			lgger.Warn("error getting flow control", zap.Error(err))
		}

		if linkSettingsUnavailable && features == nil {
			// features can be queried for any link, so if they are not available either, the link is gone
			continue
		}

		if err := safe.WriterModify(ctx, r, network.NewEthernetStatus(network.NamespaceName, link.Attributes.Name), func(res *network.EthernetStatus) error {
			if linkInfo != nil {
				res.TypedSpec().Port = nethelpers.Port(linkInfo.Port)
			} else {
				res.TypedSpec().Port = nethelpers.Other
			}

			if linkMode != nil {
				res.TypedSpec().Duplex = nethelpers.Duplex(linkMode.Duplex)
				res.TypedSpec().OurModes = xslices.Map(linkMode.Ours, func(m ethtool.AdvertisedLinkMode) string { return m.Name })
				res.TypedSpec().PeerModes = xslices.Map(linkMode.Peer, func(m ethtool.AdvertisedLinkMode) string { return m.Name })
			} else {
				res.TypedSpec().Duplex = nethelpers.Unknown
				res.TypedSpec().OurModes = nil
				res.TypedSpec().PeerModes = nil
			}

			if linkState == nil {
				res.TypedSpec().LinkState = nil
			} else {
				res.TypedSpec().LinkState = new(linkState.Link)
			}

			if rings == nil {
				res.TypedSpec().Rings = nil
			} else {
				res.TypedSpec().Rings = &network.EthernetRingsStatus{
					RXMax:           rings.RXMax.Ptr(),
					RXMiniMax:       rings.RXMiniMax.Ptr(),
					RXJumboMax:      rings.RXJumboMax.Ptr(),
					TXMax:           rings.TXMax.Ptr(),
					TXPushBufLenMax: rings.TXPushBufLenMax.Ptr(),
					RX:              rings.RX.Ptr(),
					RXMini:          rings.RXMini.Ptr(),
					RXJumbo:         rings.RXJumbo.Ptr(),
					TX:              rings.TX.Ptr(),
					RXBufLen:        rings.RXBufLen.Ptr(),
					CQESize:         rings.CQESize.Ptr(),
					TXPush:          rings.TXPush.Ptr(),
					RXPush:          rings.RXPush.Ptr(),
					TXPushBufLen:    rings.TXPushBufLen.Ptr(),
					TCPDataSplit:    rings.TCPDataSplit.Ptr(),
				}
			}

			if features == nil {
				res.TypedSpec().Features = nil
			} else {
				res.TypedSpec().Features = xslices.Map(features, func(f ethtool.FeatureInfo) network.EthernetFeatureStatus {
					return network.EthernetFeatureStatus{
						Name:   f.Name,
						Status: f.State() + f.Suffix(),
					}
				})
			}

			if channels == nil {
				res.TypedSpec().Channels = nil
			} else {
				res.TypedSpec().Channels = &network.EthernetChannelsStatus{
					RXMax:       channels.RXMax.Ptr(),
					TXMax:       channels.TXMax.Ptr(),
					OtherMax:    channels.OtherMax.Ptr(),
					CombinedMax: channels.CombinedMax.Ptr(),

					RX:       channels.RXCount.Ptr(),
					TX:       channels.TXCount.Ptr(),
					Other:    channels.OtherCount.Ptr(),
					Combined: channels.CombinedCount.Ptr(),
				}
			}

			res.TypedSpec().WakeOnLAN = nil

			if wolMode != nil {
				for mode := nethelpers.WOLModeMin; mode <= nethelpers.WOLModeMax; mode <<= 1 {
					if (nethelpers.WOLMode(wolMode.Modes) & mode) == mode {
						res.TypedSpec().WakeOnLAN = append(res.TypedSpec().WakeOnLAN, mode)
					}
				}
			}

			res.TypedSpec().FlowControl = nil

			if pause != nil {
				res.TypedSpec().FlowControl = &network.EthernetFlowControlStatus{
					RX:      pause.RX.Ptr(),
					TX:      pause.TX.Ptr(),
					Autoneg: pause.Autoneg.Ptr(),
				}
			}

			return nil
		}); err != nil {
			return fmt.Errorf("error updating EthernetStatus resource: %w", err)
		}
	}

	return nil
}
