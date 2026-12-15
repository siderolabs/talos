// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hardware_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	hardwarectrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/hardware"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

const testPCIID = "0000:01:00.0"

type PCIDriverRebindSuite struct {
	ctest.DefaultSuite

	root        string
	mu          sync.Mutex
	failProbe   bool
	noBind      bool
	bindGate    chan struct{}
	releaseGate chan struct{}
}

func TestPCIDriverRebindSuite(t *testing.T) {
	suite.Run(t, new(PCIDriverRebindSuite))
}

func (s *PCIDriverRebindSuite) SetupTest() {
	s.DefaultSuite.SetupTest()
	s.root = s.T().TempDir()
	s.failProbe = false
	s.noBind = false
	s.bindGate = nil
	s.releaseGate = nil

	device := filepath.Join(s.root, "bus/pci/devices", testPCIID)
	s.Require().NoError(os.MkdirAll(device, 0o755))
	s.Require().NoError(os.WriteFile(filepath.Join(device, "driver_override"), nil, 0o600))
	s.Require().NoError(os.WriteFile(filepath.Join(s.root, "bus/pci/drivers_probe"), nil, 0o600))

	controller := &hardwarectrl.PCIDriverRebindController{
		SysfsRoot: s.root,
		WriteFile: s.writeSysfs,
	}
	s.Require().NoError(s.Runtime().RegisterController(controller))

	devices := runtime.NewDevicesStatus(runtime.NamespaceName, runtime.DevicesID)
	devices.TypedSpec().Ready = true
	s.Create(devices)
}

func (s *PCIDriverRebindSuite) writeSysfs(path string, value []byte, mode os.FileMode) error {
	if strings.HasSuffix(path, "/driver_override") {
		s.mu.Lock()

		gate := s.bindGate
		if string(value) == "\n" {
			gate = s.releaseGate
		}
		s.mu.Unlock()

		if gate != nil {
			select {
			case <-gate:
			case <-s.Ctx().Done():
				return s.Ctx().Err()
			}
		}
	}

	if strings.HasSuffix(path, "/drivers_probe") {
		return s.probe(path, value)
	}

	return os.WriteFile(path, value, mode)
}

func (s *PCIDriverRebindSuite) probe(path string, value []byte) error {
	s.mu.Lock()
	fail := s.failProbe
	noBind := s.noBind
	s.mu.Unlock()

	if fail {
		return errors.New("probe failed")
	}

	device := filepath.Join(s.root, "bus/pci/devices", string(value))

	override, err := os.ReadFile(filepath.Join(device, "driver_override"))
	if err != nil {
		return err
	}

	driver := filepath.Join(device, "driver")
	if err := os.Remove(driver); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if string(override) != "\n" && !noBind {
		return os.Symlink(filepath.Join(s.root, "bus/pci/drivers", string(override)), driver)
	}

	return os.WriteFile(path, value, 0o200)
}

func (s *PCIDriverRebindSuite) config() *hardware.PCIDriverRebindConfig {
	config := hardware.NewPCIDriverRebindConfig(testPCIID)
	config.TypedSpec().PCIID = testPCIID
	config.TypedSpec().TargetDriver = "target-driver"

	return config
}

func (s *PCIDriverRebindSuite) assertPhase(phase hardware.PCIDriverRebindPhase) {
	rtestutils.AssertResource(s.Ctx(), s.T(), s.State(), testPCIID, func(status *hardware.PCIDriverRebindStatus, asrt *assert.Assertions) {
		asrt.Equal(phase, status.TypedSpec().Phase)
	})
}

func (s *PCIDriverRebindSuite) TestBindAndReleaseReportTransitions() {
	bindGate := make(chan struct{})
	releaseGate := make(chan struct{})

	s.mu.Lock()
	s.bindGate = bindGate
	s.releaseGate = releaseGate
	s.mu.Unlock()
	s.T().Cleanup(func() {
		select {
		case <-bindGate:
		default:
			close(bindGate)
		}

		select {
		case <-releaseGate:
		default:
			close(releaseGate)
		}
	})

	config := s.config()
	s.Create(config)
	s.assertPhase(hardware.PCIDriverRebindPhaseMoving)
	close(bindGate)
	s.mu.Lock()
	s.bindGate = nil
	s.mu.Unlock()
	s.assertPhase(hardware.PCIDriverRebindPhaseBound)

	s.Destroy(config)
	s.assertPhase(hardware.PCIDriverRebindPhaseReleasing)
	close(releaseGate)
	s.mu.Lock()
	s.releaseGate = nil
	s.mu.Unlock()
	rtestutils.AssertNoResource[*hardware.PCIDriverRebindStatus](s.Ctx(), s.T(), s.State(), testPCIID)
}

func (s *PCIDriverRebindSuite) TestProbeFailureAndUnverifiedBindingNeverReportBound() {
	s.mu.Lock()
	s.failProbe = true
	s.mu.Unlock()

	s.Create(s.config())
	s.assertPhase(hardware.PCIDriverRebindPhaseFailed)
}

func (s *PCIDriverRebindSuite) TestMissingTargetBindingNeverReportsBound() {
	s.mu.Lock()
	s.noBind = true
	s.mu.Unlock()

	// A successful probe need not result in a driver attaching: the kernel may have no matching module.
	s.Create(s.config())
	s.assertPhase(hardware.PCIDriverRebindPhaseFailed)
}

func (s *PCIDriverRebindSuite) TestReleaseFailureRemainsObservable() {
	config := s.config()
	s.Create(config)
	s.assertPhase(hardware.PCIDriverRebindPhaseBound)

	s.mu.Lock()
	s.failProbe = true
	s.mu.Unlock()
	s.Destroy(config)
	s.assertPhase(hardware.PCIDriverRebindPhaseFailed)
}

func (s *PCIDriverRebindSuite) TestAlreadyBoundDeviceIsLeftAlone() {
	config := s.config()
	device := filepath.Join(s.root, "bus/pci/devices", testPCIID)
	s.Require().NoError(os.Symlink(filepath.Join(s.root, "bus/pci/drivers", config.TypedSpec().TargetDriver), filepath.Join(device, "driver")))

	s.Create(config)
	s.assertPhase(hardware.PCIDriverRebindPhaseBound)
	s.Destroy(config)
	rtestutils.AssertNoResource[*hardware.PCIDriverRebindStatus](s.Ctx(), s.T(), s.State(), testPCIID)

	override, err := os.ReadFile(filepath.Join(device, "driver_override"))
	s.Require().NoError(err)
	s.Empty(override)

	_, err = os.Readlink(filepath.Join(device, "driver"))
	s.Require().NoError(err)
}

func (s *PCIDriverRebindSuite) TestPendingIsZeroValue() {
	status := hardware.NewPCIDriverRebindStatus(testPCIID)
	s.Equal(hardware.PCIDriverRebindPhasePending, status.TypedSpec().Phase)
}
