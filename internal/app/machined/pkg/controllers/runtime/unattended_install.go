// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/gen/xerrors"
	"go.uber.org/zap"

	v1alpha1runtime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/install"
	"github.com/siderolabs/talos/pkg/images"
	talosconfig "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/types/block/blockhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	crires "github.com/siderolabs/talos/pkg/machinery/resources/cri"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// UnattendedInstallController performs an unattended install driven by the UnattendedInstallConfig config document.
//
// It mirrors the legacy `.machine.install` install behavior, but is driven entirely by the multi-document
// config. It does NOT reboot the node after a successful install; reboot is handled separately.
type UnattendedInstallController struct {
	V1Alpha1Mode v1alpha1runtime.Mode

	// State is the resource state used to match the install disk.
	State state.State

	// InstalledFunc reports whether the node is already installed to disk.
	InstalledFunc func() bool

	// PlatformFunc returns the platform name (e.g. "metal", "aws", etc.).
	PlatformFunc func() string

	// InstallFunc runs the installer for the given image on the given disk.
	//
	// A failure is retried only if it is tagged with install.InstallerNotStarted (the disk is untouched):
	// any other failure is final for this boot, as running the installer again would wipe a disk which
	// might already have the volumes provisioned (and mounted) from the partially written partition table.
	//
	// It is a field to allow the install side-effect to be stubbed in tests.
	InstallFunc func(ctx context.Context, disk, image string, wipe bool) error

	// PostInstallFunc finishes the install after the installer succeeded (e.g. syncing META).
	//
	// A failure is retried without running the installer again.
	PostInstallFunc func(ctx context.Context) error

	// installMu provides single-flight semantics for the install: only one install may run at a time.
	installMu sync.Mutex
	// installerDone records, in-memory, that the installer has succeeded this boot, so it is never run
	// twice, even if the post-install step fails and is retried.
	installerDone bool
	// installDone records, in-memory, that the install (including the post-install step and the reboot request)
	// has completed this boot, so it is never run twice even if the status resource read lags behind a just-written value.
	installDone bool
	// installFailure records, in-memory, the installer failure which can't be retried this boot.
	installFailure error
}

// NewUnattendedInstallController creates an UnattendedInstallController wired to the runtime, with the
// default install behavior (run the installer container, waiting for the image cache around it).
func NewUnattendedInstallController(rt v1alpha1runtime.Runtime) *UnattendedInstallController {
	resources := rt.State().V1Alpha2().Resources()

	return &UnattendedInstallController{
		V1Alpha1Mode:  rt.State().Platform().Mode(),
		State:         resources,
		InstalledFunc: rt.State().Machine().Installed,
		PlatformFunc:  rt.State().Platform().Name,
		InstallFunc: func(ctx context.Context, disk, image string, wipe bool) error {
			if err := crires.WaitForImageCache(ctx, resources); err != nil {
				return xerrors.NewTagged[install.InstallerNotStarted](fmt.Errorf("failed to wait for the image cache: %w", err))
			}

			return install.RunInstallerContainer(
				disk,
				rt.State().Platform().Name(),
				image,
				rt.Config(),
				rt.ConfigContainer(),
				resources,
				crires.RegistryBuilder(resources),
				install.WithForce(true),
				install.WithZero(wipe),
				install.WithGrubUseUKICmdline(true),
			)
		},
		PostInstallFunc: func(ctx context.Context) error {
			// the install sequence (which reloads/flushes META after the installer) is skipped when the
			// UnattendedInstallConfig document drives the install, so merge the in-memory META with what
			// the installer wrote into the partition it just created here
			meta := rt.State().Machine().Meta()

			if err := install.ReloadMeta(ctx, resources, meta); err != nil {
				return err
			}

			if err := install.SyncMeta(ctx, resources, meta); err != nil {
				return err
			}

			return crires.WaitForImageCacheCopy(ctx, resources)
		},
	}
}

// Name implements controller.Controller interface.
func (ctrl *UnattendedInstallController) Name() string {
	return "runtime.UnattendedInstallController"
}

// Inputs implements controller.Controller interface.
func (ctrl *UnattendedInstallController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: config.NamespaceName,
			Type:      config.MachineConfigType,
			ID:        optional.Some(config.ActiveID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: runtime.NamespaceName,
			Type:      runtime.ImageFactorySchematicType,
			ID:        optional.Some(runtime.ImageFactorySchematicID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.DiskType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *UnattendedInstallController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: runtime.UnattendedInstallStatusType,
			Kind: controller.OutputExclusive,
		},
		{
			Type: runtime.RebootRequestType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *UnattendedInstallController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	if ctrl.V1Alpha1Mode == v1alpha1runtime.ModeContainer {
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		if err := ctrl.run(ctx, r, logger); err != nil {
			return err
		}
	}
}

func (ctrl *UnattendedInstallController) run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	cfg, err := safe.ReaderGetByID[*config.MachineConfig](ctx, r, config.ActiveID)
	if err != nil && !state.IsNotFoundError(err) {
		return fmt.Errorf("error getting machine config: %w", err)
	}

	var doc talosconfig.UnattendedInstallConfig

	if cfg != nil {
		doc = cfg.Config().UnattendedInstallConfig()
	}

	r.StartTrackingOutputs()

	if doc != nil {
		if err = ctrl.reconcile(ctx, r, logger, doc); err != nil {
			return err
		}
	}

	return safe.CleanupOutputs[*runtime.UnattendedInstallStatus](ctx, r)
}

//nolint:gocyclo,cyclop
func (ctrl *UnattendedInstallController) reconcile(
	ctx context.Context,
	r controller.Runtime,
	logger *zap.Logger,
	doc talosconfig.UnattendedInstallConfig,
) error {
	// Once we have recorded a completed install for this boot, the install target is fixed.
	// A new disk later matching the selector must not flip the reported disk or trigger a reinstall.
	if existing, err := safe.ReaderGetByID[*runtime.UnattendedInstallStatus](ctx, r, runtime.UnattendedInstallStatusID); err != nil {
		if !state.IsNotFoundError(err) {
			return fmt.Errorf("error getting unattended install status: %w", err)
		}
	} else if phase := existing.TypedSpec().Phase; phase == runtime.UnattendedInstallPhaseInstalled || phase == runtime.UnattendedInstallPhaseWaitingForReboot {
		// re-affirm the status (so CleanupOutputs retains it): the install target is fixed and a new
		// disk later matching the selector must not trigger a reinstall.
		//
		// the phase is preserved as is: `waiting-for-reboot` must never be downgraded to `installed`,
		// as the phase gates APIs which shouldn't run in the pre-reboot window (e.g. bootstrap).
		return ctrl.setStatus(ctx, r, doc, phase, nil)
	}

	// single-flight: only one install may run at a time.
	if !ctrl.installMu.TryLock() {
		// an install is already in progress; keep the status and wait for it to complete.
		return ctrl.setStatus(ctx, r, doc, runtime.UnattendedInstallPhaseInstalling, nil)
	}
	defer ctrl.installMu.Unlock()

	// the outcome of the installer run in this boot takes precedence over the node state: e.g. a failed
	// install might have already written META, which makes the node look installed.
	switch {
	case ctrl.installDone:
		// the install already completed this boot: don't run it again, just keep the status as installed.
		return ctrl.setStatus(ctx, r, doc, ctrl.installedPhase(doc), nil)
	case ctrl.installFailure != nil:
		// the installer failed after it might have touched the disk: keep the failure until the reboot.
		return ctrl.setStatus(ctx, r, doc, runtime.UnattendedInstallPhaseFailed, ctrl.installFailure)
	case ctrl.installerDone:
		// the installer succeeded, but the post-install step failed: retry just that step.
		return ctrl.postInstall(ctx, r, logger, doc)
	}

	if ctrl.InstalledFunc() {
		return ctrl.setStatus(ctx, r, doc, ctrl.installedPhase(doc), nil)
	}

	// resolve the target disk from the CEL selector against the discovered disks.
	// the selector still matches after the install, so the disk is re-resolved and reported in the
	// status after a reboot (the status resource is in-memory and gone after reboot).
	matchExpr := doc.VolumeSelector()

	matchedDisks, err := blockhelpers.MatchDisks(ctx, ctrl.State, &matchExpr)
	if err != nil {
		return fmt.Errorf("failed to match install disk: %w", err)
	}

	var disk string

	if len(matchedDisks) > 0 {
		if len(matchedDisks) > 1 {
			logger.Warn("multiple disks matched the install selector, using the first one",
				zap.Int("matched", len(matchedDisks)),
				zap.String("disk", matchedDisks[0].TypedSpec().DevPath),
			)
		}

		if disk, err = filepath.EvalSymlinks(matchedDisks[0].TypedSpec().DevPath); err != nil {
			return fmt.Errorf("failed to resolve disk symlink: %w", err)
		}
	}

	if len(matchedDisks) == 0 {
		// disks may not have been discovered yet; record and wait for the next event.
		return ctrl.setStatus(ctx, r, doc, runtime.UnattendedInstallPhasePending, fmt.Errorf("no disk matched the selector"))
	}

	installerImage := doc.InstallerImage()
	if installerImage == "" {
		installerImage, err = ctrl.getInstallerFromBootEntry(ctx, r)
		if err != nil {
			return ctrl.setStatus(ctx, r, doc, runtime.UnattendedInstallPhaseFailed, fmt.Errorf("failed to determine installer image: %w", err))
		}

		logger.Warn("installer image not specified in config, using image from boot entry", zap.String("image", installerImage))
	}

	if err = ctrl.setStatus(ctx, r, doc, runtime.UnattendedInstallPhaseInstalling, nil); err != nil {
		return err
	}

	logger.Info("installing Talos", zap.String("disk", disk), zap.String("image", installerImage))

	if err = ctrl.InstallFunc(ctx, disk, installerImage, doc.VolumeWipe()); err != nil {
		err = fmt.Errorf("failed to run installer: %w", err)

		if !install.IsInstallerNotStarted(err) {
			// the installer might have rewritten the partition table, so the volumes might be already
			// provisioned (and mounted) on the disk: running the installer again would wipe them in use.
			ctrl.installFailure = err

			logger.Error("install failed, not retrying until the reboot", zap.Error(err))

			return ctrl.setStatus(ctx, r, doc, runtime.UnattendedInstallPhaseFailed, err)
		}

		if statErr := ctrl.setStatus(ctx, r, doc, runtime.UnattendedInstallPhaseFailed, err); statErr != nil {
			err = errors.Join(err, fmt.Errorf("failed to flush install failure status: %w", statErr))
		}

		return err
	}

	ctrl.installerDone = true

	return ctrl.postInstall(ctx, r, logger, doc)
}

// postInstall finishes the install after the installer succeeded, and requests a reboot if needed.
func (ctrl *UnattendedInstallController) postInstall(
	ctx context.Context,
	r controller.Runtime,
	logger *zap.Logger,
	doc talosconfig.UnattendedInstallConfig,
) error {
	if ctrl.PostInstallFunc != nil {
		if err := ctrl.PostInstallFunc(ctx); err != nil {
			return ctrl.postInstallRetry(ctx, r, doc, fmt.Errorf("failed to finish the install: %w", err))
		}
	}

	logger.Info("install successful")

	if ctrl.shouldReboot(doc) {
		logger.Info("requesting reboot after successful install")

		if err := safe.WriterModify(ctx, r, runtime.NewRebootRequest(), func(_ *runtime.RebootRequest) error {
			return nil
		}); err != nil {
			// the install is not marked done, so the whole post-install step is retried, including the reboot request
			return ctrl.postInstallRetry(ctx, r, doc, fmt.Errorf("failed to create reboot request: %w", err))
		}
	} else {
		logger.Info("not rebooting after successful install (reboot disabled)")
	}

	ctrl.installDone = true

	return ctrl.setStatus(ctx, r, doc, ctrl.installedPhase(doc), nil)
}

// postInstallRetry records a post-install failure in the status and returns it, so that the step is retried.
//
// The phase stays `installing`, as the failure is not final: `failed` is reserved for the installer failures
// which are not retried until the reboot, so it shouldn't be reported for a node which might still complete.
func (ctrl *UnattendedInstallController) postInstallRetry(
	ctx context.Context,
	r controller.Runtime,
	doc talosconfig.UnattendedInstallConfig,
	err error,
) error {
	if statErr := ctrl.setStatus(ctx, r, doc, runtime.UnattendedInstallPhaseInstalling, err); statErr != nil {
		err = errors.Join(err, fmt.Errorf("failed to flush install status: %w", statErr))
	}

	return err
}

// installedPhase returns the phase to report once the install is complete for this boot.
//
// If the node is going to reboot after the install, the phase stays `waiting-for-reboot` until the
// reboot actually happens: reporting `installed` would open up the APIs gated on this phase (e.g.
// bootstrap) in the window before the reboot, and any such action would be lost on reboot.
func (ctrl *UnattendedInstallController) installedPhase(doc talosconfig.UnattendedInstallConfig) runtime.UnattendedInstallPhase {
	if ctrl.installDone && ctrl.shouldReboot(doc) {
		return runtime.UnattendedInstallPhaseWaitingForReboot
	}

	return runtime.UnattendedInstallPhaseInstalled
}

func (ctrl *UnattendedInstallController) getInstallerFromBootEntry(ctx context.Context, r controller.Runtime) (string, error) {
	schematic, err := safe.ReaderGetByID[*runtime.ImageFactorySchematic](ctx, r, runtime.ImageFactorySchematicID)
	if err != nil {
		return "", fmt.Errorf("failed to get image factory schematic: %w", err)
	}

	apiURL, err := url.Parse(schematic.TypedSpec().APIURL)
	if err != nil {
		return "", fmt.Errorf("failed to parse image factory API URL: %w", err)
	}

	return images.NewInstallerImage(
		apiURL.Host,
		strings.ToLower(ctrl.PlatformFunc()),
		schematic.TypedSpec().SchematicID,
		"", // automatic fallback to current version if not specified
		images.NoSecureBoot,
	), nil
}

func (ctrl *UnattendedInstallController) setStatus(
	ctx context.Context,
	r controller.Runtime,
	doc talosconfig.UnattendedInstallConfig,
	phase runtime.UnattendedInstallPhase,
	statusErr error,
) error {
	return safe.WriterModify(ctx, r, runtime.NewUnattendedInstallStatus(), func(status *runtime.UnattendedInstallStatus) error {
		status.TypedSpec().Image = doc.InstallerImage()
		status.TypedSpec().Phase = phase

		if statusErr != nil {
			status.TypedSpec().Error = statusErr.Error()
		} else {
			status.TypedSpec().Error = ""
		}

		return nil
	})
}

// shouldReboot determines whether the node should reboot after a successful install.
//
// The reboot behavior is controlled by the UnattendedInstallConfig.RebootAfterInstall():
//   - nil (not set): reboot only if an explicit installer image was provided
//   - true: always reboot
//   - false: never reboot
func (ctrl *UnattendedInstallController) shouldReboot(doc talosconfig.UnattendedInstallConfig) bool {
	switch reboot := doc.RebootAfterInstall(); reboot {
	case nil:
		return doc.InstallerImage() != ""
	default:
		return *reboot
	}
}
