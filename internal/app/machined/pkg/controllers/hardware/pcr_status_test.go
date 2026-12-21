// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hardware_test

import (
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest"
	"go.uber.org/zap/zaptest/observer"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/hardware"
	runtimetalos "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/secureboot"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	hardwareres "github.com/siderolabs/talos/pkg/machinery/resources/hardware"
)

// pcrExtension is a single record of a PCR extension performed by the controller.
type pcrExtension struct {
	pcr  int
	data string
}

var (
	enterMachined = pcrExtension{pcr: constants.UKIPCR, data: string(secureboot.EnterMachined)}
	startTheWorld = pcrExtension{pcr: constants.UKIPCR, data: string(secureboot.StartTheWorld)}
)

// mockPCRExtender records the PCR extensions instead of talking to the TPM.
type mockPCRExtender struct {
	mu         sync.Mutex
	extensions []pcrExtension
}

func (m *mockPCRExtender) Extend(pcr int, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.extensions = append(m.extensions, pcrExtension{pcr: pcr, data: string(data)})

	return nil
}

func (m *mockPCRExtender) Extensions() []pcrExtension {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.extensions)
}

type PCRStatusSuite struct {
	ctest.DefaultSuite

	extender *mockPCRExtender
	warnings *observer.ObservedLogs
}

func TestPCRStatusSuite(t *testing.T) {
	suite.Run(t, &PCRStatusSuite{
		DefaultSuite: ctest.DefaultSuite{
			Timeout: 30 * time.Second,
		},
	})
}

// SetupTest captures warnings logged by the controller.
func (suite *PCRStatusSuite) SetupTest() {
	core, warnings := observer.New(zapcore.WarnLevel)

	suite.warnings = warnings
	suite.Logger = zap.New(zapcore.NewTee(zaptest.NewLogger(suite.T()).Core(), core))

	suite.DefaultSuite.SetupTest()
}

// startController registers the controller with a fresh mock extender.
func (suite *PCRStatusSuite) startController(mode runtimetalos.Mode) {
	suite.startControllerWithWarningInterval(mode, 0)
}

func (suite *PCRStatusSuite) startControllerWithWarningInterval(mode runtimetalos.Mode, warningInterval time.Duration) {
	suite.extender = &mockPCRExtender{}

	suite.Require().NoError(suite.Runtime().RegisterController(&hardware.PCRStatusController{
		V1Alpha1Mode:        mode,
		TPMExtender:         suite.extender.Extend,
		LockWarningInterval: warningInterval,
	}))
}

func (suite *PCRStatusSuite) createVolumeStatus(id string, volumeType block.VolumeType, phase block.VolumePhase) {
	volumeStatus := block.NewVolumeStatus(block.NamespaceName, id)
	volumeStatus.TypedSpec().Type = volumeType
	volumeStatus.TypedSpec().Phase = phase

	suite.Create(volumeStatus)
}

func (suite *PCRStatusSuite) markVolumeReady(id string) {
	suite.updateVolumeStatus(id, block.VolumePhaseReady, "")
}

func (suite *PCRStatusSuite) updateVolumeStatus(id string, phase block.VolumePhase, errorMessage string) {
	volumeStatus, err := ctest.Get[*block.VolumeStatus](
		suite,
		block.NewVolumeStatus(block.NamespaceName, id).Metadata(),
	)
	suite.Require().NoError(err)

	volumeStatus.TypedSpec().Phase = phase
	volumeStatus.TypedSpec().ErrorMessage = errorMessage

	suite.Update(volumeStatus)
}

// createVolumeConfig creates a volume config, encrypted with the keys of the given types (if any).
func (suite *PCRStatusSuite) createVolumeConfig(id string, volumeType block.VolumeType, keyTypes ...block.EncryptionKeyType) {
	volumeConfig := block.NewVolumeConfig(block.NamespaceName, id)
	volumeConfig.TypedSpec().Type = volumeType

	if len(keyTypes) > 0 {
		volumeConfig.TypedSpec().Encryption.Provider = block.EncryptionProviderLUKS2

		for slot, keyType := range keyTypes {
			volumeConfig.TypedSpec().Encryption.Keys = append(volumeConfig.TypedSpec().Encryption.Keys, block.EncryptionKey{
				Slot: slot,
				Type: keyType,
			})
		}
	}

	suite.Create(volumeConfig)
}

// assertExtended asserts that eventually exactly the expected extensions were performed.
func (suite *PCRStatusSuite) assertExtended(expected ...pcrExtension) {
	suite.T().Helper()

	// the assert helpers below run the condition in a separate goroutine which might outlive the test,
	// so capture the extender instead of accessing the suite field from it
	extender := suite.extender

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		assert.Equal(collect, expected, extender.Extensions())
	}, 10*time.Second, 10*time.Millisecond)
}

// assertNotExtended asserts that the set of extensions performed stays as expected.
func (suite *PCRStatusSuite) assertNotExtended(expected ...pcrExtension) {
	suite.T().Helper()

	extender := suite.extender

	suite.Assert().Never(func() bool {
		return !slices.Equal(expected, extender.Extensions())
	}, time.Second, 20*time.Millisecond)
}

// assertPCRStatusExists asserts that the PCR is not locked: PCRStatus exists, and PCRLockStatus doesn't.
func (suite *PCRStatusSuite) assertPCRStatusExists() {
	suite.T().Helper()

	ctest.AssertResource(suite, strconv.Itoa(constants.UKIPCR), func(*hardwareres.PCRStatus, *assert.Assertions) {})
	ctest.AssertNoResource[*hardwareres.PCRLockStatus](suite, strconv.Itoa(constants.UKIPCR))
}

func (suite *PCRStatusSuite) assertPCRStatusDestroyed() {
	suite.T().Helper()

	ctest.AssertNoResource[*hardwareres.PCRStatus](suite, strconv.Itoa(constants.UKIPCR))
}

// assertLocked asserts that the PCR got locked: PCRStatus is destroyed, and PCRLockStatus is created.
func (suite *PCRStatusSuite) assertLocked() {
	suite.T().Helper()

	suite.assertExtended(enterMachined, startTheWorld)
	suite.assertPCRStatusDestroyed()
	ctest.AssertResource(suite, strconv.Itoa(constants.UKIPCR), func(*hardwareres.PCRLockStatus, *assert.Assertions) {})
}

// bringUpRequiredVolumes creates STATE & EPHEMERAL volume statuses in the ready phase.
func (suite *PCRStatusSuite) bringUpRequiredVolumes() {
	suite.createVolumeStatus(constants.StatePartitionLabel, block.VolumeTypePartition, block.VolumePhaseReady)
	suite.createVolumeStatus(constants.EphemeralPartitionLabel, block.VolumeTypePartition, block.VolumePhaseReady)
}

// TestContainerMode verifies that the controller does nothing in a container.
func (suite *PCRStatusSuite) TestContainerMode() {
	suite.startController(runtimetalos.ModeContainer)

	suite.bringUpRequiredVolumes()

	suite.assertNotExtended()
	suite.assertPCRStatusDestroyed()
	ctest.AssertNoResource[*hardwareres.PCRLockStatus](suite, strconv.Itoa(constants.UKIPCR))
}

// TestInitialExtension verifies the initial PCR extension which unlocks disk encryption operations.
func (suite *PCRStatusSuite) TestInitialExtension() {
	suite.startController(runtimetalos.ModeMetal)

	suite.assertExtended(enterMachined)
	suite.assertPCRStatusExists()

	// no volumes are ready yet, so the PCR should not be locked
	suite.assertNotExtended(enterMachined)
}

// TestWaitForRequiredVolumes verifies that both STATE and EPHEMERAL should be ready before locking the PCR.
func (suite *PCRStatusSuite) TestWaitForRequiredVolumes() {
	suite.startController(runtimetalos.ModeMetal)

	suite.assertExtended(enterMachined)

	// only STATE is ready, EPHEMERAL is not even discovered yet
	suite.createVolumeStatus(constants.StatePartitionLabel, block.VolumeTypePartition, block.VolumePhaseReady)

	suite.assertNotExtended(enterMachined)
	suite.assertPCRStatusExists()

	// EPHEMERAL shows up, but is still being provisioned
	suite.createVolumeStatus(constants.EphemeralPartitionLabel, block.VolumeTypePartition, block.VolumePhaseProvisioned)

	suite.assertNotExtended(enterMachined)
	suite.assertPCRStatusExists()

	suite.markVolumeReady(constants.EphemeralPartitionLabel)

	suite.assertLocked()
}

// TestWaitForKeySync verifies that a required volume blocks the PCR extension until its key slots are synced.
func (suite *PCRStatusSuite) TestWaitForKeySync() {
	suite.startControllerWithWarningInterval(runtimetalos.ModeMetal, 100*time.Millisecond)

	suite.assertExtended(enterMachined)

	volumeStatus := block.NewVolumeStatus(block.NamespaceName, constants.StatePartitionLabel)
	volumeStatus.TypedSpec().Type = block.VolumeTypePartition
	volumeStatus.TypedSpec().Phase = block.VolumePhaseReady
	volumeStatus.TypedSpec().EncryptionKeySyncPending = true
	suite.Create(volumeStatus)

	suite.createVolumeStatus(constants.EphemeralPartitionLabel, block.VolumeTypePartition, block.VolumePhaseReady)

	warnings := suite.warnings

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		entries := warnings.FilterMessageSnippet("TPM is not locked yet").AllUntimed()

		if !assert.NotEmpty(collect, entries) {
			return
		}

		assert.Equal(collect,
			[]any{`volume "STATE" (ready, key slots not synced yet)`},
			entries[len(entries)-1].ContextMap()["waiting_for"],
		)
	}, 10*time.Second, 10*time.Millisecond)

	suite.assertNotExtended(enterMachined)
	suite.assertPCRStatusExists()

	volumeStatus.TypedSpec().EncryptionKeySyncPending = false
	suite.Update(volumeStatus)

	suite.assertLocked()
}

// TestWaitForPendingVolumeStatus verifies that any pending TPM-encrypted volume blocks the PCR extension.
func (suite *PCRStatusSuite) TestWaitForPendingVolumeStatus() {
	suite.startController(runtimetalos.ModeMetal)

	suite.assertExtended(enterMachined)

	// create the pending volume first, so that the PCR doesn't get locked before it shows up
	suite.createVolumeConfig("USERDATA", block.VolumeTypePartition, block.EncryptionKeyStatic, block.EncryptionKeyTPM)
	suite.createVolumeStatus("USERDATA", block.VolumeTypePartition, block.VolumePhaseWaiting)
	suite.bringUpRequiredVolumes()

	suite.assertNotExtended(enterMachined)
	suite.assertPCRStatusExists()

	suite.markVolumeReady("USERDATA")

	suite.assertLocked()
}

// TestWaitForPendingVolumeConfig verifies that a TPM-encrypted volume config without a matching status blocks the PCR extension.
func (suite *PCRStatusSuite) TestWaitForPendingVolumeConfig() {
	suite.startController(runtimetalos.ModeMetal)

	suite.assertExtended(enterMachined)

	// create the pending volume first, so that the PCR doesn't get locked before it shows up
	suite.createVolumeConfig("USERDATA", block.VolumeTypeDisk, block.EncryptionKeyTPM)
	suite.bringUpRequiredVolumes()

	suite.assertNotExtended(enterMachined)
	suite.assertPCRStatusExists()

	// the volume status shows up, and the volume gets provisioned
	suite.createVolumeStatus("USERDATA", block.VolumeTypeDisk, block.VolumePhaseProvisioned)

	suite.assertNotExtended(enterMachined)

	suite.markVolumeReady("USERDATA")

	suite.assertLocked()
}

// TestIgnoredVolumes verifies that volumes which don't use TPM (and missing/closed ones) don't block the PCR extension.
func (suite *PCRStatusSuite) TestIgnoredVolumes() {
	suite.startController(runtimetalos.ModeMetal)

	suite.assertExtended(enterMachined)

	// not encryptable, so pending phases don't matter
	suite.createVolumeStatus("run", block.VolumeTypeTmpfs, block.VolumePhaseWaiting)
	suite.createVolumeStatus("/var/lib/foo", block.VolumeTypeDirectory, block.VolumePhaseFailed)
	suite.createVolumeConfig("etc-hosts", block.VolumeTypeSymlink)
	suite.createVolumeConfig("overlay-etc", block.VolumeTypeOverlay)

	// encryptable, but not encrypted, so it doesn't need the TPM
	suite.createVolumeConfig("u-plain", block.VolumeTypePartition)
	suite.createVolumeStatus("u-plain", block.VolumeTypePartition, block.VolumePhaseFailed)

	// encrypted, but with keys which don't need the TPM
	suite.createVolumeConfig("u-static", block.VolumeTypePartition, block.EncryptionKeyStatic)
	suite.createVolumeStatus("u-static", block.VolumeTypePartition, block.VolumePhaseWaiting)
	suite.createVolumeConfig("u-kms", block.VolumeTypeDisk, block.EncryptionKeyKMS, block.EncryptionKeyNodeID)

	// a volume status without a volume config
	suite.createVolumeStatus("u-orphan", block.VolumeTypePartition, block.VolumePhaseProvisioned)

	// TPM-encrypted, but not going to be provisioned
	suite.createVolumeConfig("IMAGECACHE", block.VolumeTypePartition, block.EncryptionKeyTPM)
	suite.createVolumeStatus("IMAGECACHE", block.VolumeTypePartition, block.VolumePhaseMissing)
	suite.createVolumeConfig("OLD", block.VolumeTypePartition, block.EncryptionKeyTPM)
	suite.createVolumeStatus("OLD", block.VolumeTypePartition, block.VolumePhaseClosed)

	// bring up the required volumes last, so that all the volumes above are taken into account
	suite.bringUpRequiredVolumes()

	suite.assertLocked()
}

// TestFinalizerBlocksExtension verifies that a locked PCRStatus (finalizer set) prevents the PCR extension.
func (suite *PCRStatusSuite) TestFinalizerBlocksExtension() {
	suite.startController(runtimetalos.ModeMetal)

	suite.assertExtended(enterMachined)
	suite.assertPCRStatusExists()

	pcrStatusMD := hardwareres.NewPCCRStatus(constants.UKIPCR).Metadata()

	suite.AddFinalizer(pcrStatusMD, "test")

	suite.bringUpRequiredVolumes()

	// the PCR is in use, so it can't be extended yet
	suite.assertNotExtended(enterMachined)
	ctest.AssertResource(suite, pcrStatusMD.ID(), func(r *hardwareres.PCRStatus, asrt *assert.Assertions) {
		asrt.Equal(resource.PhaseTearingDown, r.Metadata().Phase())
	})

	// removing the finalizer should wake up the controller on its own (destroy ready input)
	suite.RemoveFinalizer(pcrStatusMD, "test")

	suite.assertLocked()
}

// TestLockWarning verifies that a warning is logged periodically while the PCR is not locked.
func (suite *PCRStatusSuite) TestLockWarning() {
	suite.startControllerWithWarningInterval(runtimetalos.ModeMetal, 100*time.Millisecond)

	suite.assertExtended(enterMachined)

	// create the pending volume first, so that the PCR doesn't get locked before it shows up
	suite.createVolumeConfig("u-data", block.VolumeTypePartition, block.EncryptionKeyTPM)
	suite.createVolumeStatus("u-data", block.VolumeTypePartition, block.VolumePhaseLocated)
	suite.updateVolumeStatus("u-data", block.VolumePhaseFailed, "no disks matched selector for volume")
	suite.bringUpRequiredVolumes()

	warnings := suite.warnings

	// the warning should be repeated, and it should explain what the PCR extension is waiting for
	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		entries := warnings.FilterMessageSnippet("TPM is not locked yet").AllUntimed()

		if !assert.GreaterOrEqual(collect, len(entries), 2) {
			return
		}

		assert.Equal(collect,
			[]any{`volume "u-data" (failed: no disks matched selector for volume)`},
			entries[len(entries)-1].ContextMap()["waiting_for"],
		)
	}, 10*time.Second, 10*time.Millisecond)

	suite.assertNotExtended(enterMachined)

	suite.markVolumeReady("u-data")

	suite.assertLocked()

	// once the PCR is locked, the warnings should stop
	numWarnings := warnings.Len()

	suite.Assert().Never(func() bool {
		return warnings.Len() != numWarnings
	}, time.Second, 20*time.Millisecond)
}

// TestNoLockWarning verifies that no warning is logged when the PCR gets locked in time.
func (suite *PCRStatusSuite) TestNoLockWarning() {
	suite.startController(runtimetalos.ModeMetal)

	suite.assertExtended(enterMachined)

	suite.bringUpRequiredVolumes()

	suite.assertExtended(enterMachined, startTheWorld)
	suite.Assert().Zero(suite.warnings.Len())
}
