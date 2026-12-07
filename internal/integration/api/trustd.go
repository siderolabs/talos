// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package api

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/integration/base"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/config/types/network"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	networkres "github.com/siderolabs/talos/pkg/machinery/resources/network"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// TrustdSuite verifies the addresses trustd listens on.
type TrustdSuite struct {
	base.APISuite

	ctx       context.Context //nolint:containedctx
	ctxCancel context.CancelFunc
}

// SuiteName ...
func (suite *TrustdSuite) SuiteName() string {
	return "api.TrustdSuite"
}

// SetupTest ...
func (suite *TrustdSuite) SetupTest() {
	suite.ctx, suite.ctxCancel = context.WithTimeout(context.Background(), 3*time.Minute)
}

// TearDownTest ...
func (suite *TrustdSuite) TearDownTest() {
	if suite.ctxCancel != nil {
		suite.ctxCancel()
	}
}

// TestListenAddresses verifies that trustd listens exactly on 127.0.0.1 and the routed non-Kubernetes node addresses.
func (suite *TrustdSuite) TestListenAddresses() {
	for _, node := range suite.DiscoverNodeInternalIPsByType(suite.ctx, machine.TypeControlPlane) {
		suite.Run(node, func() {
			nodeCtx := client.WithNode(suite.ctx, node)

			suite.EventuallyWithT(func(collect *assert.CollectT) {
				expected, err := suite.expectedListenAddresses(nodeCtx)
				if !assert.NoError(collect, err) {
					return
				}

				configured, listening, err := suite.observedAddresses(nodeCtx)
				if !assert.NoError(collect, err) {
					return
				}

				assert.Equal(collect, expected, configured)
				assert.Equal(collect, expected, listening)
			}, time.Minute, time.Second)

			suite.assertTrustdNeverFailed(nodeCtx, time.Time{})
		})
	}
}

// TestListenAddressesFollowNodeAddresses verifies that trustd follows node address changes without restarting.
func (suite *TrustdSuite) TestListenAddressesFollowNodeAddresses() {
	// adding a node address regenerates the kube-apiserver certificates, which breaks the next apiserver to kubelet request
	if testing.Short() {
		suite.T().Skip("skipping in short mode")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping if cluster is not qemu")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeControlPlane)
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.T().Logf("testing on node %q", node)

	since := time.Now()

	// the addresses sort after the cluster addresses, so they never become the default/etcd/kubelet node address
	newAddresses := []netip.Prefix{netip.PrefixFrom(netip.AddrFrom4([4]byte{203, 0, 113, byte(1 + rand.IntN(250))}), 32)}

	if suite.IPv6Enabled {
		newAddresses = append(newAddresses, netip.MustParsePrefix(fmt.Sprintf("fdff:ffff:ffff::%x/128", 1+rand.IntN(0xfffe))))
	}

	dummyName := fmt.Sprintf("dummy%d", rand.IntN(10000))

	dummy := network.NewDummyLinkConfigV1Alpha1(dummyName)
	dummy.HardwareAddressConfig = nethelpers.HardwareAddr{0x02, 0x00, 0x00, 0x00, byte(rand.IntN(256)), byte(rand.IntN(256))}
	dummy.LinkUp = new(true)

	for _, prefix := range newAddresses {
		dummy.LinkAddresses = append(dummy.LinkAddresses, network.AddressConfig{AddressAddress: prefix})
	}

	suite.PatchMachineConfig(nodeCtx, dummy)

	removed := false

	defer func() {
		if !removed {
			suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.DummyLinkKind, dummyName)
		}
	}()

	suite.assertListening(nodeCtx, newAddresses, true)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.DummyLinkKind, dummyName)

	removed = true

	suite.assertListening(nodeCtx, newAddresses, false)

	suite.assertTrustdNeverFailed(nodeCtx, since)
}

// assertListening waits for trustd to (stop) listen(ing) on the addresses, both in the config and the actual sockets.
func (suite *TrustdSuite) assertListening(nodeCtx context.Context, prefixes []netip.Prefix, listening bool) {
	suite.EventuallyWithT(func(collect *assert.CollectT) {
		configured, actual, err := suite.observedAddresses(nodeCtx)
		if !assert.NoError(collect, err) {
			return
		}

		for _, prefix := range prefixes {
			assert.Equal(collect, listening, slices.Contains(configured, prefix.Addr()), "config: %s", prefix.Addr())
			assert.Equal(collect, listening, slices.Contains(actual, prefix.Addr()), "socket: %s", prefix.Addr())
		}
	}, time.Minute, time.Second)
}

// assertTrustdNeverFailed verifies that trustd is running and healthy, and hasn't failed/restarted since the given time.
func (suite *TrustdSuite) assertTrustdNeverFailed(nodeCtx context.Context, since time.Time) {
	suite.EventuallyWithT(func(collect *assert.CollectT) {
		resp, err := suite.Client.ServiceInfo(nodeCtx, "trustd")
		if !assert.NoError(collect, err) || !assert.NotEmpty(collect, resp) {
			return
		}

		for _, info := range resp {
			assert.Equal(collect, "Running", info.Service.GetState())
			assert.True(collect, info.Service.GetHealth().GetHealthy(), "trustd is not healthy")

			for _, event := range info.Service.GetEvents().GetEvents() {
				if event.GetTs() == nil || !event.GetTs().AsTime().After(since) {
					continue
				}

				assert.NotEqual(collect, "Failed", event.GetState(), "trustd failed: %s", event.GetMsg())

				if !since.IsZero() {
					assert.NotEqual(collect, "Starting", event.GetState(), "trustd restarted: %s", event.GetMsg())
				}
			}
		}
	}, time.Minute, time.Second)
}

// expectedListenAddresses returns the IPv4 loopback and the routed non-Kubernetes node addresses.
func (suite *TrustdSuite) expectedListenAddresses(nodeCtx context.Context) ([]netip.Addr, error) {
	routed, err := safe.StateGetByID[*networkres.NodeAddress](nodeCtx, suite.Client.State(), networkres.FilteredNodeAddressID(networkres.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s))
	if err != nil {
		return nil, err
	}

	addresses := append([]netip.Addr{netip.AddrFrom4([4]byte{127, 0, 0, 1})}, routed.TypedSpec().IPs()...)

	for _, addr := range addresses {
		if !networkres.NotSideroLinkIP(addr) {
			return nil, fmt.Errorf("SideroLink address %s in the routed node addresses", addr)
		}
	}

	return sortAddresses(addresses), nil
}

// observedAddresses returns the addresses from the trustd service config and the addresses trustd actually listens on.
func (suite *TrustdSuite) observedAddresses(nodeCtx context.Context) (configured, listening []netip.Addr, err error) {
	cfg, err := safe.StateGetByID[*runtimeres.TrustdServiceConfig](nodeCtx, suite.Client.State(), runtimeres.TrustdServiceConfigID)
	if err != nil {
		return nil, nil, err
	}

	listening, err = suite.trustdListeners(nodeCtx)
	if err != nil {
		return nil, nil, err
	}

	return sortAddresses(slices.Clone(cfg.TypedSpec().ListenAddresses)), listening, nil
}

// trustdListeners returns the addresses with a listening socket on the trustd port.
func (suite *TrustdSuite) trustdListeners(nodeCtx context.Context) ([]netip.Addr, error) {
	resp, err := suite.Client.Netstat(nodeCtx, &machineapi.NetstatRequest{
		Filter:  machineapi.NetstatRequest_LISTENING,
		L4Proto: &machineapi.NetstatRequest_L4Proto{Tcp: true, Tcp6: true},
		Netns:   &machineapi.NetstatRequest_NetNS{Hostnetwork: true},
	})
	if err != nil {
		return nil, err
	}

	var addresses []netip.Addr

	for _, msg := range resp.GetMessages() {
		for _, record := range msg.GetConnectrecord() {
			if record.GetLocalport() != constants.TrustdPort || record.GetState() != machineapi.ConnectRecord_LISTEN {
				continue
			}

			addr, err := netip.ParseAddr(record.GetLocalip())
			if err != nil {
				return nil, fmt.Errorf("failed to parse listen address %q: %w", record.GetLocalip(), err)
			}

			addresses = append(addresses, addr.Unmap())
		}
	}

	return sortAddresses(addresses), nil
}

func sortAddresses(addresses []netip.Addr) []netip.Addr {
	slices.SortFunc(addresses, netip.Addr.Compare)

	return slices.Compact(addresses)
}

func init() {
	allSuites = append(allSuites, new(TrustdSuite))
}
