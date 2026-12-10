// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	containersctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/containers"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

type NetworkSuite struct {
	ctest.DefaultSuite
}

func TestNetworkSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &NetworkSuite{
		Timeout: 15 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&containersctrl.NetworkController{}))
		},
	})
}

func (suite *NetworkSuite) createSpec(links ...string) {
	spec := containers.NewContainerSpec(containers.NamespaceName, testContainer)

	for i, link := range links {
		spec.TypedSpec().Network.Interfaces = append(spec.TypedSpec().Network.Interfaces,
			containers.ContainerNetworkInterfaceSpec{Name: fmt.Sprintf("eth%d", i), Link: link})
	}

	suite.Require().NoError(suite.State().Create(suite.Ctx(), spec))
}

func (suite *NetworkSuite) createBridge(name string, up bool) {
	link := network.NewLinkStatus(network.NamespaceName, name)
	link.TypedSpec().Kind = containers.BridgeLinkKind

	if up {
		link.TypedSpec().Flags = nethelpers.LinkFlags(nethelpers.LinkUp)
	}

	suite.Require().NoError(suite.State().Create(suite.Ctx(), link))
}

func (suite *NetworkSuite) assertStatus(ready bool, links, waitingFor []string) {
	ctest.AssertResource(suite, testContainer, func(status *containers.ContainerNetworkStatus, asrt *assert.Assertions) {
		asrt.Equal(ready, status.TypedSpec().Ready)
		asrt.Equal(links, status.TypedSpec().Links)
		asrt.Equal(waitingFor, status.TypedSpec().WaitingFor)
	})
}

// TestNoInterfaces covers a container without bridge interfaces: it is ready straight away.
func (suite *NetworkSuite) TestNoInterfaces() {
	suite.createSpec()

	suite.assertStatus(true, nil, nil)
}

// TestWaitsForBridges covers the status following the bridges: missing and down bridges are waited
// on, and the status turns ready once all of them are up.
func (suite *NetworkSuite) TestWaitsForBridges() {
	suite.createSpec("br0", "br1")

	suite.assertStatus(false, []string{"br0", "br1"}, []string{"link: br0", "link: br1"})

	suite.createBridge("br0", true)
	suite.createBridge("br1", false)

	suite.assertStatus(false, []string{"br0", "br1"}, []string{"link: br1"})

	ctest.UpdateWithConflicts(suite, network.NewLinkStatus(network.NamespaceName, "br1"), func(link *network.LinkStatus) error {
		link.TypedSpec().Flags = nethelpers.LinkFlags(nethelpers.LinkUp)

		return nil
	})

	suite.assertStatus(true, []string{"br0", "br1"}, nil)
}

// TestCleansUpStatus covers the status going away with its container spec.
func (suite *NetworkSuite) TestCleansUpStatus() {
	suite.createSpec("br0")

	suite.assertStatus(false, []string{"br0"}, []string{"link: br0"})

	suite.Require().NoError(suite.State().Destroy(suite.Ctx(), containers.NewContainerSpec(containers.NamespaceName, testContainer).Metadata()))

	rtestutils.AssertNoResource[*containers.ContainerNetworkStatus](suite.Ctx(), suite.T(), suite.State(), testContainer)
}
