// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime

import (
	"context"
	"fmt"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/go-procfs/procfs"
	"go.uber.org/zap"

	siderolinkctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/siderolink"
	v1alpha1runtime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/endpoint"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/secrets"
)

// APIServiceConfigController provides apid service configuration.
type APIServiceConfigController struct {
	// Cmdline and V1Alpha1Mode are used to check whether SideroLink is configured.
	Cmdline      *procfs.Cmdline
	V1Alpha1Mode v1alpha1runtime.Mode
}

// Name implements controller.Controller interface.
func (ctrl *APIServiceConfigController) Name() string {
	return "runtime.APIServiceConfigController"
}

// Inputs implements controller.Controller interface.
func (ctrl *APIServiceConfigController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: runtime.NamespaceName,
			Type:      runtime.MaintenanceServiceRequestType,
			ID:        optional.Some(runtime.MaintenanceServiceRequestID),
			Kind:      controller.InputStrong,
		},
		{
			Namespace: runtime.NamespaceName,
			Type:      runtime.MaintenanceServiceConfigType,
			ID:        optional.Some(runtime.MaintenanceServiceConfigID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: secrets.NamespaceName,
			Type:      secrets.APIType,
			ID:        optional.Some(secrets.APIID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: config.NamespaceName,
			Type:      config.MachineConfigType,
			ID:        optional.Some(config.ActiveID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *APIServiceConfigController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: runtime.APIServiceConfigType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo,cyclop
func (ctrl *APIServiceConfigController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		request, err := safe.ReaderGetByID[*runtime.MaintenanceServiceRequest](ctx, r, runtime.MaintenanceServiceRequestID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("failed to get maintenance service request: %w", err)
		}

		if request != nil && request.Metadata().Phase() == resource.PhaseTearingDown {
			// remove the finalizer
			if err = r.RemoveFinalizer(ctx, request.Metadata(), ctrl.Name()); err != nil {
				return fmt.Errorf("failed to remove finalizer: %w", err)
			}

			request = nil
		}

		// immediately add a finalizer
		if request != nil {
			if err = r.AddFinalizer(ctx, request.Metadata(), ctrl.Name()); err != nil {
				return fmt.Errorf("failed to add finalizer: %w", err)
			}
		}

		cfg, err := safe.ReaderGetByID[*runtime.MaintenanceServiceConfig](ctx, r, runtime.MaintenanceServiceConfigID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("failed to get maintenance service config: %w", err)
		}

		cert, err := safe.ReaderGetByID[*secrets.API](ctx, r, secrets.APIID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("failed to get API secret: %w", err)
		}

		r.StartTrackingOutputs()

		// decide whether to create maintenance mode API or not
		if request != nil {
			if cfg != nil && !ctrl.sideroLinkMatches(ctx, r, cfg, logger) {
				// the maintenance service config is not up to date with the SideroLink configuration yet,
				// don't start the API until it catches up
				cfg = nil
			}

			if cfg != nil {
				if err = safe.WriterModify(
					ctx, r,
					runtime.NewAPIServiceConfig(),
					func(r *runtime.APIServiceConfig) error {
						r.TypedSpec().ListenAddress = cfg.TypedSpec().ListenAddress
						r.TypedSpec().NodeRoutingDisabled = true
						r.TypedSpec().ReadonlyRoleMode = true
						r.TypedSpec().SkipVerifyingClientCert = true
						r.TypedSpec().SideroLinkInterface = cfg.TypedSpec().SideroLinkInterface
						r.TypedSpec().SideroLinkInterfaceIndex = cfg.TypedSpec().SideroLinkInterfaceIndex

						return nil
					},
				); err != nil {
					return fmt.Errorf("failed to create API service config: %w", err)
				}
			}
		} else if cert != nil && !cert.TypedSpec().SkipVerifyingClientCert {
			if err = safe.WriterModify(
				ctx, r,
				runtime.NewAPIServiceConfig(),
				func(r *runtime.APIServiceConfig) error {
					r.TypedSpec().ListenAddress = fmt.Sprintf(":%d", constants.ApidPort)
					r.TypedSpec().NodeRoutingDisabled = false
					r.TypedSpec().ReadonlyRoleMode = false
					r.TypedSpec().SkipVerifyingClientCert = false
					r.TypedSpec().SideroLinkInterface = ""
					r.TypedSpec().SideroLinkInterfaceIndex = 0

					return nil
				},
			); err != nil {
				return fmt.Errorf("failed to create API service config: %w", err)
			}
		}

		if err = safe.CleanupOutputs[*runtime.APIServiceConfig](ctx, r); err != nil {
			return fmt.Errorf("failed to cleanup API service config outputs: %w", err)
		}
	}
}

// sideroLinkMatches checks that the maintenance service config matches the SideroLink configuration.
//
// The maintenance service config is derived from the SideroLink configuration by other controllers,
// so it might lag behind: e.g. the machine config with SideroLink settings is loaded right before the maintenance
// service is requested. The SideroLink configuration is checked here directly from its sources (kernel cmdline and
// the active machine config, which is set before the maintenance service is requested), so that the API never starts
// on all addresses if SideroLink is configured, and is never bound to SideroLink if it is not configured.
//
// An unparseable SideroLink API endpoint is treated as not configured.
func (ctrl *APIServiceConfigController) sideroLinkMatches(
	ctx context.Context, r controller.Reader, cfg *runtime.MaintenanceServiceConfig, logger *zap.Logger,
) bool {
	machineConfig, err := safe.ReaderGetByID[*config.MachineConfig](ctx, r, config.ActiveID)
	if err != nil && !state.IsNotFoundError(err) {
		logger.Warn("failed to get machine config", zap.Error(err))

		return false
	}

	sideroLinkConfigured := false

	if ep := siderolinkctrl.APIEndpoint(ctrl.Cmdline, ctrl.V1Alpha1Mode, machineConfig); ep != "" {
		// if the endpoint can't be parsed, SideroLink will never be provisioned, so treat it as not configured:
		// the API is started on all addresses, so that the configuration can be fixed
		if _, err = endpoint.Parse(ep); err != nil {
			logger.Warn("ignoring invalid SideroLink API endpoint", zap.Error(err))
		} else {
			sideroLinkConfigured = true
		}
	}

	sideroLinkBound := cfg.TypedSpec().SideroLinkInterfaceIndex != 0

	if sideroLinkConfigured != sideroLinkBound {
		logger.Info("waiting for the maintenance service config to match SideroLink configuration",
			zap.Bool("siderolink_configured", sideroLinkConfigured),
			zap.Bool("siderolink_bound", sideroLinkBound),
		)

		return false
	}

	return true
}
