// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8s_test

import (
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	k8sctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/k8s"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/config/types/v1alpha1"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/extensions"
	"github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

type NodeLabelsSuite struct {
	ctest.DefaultSuite
}

func TestNodeLabelsSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &NodeLabelsSuite{
		Timeout: 5 * time.Second,
		AfterSetup: func(s *ctest.DefaultSuite) {
			s.Require().NoError(s.Runtime().RegisterController(&k8sctrl.NodeLabelSpecController{}))
		},
	})
}

func (suite *NodeLabelsSuite) updateMachineConfig(machineType machine.Type, labels map[string]string) {
	cfg, err := safe.StateGetByID[*config.MachineConfig](suite.Ctx(), suite.State(), config.ActiveID)
	if err != nil && !state.IsNotFoundError(err) {
		suite.Require().NoError(err)
	}

	if cfg == nil {
		cfg = config.NewMachineConfig(container.NewV1Alpha1(&v1alpha1.Config{
			MachineConfig: &v1alpha1.MachineConfig{
				MachineType:       machineType.String(),
				MachineNodeLabels: labels, //nolint:staticcheck // testing deprecated field
			},
		}))

		suite.Require().NoError(suite.State().Create(suite.Ctx(), cfg))
	} else {
		cfg.Container().RawV1Alpha1().MachineConfig.MachineNodeLabels = labels //nolint:staticcheck // testing legacy config
		cfg.Container().RawV1Alpha1().MachineConfig.MachineType = machineType.String()
		suite.Require().NoError(suite.State().Update(suite.Ctx(), cfg))
	}
}

func (suite *NodeLabelsSuite) TestAddLabel() {
	// given
	expectedLabel := "expectedLabel"
	expectedValue := "expectedValue"

	// when
	suite.updateMachineConfig(machine.TypeWorker, map[string]string{
		expectedLabel: expectedValue,
	})

	// then
	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []string{expectedLabel},
		func(labelSpec *k8s.NodeLabelSpec, asrt *assert.Assertions) {
			asrt.Equal(expectedValue, labelSpec.TypedSpec().Value)
		})
	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelNodeRoleControlPlane)
}

func (suite *NodeLabelsSuite) TestChangeLabel() {
	// given
	expectedLabel := "someLabel"
	oldValue := "oldValue"
	expectedValue := "newValue"

	// when
	suite.updateMachineConfig(machine.TypeControlPlane, map[string]string{
		expectedLabel: oldValue,
	})

	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []string{expectedLabel},
		func(labelSpec *k8s.NodeLabelSpec, asrt *assert.Assertions) {
			asrt.Equal(oldValue, labelSpec.TypedSpec().Value)
		})

	suite.updateMachineConfig(machine.TypeControlPlane, map[string]string{
		expectedLabel: expectedValue,
	})

	// then
	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []string{expectedLabel},
		func(labelSpec *k8s.NodeLabelSpec, asrt *assert.Assertions) {
			asrt.Equal(expectedValue, labelSpec.TypedSpec().Value)
		})
	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []string{constants.LabelNodeRoleControlPlane},
		func(labelSpec *k8s.NodeLabelSpec, asrt *assert.Assertions) {
			asrt.Empty(labelSpec.TypedSpec().Value)
		})
}

func (suite *NodeLabelsSuite) TestDeleteLabel() {
	// given
	expectedLabel := "label"
	expectedValue := "labelValue"

	// when
	suite.updateMachineConfig(machine.TypeWorker, map[string]string{
		expectedLabel: expectedValue,
	})

	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []string{expectedLabel},
		func(labelSpec *k8s.NodeLabelSpec, asrt *assert.Assertions) {
			asrt.Equal(expectedValue, labelSpec.TypedSpec().Value)
		})

	suite.updateMachineConfig(machine.TypeWorker, map[string]string{})

	// then
	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), expectedLabel)
	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelNodeRoleControlPlane)
}

func (suite *NodeLabelsSuite) createTopology(region, zone string, label bool) *cluster.NodeTopology {
	topo := cluster.NewNodeTopology()
	*topo.TypedSpec() = cluster.NodeTopologySpec{Provider: "aws", Region: region, Zone: zone, LabelKubernetesNode: label}
	suite.Create(topo)

	return topo
}

func (suite *NodeLabelsSuite) assertLabel(key, value string) {
	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []string{key},
		func(labelSpec *k8s.NodeLabelSpec, asrt *assert.Assertions) {
			asrt.Equal(value, labelSpec.TypedSpec().Value)
		})
}

func (suite *NodeLabelsSuite) TestTopologyLabels() {
	suite.updateMachineConfig(machine.TypeWorker, nil)
	suite.createTopology("us-west-2", "us-west-2b", true)

	suite.assertLabel(constants.LabelTopologyRegion, "us-west-2")
	suite.assertLabel(constants.LabelTopologyZone, "us-west-2b")
}

func (suite *NodeLabelsSuite) TestTopologyLabelsOptIn() {
	// topology exists before the config, so the run producing "foo" has seen it
	suite.createTopology("us-east-1", "us-east-1a", false)
	suite.updateMachineConfig(machine.TypeWorker, map[string]string{"foo": "bar"})

	suite.assertLabel("foo", "bar")
	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelTopologyRegion)
	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelTopologyZone)
}

func (suite *NodeLabelsSuite) TestTopologyLabelsRemoved() {
	suite.updateMachineConfig(machine.TypeWorker, nil)
	topo := suite.createTopology("us-east-1", "us-east-1a", true)

	suite.assertLabel(constants.LabelTopologyZone, "us-east-1a")

	// labeling turned off
	ctest.UpdateWithConflicts(suite, topo, func(r *cluster.NodeTopology) error {
		r.TypedSpec().LabelKubernetesNode = false

		return nil
	})

	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelTopologyRegion)
	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelTopologyZone)

	// labeling back on, then topology goes away
	ctest.UpdateWithConflicts(suite, topo, func(r *cluster.NodeTopology) error {
		r.TypedSpec().LabelKubernetesNode = true

		return nil
	})

	suite.assertLabel(constants.LabelTopologyZone, "us-east-1a")

	suite.Destroy(topo)

	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelTopologyRegion)
	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelTopologyZone)
}

func (suite *NodeLabelsSuite) TestTopologyLabelsSkipEmptyAndInvalid() {
	suite.updateMachineConfig(machine.TypeWorker, map[string]string{"foo": "bar"})
	topo := suite.createTopology("", "us-east-1a", true)

	suite.assertLabel(constants.LabelTopologyZone, "us-east-1a")
	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelTopologyRegion)

	// platform metadata is not validated by the config, so an invalid value can reach the controller
	ctest.UpdateWithConflicts(suite, topo, func(r *cluster.NodeTopology) error {
		r.TypedSpec().Region = "us-east-1"
		r.TypedSpec().Zone = "zone with spaces"

		return nil
	})

	suite.assertLabel(constants.LabelTopologyRegion, "us-east-1")
	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), constants.LabelTopologyZone)
	suite.assertLabel("foo", "bar")
}

func (suite *NodeLabelsSuite) TestTopologyLabelsConfigWins() {
	suite.updateMachineConfig(machine.TypeWorker, map[string]string{
		constants.LabelTopologyZone: "from-config",
	})
	suite.createTopology("us-east-1", "us-east-1a", true)

	suite.assertLabel(constants.LabelTopologyRegion, "us-east-1")
	suite.assertLabel(constants.LabelTopologyZone, "from-config")
}

func (suite *NodeLabelsSuite) TestExtensionLabels() {
	ext1 := runtime.NewExtensionStatus(runtime.NamespaceName, "0")
	ext1.TypedSpec().Metadata = extensions.Metadata{
		Name:    "zfs",
		Version: "2.2.4",
	}

	ext2 := runtime.NewExtensionStatus(runtime.NamespaceName, "1")
	ext2.TypedSpec().Metadata = extensions.Metadata{
		Name:    "drbd",
		Version: "9.2.8-v1.7.5",
	}

	ext3 := runtime.NewExtensionStatus(runtime.NamespaceName, "2")
	ext3.TypedSpec().Metadata = extensions.Metadata{
		Name:    "schematic",
		Version: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	}

	suite.Require().NoError(suite.State().Create(suite.Ctx(), ext1))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), ext2))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), ext3))

	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []string{"extensions.talos.dev/zfs"},
		func(labelSpec *k8s.NodeLabelSpec, asrt *assert.Assertions) {
			asrt.Equal("2.2.4", labelSpec.TypedSpec().Value)
		})
	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []string{"extensions.talos.dev/drbd"},
		func(labelSpec *k8s.NodeLabelSpec, asrt *assert.Assertions) {
			asrt.Equal("9.2.8-v1.7.5", labelSpec.TypedSpec().Value)
		})

	rtestutils.AssertNoResource[*k8s.NodeLabelSpec](suite.Ctx(), suite.T(), suite.State(), "extensions.talos.dev/schematic")
}
