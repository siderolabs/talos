// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hardware

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"go.uber.org/zap"

	runtimectrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime"
	v1alpha1runtime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
)

const (
	targetDeviceSYSFSPath = "/sys/bus/pci/devices/%s"
	driverOverridePath    = targetDeviceSYSFSPath + "/driver_override"
	driverUnbindPath      = targetDeviceSYSFSPath + "/driver/unbind"
	driverPath            = targetDeviceSYSFSPath + "/driver"
	driverProbePath       = "/sys/bus/pci/drivers_probe"
)

// PCIDriverRebindController binds PCI devices to a specific driver and unbinds them from the host driver.
type PCIDriverRebindController struct {
	V1Alpha1Mode v1alpha1runtime.Mode

	boundDevices map[string]struct{}
	SysfsRoot    string
	WriteFile    func(string, []byte, os.FileMode) error
}

// Name implements controller.Controller interface.
func (c *PCIDriverRebindController) Name() string {
	return "hardware.PCIDriverRebindController"
}

// Inputs implements controller.Controller interface.
func (c *PCIDriverRebindController) Inputs() []controller.Input {
	return nil
}

// Outputs implements controller.Controller interface.
func (c *PCIDriverRebindController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: hardware.PCIDriverRebindStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo
func (c *PCIDriverRebindController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) (err error) {
	// Skip PCI rebind handling if running in a container or agent mode.
	if c.V1Alpha1Mode.InContainer() || c.V1Alpha1Mode.IsAgent() {
		return nil
	}

	if c.boundDevices == nil {
		c.boundDevices = map[string]struct{}{}
	}

	// wait for udevd to be healthy, this is to ensure that host drivers if any are loaded.
	if err := runtimectrl.WaitForDevicesReady(ctx, r,
		[]controller.Input{
			{
				Namespace: hardware.NamespaceName,
				Type:      hardware.PCIDriverRebindConfigType,
				Kind:      controller.InputWeak,
			},
		}); err != nil {
		return fmt.Errorf("error waiting for devices to be ready: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		pciDriverRebindConfigs, err := safe.ReaderListAll[*hardware.PCIDriverRebindConfig](ctx, r)
		if err != nil {
			return fmt.Errorf("error listing all PCI rebind configs: %w", err)
		}

		r.StartTrackingOutputs()

		touchedIDs := map[string]struct{}{}

		for cfg := range pciDriverRebindConfigs.All() {
			pciID, targetDriver := cfg.TypedSpec().PCIID, cfg.TypedSpec().TargetDriver
			if err := c.bindDevice(ctx, r, logger, pciID, targetDriver); err != nil {
				return err
			}

			touchedIDs[pciID] = struct{}{}
		}

		// cleanup any PCI devices that were not touched in the current run.
		for pciID := range c.boundDevices {
			if _, ok := touchedIDs[pciID]; !ok {
				if err := c.updateStatus(ctx, r, pciID, "", hardware.PCIDriverRebindPhaseReleasing); err != nil {
					return err
				}

				// writing a newline to driver_override file will set the device to default driver based on pci device id.
				if err := c.handlePCIDriverReBind(pciID, "\n"); err != nil {
					return errors.Join(err, c.updateStatus(ctx, r, pciID, "", hardware.PCIDriverRebindPhaseFailed))
				}

				delete(c.boundDevices, pciID)

				if err := r.Destroy(ctx, hardware.NewPCIDriverRebindStatus(pciID).Metadata()); err != nil {
					return fmt.Errorf("error removing released PCI rebind status: %w", err)
				}

				logger.Info("PCI device set to default", zap.String("id", pciID))
			}
		}

		if err := safe.CleanupOutputs[*hardware.PCIDriverRebindStatus](ctx, r); err != nil {
			return err
		}
	}
}

func (c *PCIDriverRebindController) bindDevice(ctx context.Context, r controller.Runtime, logger *zap.Logger, pciID, targetDriver string) error {
	currentDriver, err := c.checkDeviceBoundDriver(pciID)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, c.updateStatus(ctx, r, pciID, targetDriver, hardware.PCIDriverRebindPhaseFailed))
	}

	if err == nil && currentDriver == targetDriver {
		return c.updateStatus(ctx, r, pciID, targetDriver, hardware.PCIDriverRebindPhaseBound)
	}

	if err := c.updateStatus(ctx, r, pciID, targetDriver, hardware.PCIDriverRebindPhaseMoving); err != nil {
		return err
	}

	if err := c.handlePCIDriverReBind(pciID, targetDriver); err != nil {
		return errors.Join(err, c.updateStatus(ctx, r, pciID, targetDriver, hardware.PCIDriverRebindPhaseFailed))
	}

	c.boundDevices[pciID] = struct{}{}

	boundDriver, err := c.checkDeviceBoundDriver(pciID)
	if err != nil {
		return errors.Join(fmt.Errorf("error checking bound driver for device with id: %s, %w", pciID, err), c.updateStatus(ctx, r, pciID, targetDriver, hardware.PCIDriverRebindPhaseFailed))
	}

	phase := hardware.PCIDriverRebindPhaseBound
	if boundDriver != targetDriver {
		phase = hardware.PCIDriverRebindPhaseFailed

		logger.Info("PCI device did not bind to target driver, ensure target driver module is loaded", zap.String("id", pciID), zap.String("targetDriver", targetDriver))
	} else {
		logger.Info("PCI device bound to target driver", zap.String("id", pciID), zap.String("targetDriver", targetDriver))
	}

	return c.updateStatus(ctx, r, pciID, targetDriver, phase)
}

func (c *PCIDriverRebindController) updateStatus(ctx context.Context, r controller.Runtime, pciID, driver string, phase hardware.PCIDriverRebindPhase) error {
	if err := safe.WriterModify(ctx, r, hardware.NewPCIDriverRebindStatus(pciID), func(res *hardware.PCIDriverRebindStatus) error {
		res.TypedSpec().PCIID = pciID
		res.TypedSpec().TargetDriver = driver
		res.TypedSpec().Phase = phase

		return nil
	}); err != nil {
		return fmt.Errorf("error updating PCI rebind status: %w", err)
	}

	return nil
}

func (c *PCIDriverRebindController) path(pattern, pciID string) string {
	root := c.SysfsRoot
	if root == "" {
		root = "/sys"
	}

	path := pattern
	if strings.Contains(pattern, "%s") {
		path = fmt.Sprintf(pattern, pciID)
	}

	return filepath.Join(root, strings.TrimPrefix(path, "/sys/"))
}

// handlePCIDriverReBind binds PCI device to a target driver and unbinds it from the host driver.
func (c *PCIDriverRebindController) handlePCIDriverReBind(pciID, targetDriver string) error {
	write := c.WriteFile
	if write == nil {
		write = os.WriteFile
	}

	if err := write(c.path(driverOverridePath, pciID), []byte(targetDriver), 0o200); err != nil {
		return fmt.Errorf("error writing driver override for device with id: %s, target driver: %s, %w", pciID, targetDriver, err)
	}

	// A device may have no currently bound driver.
	if err := write(c.path(driverUnbindPath, pciID), []byte(pciID), 0o200); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("error unbinding device with id: %s, %w", pciID, err)
	}

	if err := write(c.path(driverProbePath, pciID), []byte(pciID), 0o200); err != nil {
		return fmt.Errorf("error probing driver for device with id: %s, %w", pciID, err)
	}

	return nil
}

// checkDeviceBoundDriver checks if the device is bound to a driver or not bound at all.
func (c *PCIDriverRebindController) checkDeviceBoundDriver(pciID string) (string, error) {
	path := c.path(driverPath, pciID)

	driver, err := os.Readlink(path)
	if err == nil {
		return filepath.Base(driver), nil
	}

	return "", fmt.Errorf("error reading path: %s, %w", path, err)
}
