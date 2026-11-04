// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8s_test

import (
	"net/netip"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	k8sctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/k8s"
	v1alpha1runtime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

type KubeletSpecCPUSuite struct {
	ctest.DefaultSuite

	logs *observer.ObservedLogs
}

func TestKubeletSpecCPUSuite(t *testing.T) {
	t.Parallel()

	logsCore, logs := observer.New(zapcore.WarnLevel)

	s := &KubeletSpecCPUSuite{logs: logs}

	s.DefaultSuite = ctest.DefaultSuite{
		Timeout: 10 * time.Second,
		Logger:  zap.New(logsCore),
		AfterSetup: func(ds *ctest.DefaultSuite) {
			logs.TakeAll()

			ds.Require().NoError(ds.Runtime().RegisterController(&k8sctrl.KubeletSpecController{
				V1Alpha1Mode: v1alpha1runtime.ModeMetal,
			}))
		},
	}

	suite.Run(t, s)
}

func (suite *KubeletSpecCPUSuite) createInputs(extraConfig map[string]any, extraArgs ...string) {
	cfg := k8s.NewKubeletConfig(k8s.NamespaceName, k8s.KubeletID)
	cfg.TypedSpec().Image = "kubelet:v1.38.0-alpha.1"
	cfg.TypedSpec().ClusterDNS = []string{"10.96.0.10"}
	cfg.TypedSpec().ClusterDomain = "cluster.local"
	cfg.TypedSpec().ExtraConfig = extraConfig
	cfg.TypedSpec().ExtraArgs = map[string]k8s.ArgValues{}

	for i := 0; i < len(extraArgs); i += 2 {
		cfg.TypedSpec().ExtraArgs[extraArgs[i]] = k8s.ArgValues{Values: []string{extraArgs[i+1]}}
	}

	suite.Create(cfg)

	nodeIP := k8s.NewNodeIP(k8s.NamespaceName, k8s.KubeletID)
	nodeIP.TypedSpec().Addresses = []netip.Addr{netip.MustParseAddr("172.20.0.2")}
	suite.Create(nodeIP)

	nodename := k8s.NewNodename(k8s.NamespaceName, k8s.NodenameID)
	nodename.TypedSpec().Nodename = "example.com"
	suite.Create(nodename)

	machineType := config.NewMachineType()
	machineType.SetMachineType(machine.TypeWorker)
	suite.Create(machineType)
}

func (suite *KubeletSpecCPUSuite) assertCPUManager(policy, reserved any) {
	ctest.AssertResource(suite, k8s.KubeletID, func(r *k8s.KubeletSpec, asrt *assert.Assertions) {
		asrt.Equal(policy, r.TypedSpec().Config["cpuManagerPolicy"])
		asrt.Equal(reserved, r.TypedSpec().Config["reservedSystemCPUs"])
	})
}

func (suite *KubeletSpecCPUSuite) assertHeld() {
	ctx, st := suite.Ctx(), suite.State()

	suite.Require().Never(func() bool {
		_, err := safe.StateGetByID[*k8s.KubeletSpec](ctx, st, k8s.KubeletID)

		return err == nil
	}, 200*time.Millisecond, 10*time.Millisecond)
}

// assertOverridden checks the policy of the boot overrides a conflicting setting with a warning, without failing the controller.
func (suite *KubeletSpecCPUSuite) assertOverridden() {
	suite.assertCPUManager("static", "0-1")
	suite.Assert().NotEmpty(suite.logs.FilterMessage("kubelet configuration conflicts with the CPU partition policy of the boot, overriding it until reboot").All())
	suite.Assert().Empty(suite.logs.FilterMessage("controller failed").All())
}

func (suite *KubeletSpecCPUSuite) TestWaitsForStatus() {
	suite.createInputs(nil)
	suite.assertHeld()

	ctest.SetCPUPartition(suite, runtime.CPUPartitionStatusSpec{Error: "failed"})
	suite.assertHeld()

	suite.Require().Eventually(func() bool {
		for _, entry := range suite.logs.FilterMessage("waiting for the CPU partition policy of the boot").All() {
			if entry.ContextMap()["error"] == "failed" {
				return true
			}
		}

		return false
	}, 5*time.Second, 10*time.Millisecond, "the failure of the boot policy is reported")

	// Other inputs keep changing until reboot; the failure is logged once.
	ctest.UpdateWithConflicts(suite, k8s.NewNodeIP(k8s.NamespaceName, k8s.KubeletID), func(nodeIP *k8s.NodeIP) error {
		nodeIP.TypedSpec().Addresses = []netip.Addr{netip.MustParseAddr("172.20.0.3")}

		return nil
	})
	suite.assertHeld()
	suite.Assert().Len(suite.logs.FilterMessage("waiting for the CPU partition policy of the boot").All(), 1)
}

func (suite *KubeletSpecCPUSuite) TestStaticPolicyWhenKubepodsBounded() {
	suite.createInputs(nil)
	ctest.SetCPUPartition(suite, runtime.CPUPartitionStatusSpec{Ready: true, KubeletReservedCPUs: "0-1"})

	suite.assertCPUManager("static", "0-1")
}

func (suite *KubeletSpecCPUSuite) TestUnchangedWithoutKubepodsBound() {
	suite.createInputs(map[string]any{"cpuManagerPolicy": "none", "reservedSystemCPUs": "0"})
	ctest.SetCPUPartition(suite, runtime.CPUPartitionStatusSpec{Ready: true})

	suite.assertCPUManager("none", "0")
}

func (suite *KubeletSpecCPUSuite) TestUserReservationConflict() {
	suite.createInputs(map[string]any{
		"reservedSystemCPUs":     "0",
		"systemReservedCgroup":   "/system",
		"enforceNodeAllocatable": []any{"pods", "system-reserved-compressible"},
	})
	ctest.SetCPUPartition(suite, runtime.CPUPartitionStatusSpec{Ready: true, KubeletReservedCPUs: "0-1"})

	suite.assertOverridden()
	ctest.AssertResource(suite, k8s.KubeletID, func(r *k8s.KubeletSpec, asrt *assert.Assertions) {
		asrt.NotContains(r.TypedSpec().Config, "systemReservedCgroup")
		asrt.Equal([]any{"pods"}, r.TypedSpec().Config["enforceNodeAllocatable"])
	})
}

func (suite *KubeletSpecCPUSuite) TestUserCPUManagerPolicyConflict() {
	suite.createInputs(map[string]any{"cpuManagerPolicy": "none"}, "cpu_manager_policy", "none", "reserved-cpus", "0", "v", "2")
	ctest.SetCPUPartition(suite, runtime.CPUPartitionStatusSpec{Ready: true, KubeletReservedCPUs: "0-1"})

	suite.assertOverridden()
	ctest.AssertResource(suite, k8s.KubeletID, func(r *k8s.KubeletSpec, asrt *assert.Assertions) {
		asrt.Contains(r.TypedSpec().Args, "--v=2", "other settings still apply")
		asrt.NotContains(r.TypedSpec().Args, "--cpu_manager_policy=none")
		asrt.NotContains(r.TypedSpec().Args, "--reserved-cpus=0")
	})
}

// A reserved cgroup enforcement flag overrides the configuration file, so it is filtered too.
func (suite *KubeletSpecCPUSuite) TestUserEnforceNodeAllocatableFlag() {
	suite.createInputs(nil, "system-reserved-cgroup", "/system", "enforce-node-allocatable", "pods,system-reserved", "enforce_node_allocatable", "kube-reserved-compressible")
	ctest.SetCPUPartition(suite, runtime.CPUPartitionStatusSpec{Ready: true, KubeletReservedCPUs: "0-1"})

	suite.assertCPUManager("static", "0-1")
	ctest.AssertResource(suite, k8s.KubeletID, func(r *k8s.KubeletSpec, asrt *assert.Assertions) {
		asrt.Contains(r.TypedSpec().Args, "--enforce-node-allocatable=pods")
		asrt.NotContains(r.TypedSpec().Args, "--system-reserved-cgroup=/system")

		for _, arg := range r.TypedSpec().Args {
			asrt.NotContains(arg, "enforce_node_allocatable", "a flag left with no enforcement is dropped")
		}
	})
}
