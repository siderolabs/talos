// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime_test

import (
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

type TrustdServiceConfigControllerSuite struct {
	ctest.DefaultSuite
}

func TestTrustdServiceConfigControllerSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &TrustdServiceConfigControllerSuite{
		Timeout: 5 * time.Second,
		AfterSetup: func(s *ctest.DefaultSuite) {
			s.Require().NoError(s.Runtime().RegisterController(&runtime.TrustdServiceConfigController{}))
		},
	})
}

func (suite *TrustdServiceConfigControllerSuite) TestAddressUpdates() {
	// node addresses are not known yet: the config must not be published
	ctest.AssertNoResource[*runtimeres.TrustdServiceConfig](suite, runtimeres.TrustdServiceConfigID)

	routed := network.NewNodeAddress(network.NamespaceName, network.FilteredNodeAddressID(network.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s))
	routed.TypedSpec().Addresses = []netip.Prefix{netip.MustParsePrefix("10.0.0.2/24")}
	suite.Create(routed)

	ctest.AssertResource(
		suite, runtimeres.TrustdServiceConfigID,
		func(cfg *runtimeres.TrustdServiceConfig, asrt *assert.Assertions) {
			asrt.Equal([]netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("10.0.0.2")}, cfg.TypedSpec().ListenAddresses)
		},
	)

	// a new address appears (e.g. DHCPv6 lease, VIP), the same IP with a different prefix is deduplicated
	ctest.UpdateWithConflicts(suite, routed, func(r *network.NodeAddress) error {
		r.TypedSpec().Addresses = []netip.Prefix{
			netip.MustParsePrefix("10.0.0.2/24"),
			netip.MustParsePrefix("10.0.0.2/32"),
			netip.MustParsePrefix("2001:db8::2/64"),
		}

		return nil
	})

	ctest.AssertResource(
		suite, runtimeres.TrustdServiceConfigID,
		func(cfg *runtimeres.TrustdServiceConfig, asrt *assert.Assertions) {
			asrt.Equal([]netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("2001:db8::2")}, cfg.TypedSpec().ListenAddresses)
		},
	)

	// all routed addresses are gone: only loopback remains, the config is still published
	ctest.UpdateWithConflicts(suite, routed, func(r *network.NodeAddress) error {
		r.TypedSpec().Addresses = nil

		return nil
	})

	ctest.AssertResource(
		suite, runtimeres.TrustdServiceConfigID,
		func(cfg *runtimeres.TrustdServiceConfig, asrt *assert.Assertions) {
			asrt.Equal([]netip.Addr{netip.MustParseAddr("127.0.0.1")}, cfg.TypedSpec().ListenAddresses)
		},
	)

	// the routed node addresses resource is gone: the config is unpublished
	suite.Destroy(routed)

	ctest.AssertNoResource[*runtimeres.TrustdServiceConfig](suite, runtimeres.TrustdServiceConfigID)

	// and published again once the addresses are back
	routed = network.NewNodeAddress(network.NamespaceName, network.FilteredNodeAddressID(network.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s))
	routed.TypedSpec().Addresses = []netip.Prefix{netip.MustParsePrefix("10.0.0.3/24")}
	suite.Create(routed)

	ctest.AssertResource(
		suite, runtimeres.TrustdServiceConfigID,
		func(cfg *runtimeres.TrustdServiceConfig, asrt *assert.Assertions) {
			asrt.Equal([]netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("10.0.0.3")}, cfg.TypedSpec().ListenAddresses)
		},
	)
}

// SideroLink and Kubernetes addresses are filtered out upstream: pin that only the filtered routed set is consumed.
func (suite *TrustdServiceConfigControllerSuite) TestIgnoresOtherNodeAddresses() {
	current := network.NewNodeAddress(network.NamespaceName, network.NodeAddressCurrentID)
	current.TypedSpec().Addresses = []netip.Prefix{
		netip.MustParsePrefix("10.0.0.2/24"),
		netip.MustParsePrefix("fdae:41e4:649b:9303::1/64"),
	}
	suite.Create(current)

	routed := network.NewNodeAddress(network.NamespaceName, network.FilteredNodeAddressID(network.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s))
	routed.TypedSpec().Addresses = []netip.Prefix{netip.MustParsePrefix("10.0.0.2/24")}
	suite.Create(routed)

	ctest.AssertResource(
		suite, runtimeres.TrustdServiceConfigID,
		func(cfg *runtimeres.TrustdServiceConfig, asrt *assert.Assertions) {
			asrt.Equal([]netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("10.0.0.2")}, cfg.TypedSpec().ListenAddresses)
		},
	)
}
