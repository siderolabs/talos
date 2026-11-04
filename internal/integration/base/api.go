// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package base

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/xslices"
	"github.com/siderolabs/go-retry/retry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"go.yaml.in/yaml/v4"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"

	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/pkg/cluster"
	"github.com/siderolabs/talos/pkg/cluster/check"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	clientconfig "github.com/siderolabs/talos/pkg/machinery/client/config"
	"github.com/siderolabs/talos/pkg/machinery/config"
	configconfig "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/configpatcher"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/config/types/v1alpha1"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	configres "github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
	k8sres "github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/secrets"
	"github.com/siderolabs/talos/pkg/provision"
	"github.com/siderolabs/talos/pkg/provision/access"
)

// APISuite is a base suite for API tests.
type APISuite struct {
	suite.Suite
	TalosSuite

	Client      *client.Client
	Talosconfig *clientconfig.Config
}

// SetupSuite initializes Talos API client.
func (apiSuite *APISuite) SetupSuite() {
	var err error

	apiSuite.Talosconfig, err = clientconfig.Open(apiSuite.TalosConfig)
	apiSuite.Require().NoError(err)

	if apiSuite.Endpoint != "" {
		apiSuite.Client = apiSuite.GetClientWithEndpoints(apiSuite.Endpoint)
	} else {
		apiSuite.Client = apiSuite.GetClientWithEndpoints()
	}

	// clear any connection refused errors left after the previous tests
	nodes := apiSuite.DiscoverNodeInternalIPs(context.TODO())

	if len(nodes) > 0 {
		// grpc might trigger backoff on reconnect attempts, so make sure we clear them
		apiSuite.ClearConnectionRefused(context.Background(), nodes...)
	}
}

// GetClientWithEndpoints returns Talos API client with provided endpoints.
func (apiSuite *APISuite) GetClientWithEndpoints(endpoints ...string) *client.Client {
	opts := []client.OptionFunc{
		client.WithConfig(apiSuite.Talosconfig),
		client.WithEndpoints(endpoints...),
	}

	cli, err := client.New(context.TODO(), opts...)
	apiSuite.Require().NoError(err)

	return cli
}

// DiscoverNodes provides list of Talos nodes in the cluster.
//
// As there's no way to provide this functionality via Talos API, it works the following way:
// 1. If there's a provided cluster info, it's used.
// 2. If integration test was compiled with k8s support, k8s is used.
//
// The passed ctx is additionally limited to one minute.
func (apiSuite *APISuite) DiscoverNodes(ctx context.Context) cluster.Info {
	discoveredNodes := apiSuite.TalosSuite.DiscoverNodes(ctx)
	if discoveredNodes != nil {
		return discoveredNodes
	}

	var err error

	var ctxCancel context.CancelFunc

	ctx, ctxCancel = context.WithTimeout(ctx, time.Minute)

	defer ctxCancel()

	apiSuite.discoveredNodes, err = discoverNodesK8s(ctx, apiSuite.Client, &apiSuite.TalosSuite)
	apiSuite.Require().NoError(err, "k8s discovery failed")

	if apiSuite.discoveredNodes == nil {
		// still no nodes, skip the test
		apiSuite.T().Skip("no nodes were discovered")
	}

	return apiSuite.discoveredNodes
}

// DiscoverNodeInternalIPs provides list of Talos node internal IPs in the cluster.
func (apiSuite *APISuite) DiscoverNodeInternalIPs(ctx context.Context) []string {
	nodes := apiSuite.DiscoverNodes(ctx).Nodes()

	return mapNodeInfosToInternalIPs(nodes)
}

// DiscoverNodeInternalIPsByType provides list of Talos node internal IPs in the cluster for given machine type.
func (apiSuite *APISuite) DiscoverNodeInternalIPsByType(ctx context.Context, machineType machine.Type) []string {
	nodesByType := apiSuite.DiscoverNodes(ctx).NodesByType(machineType)

	return mapNodeInfosToInternalIPs(nodesByType)
}

// RandomDiscoveredNodeInternalIP returns the internal IP a random node of the specified type (or any type if no types are specified).
func (apiSuite *APISuite) RandomDiscoveredNodeInternalIP(types ...machine.Type) string {
	nodeInfo := apiSuite.DiscoverNodes(context.TODO())

	var nodes []cluster.NodeInfo

	if len(types) == 0 {
		nodeInfos := nodeInfo.Nodes()

		nodes = nodeInfos
	} else {
		for _, t := range types {
			nodeInfosByType := nodeInfo.NodesByType(t)

			nodes = append(nodes, nodeInfosByType...)
		}
	}

	if len(nodes) == 0 && apiSuite.Cluster != nil {
		// The provisioner state lists every node the cluster has, so no match means the cluster
		// was created without nodes of this type, not that discovery missed them.
		apiSuite.T().Skipf("cluster has no nodes of type %v", types)
	}

	apiSuite.Require().NotEmpty(nodes)

	return nodes[rand.IntN(len(nodes))].InternalIP.String()
}

// Capabilities describes current cluster allowed actions.
type Capabilities struct {
	RunsTalosKernel    bool
	SupportsReboot     bool
	SupportsRecover    bool
	SupportsVolumes    bool
	SupportsMETA       bool
	SecureBooted       bool
	SupportsKubernetes bool
}

// Capabilities returns a set of capabilities to skip tests for different environments.
func (apiSuite *APISuite) Capabilities() Capabilities {
	v, err := apiSuite.Client.Version(context.Background())
	apiSuite.Require().NoError(err)

	caps := Capabilities{}

	if v.Messages[0].Platform != nil {
		switch v.Messages[0].Platform.Mode {
		case runtime.ModeContainer.String():
		default:
			caps.RunsTalosKernel = true
			caps.SupportsReboot = true
			caps.SupportsRecover = true
			caps.SupportsMETA = true
			caps.SupportsVolumes = true
		}
	}

	ctx := context.Background()
	ctx, ctxCancel := context.WithTimeout(ctx, 2*time.Minute)

	defer ctxCancel()

	securityResource, err := safe.StateWatchFor[*runtimeres.SecurityState](
		ctx,
		apiSuite.Client.State(),
		runtimeres.NewSecurityStateSpec(runtimeres.NamespaceName).Metadata(),
		state.WithEventTypes(state.Created, state.Updated),
	)
	apiSuite.Require().NoError(err)

	caps.SecureBooted = securityResource.TypedSpec().SecureBoot

	// Kubernetes is configured only when the machine config carries a cluster section: a cluster
	// created with --skip-etcd-k8s runs Talos on its own, and the kubelet configuration which every
	// Kubernetes node has never appears.
	_, err = safe.StateGetByID[*k8sres.KubeletConfig](ctx, apiSuite.Client.State(), k8sres.KubeletID)

	switch {
	case err == nil:
		caps.SupportsKubernetes = true
	case state.IsNotFoundError(err):
	default:
		apiSuite.Require().NoError(err)
	}

	return caps
}

// SupportsEtcd reports whether the cluster runs etcd.
func (apiSuite *APISuite) SupportsEtcd() bool {
	ctx, ctxCancel := context.WithTimeout(context.Background(), time.Minute)
	defer ctxCancel()

	nodeCtx := client.WithNode(ctx, apiSuite.RandomDiscoveredNodeInternalIP(machine.TypeControlPlane))

	_, err := safe.StateGetByID[*secrets.EtcdRoot](nodeCtx, apiSuite.Client.State(), secrets.EtcdRootID)
	if state.IsNotFoundError(err) {
		return false
	}

	apiSuite.Require().NoError(err)

	return true
}

// AssertClusterHealthy verifies that cluster is healthy using provisioning checks.
func (apiSuite *APISuite) AssertClusterHealthy(ctx context.Context) {
	if apiSuite.Cluster == nil {
		// can't assert if cluster state was provided
		apiSuite.T().Skip("cluster health can't be verified when cluster state is not provided")
	}

	clusterAccess := access.NewAdapter(apiSuite.Cluster, provision.WithTalosClient(apiSuite.Client))
	defer clusterAccess.Close() //nolint:errcheck

	apiSuite.Require().NoError(check.Wait(ctx, clusterAccess, slices.Concat(check.DefaultClusterChecks(), check.ExtraClusterChecks()), check.StderrReporter()))
}

// ReadBootID reads node boot_id.
//
// Context provided might have specific node attached for API call.
func (apiSuite *APISuite) ReadBootID(ctx context.Context) (string, error) {
	// set up a short timeout around boot_id read calls to work around
	// cases when rebooted node doesn't answer for a long time on requests
	reqCtx, reqCtxCancel := context.WithTimeout(ctx, 10*time.Second)
	defer reqCtxCancel()

	bootID, err := safe.StateGetByID[*runtimeres.BootID](reqCtx, apiSuite.Client.State(), runtimeres.BootIDID)
	if err != nil {
		return "", err
	}

	return bootID.TypedSpec().BootID, nil
}

// ReadBootIDWithRetry reads node boot_id.
//
// Context provided might have specific node attached for API call.
func (apiSuite *APISuite) ReadBootIDWithRetry(ctx context.Context, timeout time.Duration) string {
	var bootID string

	apiSuite.Require().NoError(retry.Constant(timeout, retry.WithUnits(time.Millisecond*1000)).Retry(
		func() error {
			var err error

			bootID, err = apiSuite.ReadBootID(ctx)
			if err != nil {
				return retry.ExpectedError(err)
			}

			if bootID == "" {
				return retry.ExpectedErrorf("boot id is empty")
			}

			return nil
		},
	))

	return bootID
}

// AssertRebooted verifies that node got rebooted as result of running some API call.
//
// Verification happens via reading boot_id of the node.
func (apiSuite *APISuite) AssertRebooted(ctx context.Context, node string, rebootFunc func(nodeCtx context.Context) error, timeout time.Duration, extraHooks ...func(context.Context, string)) {
	apiSuite.AssertRebootedNoChecks(ctx, node, rebootFunc, timeout)

	apiSuite.WaitForBootDone(ctx)

	for _, hook := range extraHooks {
		hook(ctx, node)
	}

	if apiSuite.Cluster != nil {
		// without cluster state we can't do deep checks, but basic reboot test still works
		// NB: using `ctx` here to have client talking to init node by default
		apiSuite.AssertClusterHealthy(ctx)
	}
}

// WaitForKubernetesAPI waits until the Kubernetes API lists the nodes again, as after a control plane
// reboot where no cluster state is available to check the cluster health with.
func (apiSuite *APISuite) WaitForKubernetesAPI(ctx context.Context, timeout time.Duration) {
	apiSuite.Require().NoError(retry.Constant(timeout, retry.WithUnits(5*time.Second)).RetryWithContext(ctx, func(ctx context.Context) error {
		_, err := discoverNodesK8s(ctx, apiSuite.Client, &apiSuite.TalosSuite)

		return retry.ExpectedError(err)
	}), "the Kubernetes API did not come back")
}

// AssertRebootedNoChecks waits for node to be rebooted without waiting for cluster to become healthy afterwards.
func (apiSuite *APISuite) AssertRebootedNoChecks(ctx context.Context, node string, rebootFunc func(nodeCtx context.Context) error, timeout time.Duration) {
	// timeout for single node Reset
	ctx, ctxCancel := context.WithTimeout(ctx, timeout)
	defer ctxCancel()

	nodeCtx := client.WithNode(ctx, node)

	// read boot_id before reboot
	bootIDBefore, err := apiSuite.ReadBootID(nodeCtx)
	apiSuite.Require().NoError(err, "failed to read boot_id before reboot")

	apiSuite.Assert().NotEmpty(bootIDBefore, "boot_id should not be empty")

	apiSuite.Require().NoError(rebootFunc(nodeCtx))

	apiSuite.AssertBootIDChanged(nodeCtx, bootIDBefore, node, timeout)

	apiSuite.ClearConnectionRefused(ctx, node)
}

// AssertBootIDChanged waits until node boot id changes.
func (apiSuite *APISuite) AssertBootIDChanged(nodeCtx context.Context, bootIDBefore, node string, timeout time.Duration) {
	apiSuite.Require().NoError(retry.Constant(timeout).Retry(func() error {
		requestCtx, requestCtxCancel := context.WithTimeout(nodeCtx, time.Second)
		defer requestCtxCancel()

		bootIDAfter, err := apiSuite.ReadBootID(requestCtx)
		if err != nil {
			// API might be unresponsive during reboot
			return retry.ExpectedError(err)
		}

		if bootIDAfter == "" {
			// bootID should not be empty
			return retry.ExpectedErrorf("bootID is empty for node %q", node)
		}

		if bootIDAfter == bootIDBefore {
			// bootID should be different after reboot
			return retry.ExpectedErrorf("bootID didn't change for node %q: before %s, after %s", node, bootIDBefore, bootIDAfter)
		}

		return nil
	}))
}

// WaitForBootDone waits for boot phase done event.
//
// Any API error is treated as retryable: the node might be still rebooting (or might reboot once
// again if another reboot is still in flight), so its API is not guaranteed to be available for
// the whole duration of the wait.
func (apiSuite *APISuite) WaitForBootDone(ctx context.Context) {
	apiSuite.ClearConnectionRefused(ctx, apiSuite.DiscoverNodeInternalIPs(ctx)...)

	for _, node := range apiSuite.DiscoverNodeInternalIPs(ctx) {
		nodeCtx := client.WithNode(ctx, node)

		apiSuite.Require().NoError(
			retry.Constant(10*time.Minute, retry.WithUnits(time.Second)).RetryWithContext(nodeCtx, func(ctx context.Context) error {
				reqCtx, reqCtxCancel := context.WithTimeout(ctx, 30*time.Second)
				defer reqCtxCancel()

				machineStatus, err := safe.StateGetByID[*runtimeres.MachineStatus](reqCtx, apiSuite.Client.State(), runtimeres.MachineStatusID)
				if err != nil {
					return retry.ExpectedErrorf("error reading machine status of node %q: %w", node, err)
				}

				if stage := machineStatus.TypedSpec().Stage; stage != runtimeres.MachineStageRunning {
					return retry.ExpectedErrorf("node %q is in stage %q, expected %q", node, stage, runtimeres.MachineStageRunning)
				}

				return nil
			}),
		)
	}
}

// WaitForBootIDStable waits for the node boot ID to stay stable for a number of consecutive reads.
//
// This makes sure that no reboot is still in flight before running further assertions against the node.
//
// Context provided should have the node attached for API calls.
func (apiSuite *APISuite) WaitForBootIDStable(nodeCtx context.Context, node string, timeout time.Duration) string {
	// the node is considered settled if it reports the same boot ID for that many consecutive reads
	const stableReads = 10

	var (
		lastBootID string
		numStable  int
	)

	apiSuite.Require().NoError(
		retry.Constant(timeout, retry.WithUnits(time.Second)).RetryWithContext(nodeCtx, func(ctx context.Context) error {
			bootID, err := apiSuite.ReadBootID(ctx)
			if err != nil || bootID == "" {
				lastBootID, numStable = "", 0

				if err != nil {
					return retry.ExpectedErrorf("error reading bootID for node %q: %w", node, err)
				}

				return retry.ExpectedErrorf("bootID is empty for node %q", node)
			}

			if bootID != lastBootID {
				lastBootID, numStable = bootID, 1
			} else {
				numStable++
			}

			if numStable < stableReads {
				return retry.ExpectedErrorf("bootID %q of node %q is stable for %d read(s) out of %d", bootID, node, numStable, stableReads)
			}

			return nil
		}),
	)

	return lastBootID
}

// ClearConnectionRefused clears cached connection refused errors which might be left after node reboot.
func (apiSuite *APISuite) ClearConnectionRefused(ctx context.Context, nodes ...string) {
	ctx, cancel := context.WithTimeout(ctx, backoff.DefaultConfig.MaxDelay)
	defer cancel()

	controlPlaneNodes := apiSuite.DiscoverNodes(ctx).NodesByType(machine.TypeControlPlane)
	initNodes := apiSuite.DiscoverNodes(ctx).NodesByType(machine.TypeInit)

	numMasterNodes := len(controlPlaneNodes) + len(initNodes)
	if numMasterNodes == 0 {
		numMasterNodes = 3
	}

	apiSuite.T().Log("run ClearConnectionRefused")

	apiSuite.Require().NoError(retry.Constant(backoff.DefaultConfig.MaxDelay, retry.WithUnits(time.Second)).Retry(func() error {
		for range numMasterNodes * 5 {
			for _, node := range nodes {
				_, err := apiSuite.Client.Version(client.WithNode(ctx, node))
				if err == nil {
					continue
				}

				apiSuite.T().Log(err.Error())

				if client.StatusCode(err) == codes.Unavailable || client.StatusCode(err) == codes.Canceled {
					return retry.ExpectedError(err)
				}

				if strings.Contains(err.Error(), "connection refused") || strings.Contains(err.Error(), "connection reset by peer") {
					return retry.ExpectedError(err)
				}

				return err
			}
		}

		return nil
	}))
}

// HashKubeletCert returns hash of the kubelet certificate file.
//
// This function can be used to verify that the KUBELET volume got wiped.
//
// An empty string is returned if the certificate is not there: the KUBELET volume is only mounted
// once the kubelet service starts, so the cert is not readable on a node which is still booting.
func (apiSuite *APISuite) HashKubeletCert(ctx context.Context, node string) (string, error) {
	reqCtx, reqCtxCancel := context.WithTimeout(ctx, 10*time.Second)
	defer reqCtxCancel()

	reqCtx = client.WithNode(reqCtx, node)

	reader, err := apiSuite.Client.Read(reqCtx, "/var/lib/kubelet/pki/kubelet-client-current.pem")
	if err != nil {
		if client.StatusCode(err) == codes.NotFound {
			return "", nil
		}

		return "", err
	}

	defer reader.Close() //nolint:errcheck

	hash := sha256.New()

	if _, err = io.Copy(hash, reader); err != nil {
		if client.StatusCode(err) != codes.NotFound {
			return "", err
		}

		return "", reader.Close()
	}

	return hex.EncodeToString(hash.Sum(nil)), reader.Close()
}

// ReadConfigFromNode reads machine configuration from the node.
func (apiSuite *APISuite) ReadConfigFromNode(nodeCtx context.Context) (config.Provider, error) {
	cfg, err := safe.StateGetByID[*configres.MachineConfig](nodeCtx, apiSuite.Client.State(), configres.ActiveID)
	if err != nil {
		return nil, fmt.Errorf("error fetching machine config resource: %w", err)
	}

	return cfg.Provider(), nil
}

// UserDisks returns list of user disks not having any partitions present.
func (apiSuite *APISuite) UserDisks(ctx context.Context, node string) []string {
	nodeCtx := client.WithNode(ctx, node)

	disks, err := safe.ReaderListAll[*block.Disk](nodeCtx, apiSuite.Client.State())
	apiSuite.Require().NoError(err, "failed to list disks")

	var candidateDisks []string //nolint:prealloc

	for disk := range disks.All() {
		// skip CD-ROM, readonly and disks without transport (this is usually lvms, md, zfs devices etc)
		// also skip iscsi disks (these are created in tests)
		if disk.TypedSpec().Readonly || disk.TypedSpec().CDROM || disk.TypedSpec().Transport == "" || disk.TypedSpec().Transport == "iscsi" {
			continue
		}

		candidateDisks = append(candidateDisks, disk.Metadata().ID())
	}

	var availableDisks []string

	for _, disk := range candidateDisks {
		discoveredVolume, err := safe.ReaderGetByID[*block.DiscoveredVolume](nodeCtx, apiSuite.Client.State(), disk)
		apiSuite.Require().NoError(err, "failed to get discovered volume")

		if discoveredVolume.TypedSpec().Name == "" {
			availableDisks = append(availableDisks, discoveredVolume.TypedSpec().DevPath)
		}
	}

	return availableDisks
}

// AssertServicesRunning verifies that services are running on the node.
func (apiSuite *APISuite) AssertServicesRunning(ctx context.Context, node string, serviceStatus map[string]string) {
	nodeCtx := client.WithNode(ctx, node)

	for svc, state := range serviceStatus {
		resp, err := apiSuite.Client.ServiceInfo(nodeCtx, svc)
		apiSuite.Require().NoError(err)
		apiSuite.Require().NotNil(resp, "expected service %s to be registered", svc)

		for _, svcInfo := range resp {
			apiSuite.Require().Equal(state, svcInfo.Service.State, "expected service %s to have state %s", svc, state)
		}
	}
}

// LatestServiceEventTimestamp returns the timestamp of the latest recorded event for a service.
func (apiSuite *APISuite) LatestServiceEventTimestamp(ctx context.Context, node string, serviceName string) time.Time {
	nodeCtx := client.WithNode(ctx, node)

	resp, err := apiSuite.Client.ServiceInfo(nodeCtx, serviceName)
	apiSuite.Require().NoError(err)
	apiSuite.Require().NotEmpty(resp, "expected service %s to be registered", serviceName)

	var latest time.Time

	for _, serviceInfo := range resp {
		for _, event := range serviceInfo.Service.GetEvents().GetEvents() {
			if event.GetTs() == nil {
				continue
			}

			eventTime := event.GetTs().AsTime()
			if eventTime.After(latest) {
				latest = eventTime
			}
		}
	}

	apiSuite.Require().False(latest.IsZero(), "expected service %s to have timestamped events", serviceName)

	return latest
}

// AssertServiceEventsInOrder waits for a healthy service to emit the expected states after the given timestamp.
func (apiSuite *APISuite) AssertServiceEventsInOrder(ctx context.Context, node string, serviceName string, since time.Time, expectedEvents []string) {
	nodeCtx := client.WithNode(ctx, node)

	apiSuite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		resp, err := apiSuite.Client.ServiceInfo(nodeCtx, serviceName)
		if !assert.NoError(collect, err) || !assert.NotEmpty(collect, resp, "expected service %s to be registered", serviceName) {
			return
		}

		actualEvents := make([]string, 0)
		healthy := false

		for _, serviceInfo := range resp {
			healthy = healthy || serviceInfo.Service.GetHealth().GetHealthy()

			for _, event := range serviceInfo.Service.GetEvents().GetEvents() {
				if event.GetTs() != nil && event.GetTs().AsTime().After(since) {
					actualEvents = append(actualEvents, event.GetState())
				}
			}
		}

		actualEvents = slices.Compact(actualEvents)

		assert.True(collect, healthy, "expected service %s to be healthy", serviceName)

		if !assert.GreaterOrEqual(
			collect,
			len(actualEvents),
			len(expectedEvents),
			"expected service %s to emit at least %d states after %s, but got %v",
			serviceName,
			len(expectedEvents),
			since,
			actualEvents,
		) {
			return
		}

		assert.Equal(collect, expectedEvents, actualEvents[len(actualEvents)-len(expectedEvents):], "unexpected service %s event sequence after %s", serviceName, since)
	}, time.Minute, time.Second, "expected service %s to become healthy with events %v after %s", serviceName, expectedEvents, since)
}

// AssertExpectedModules verifies that expected kernel modules are loaded on the node as dynamic type and live state.
func (apiSuite *APISuite) AssertExpectedModules(ctx context.Context, node string, expectedModules []string) {
	nodeCtx := client.WithNode(ctx, node)

	for _, moduleName := range expectedModules {
		status, getErr := safe.StateGetByID[*runtimeres.KernelModuleStatus](nodeCtx, apiSuite.Client.State(), moduleName)
		apiSuite.Require().NoError(getErr, "expected kernel module %q to be present", moduleName)

		apiSuite.Assert().Equal(runtimeres.KernelModuleTypeDynamic, status.TypedSpec().Type,
			"expected kernel module %q to be of dynamic type", moduleName)
		apiSuite.Assert().Equal(runtimeres.KernelModuleStateLive, status.TypedSpec().State,
			"expected kernel module %q to be in live state", moduleName)
	}
}

// UpdateMachineConfig fetches machine configuration, patches it and applies the changes.
func (apiSuite *APISuite) UpdateMachineConfig(
	nodeCtx context.Context, modeSetter func(*machineapi.ApplyConfigurationRequest), patch func(config.Provider) (config.Provider, error),
) {
	cfg, err := apiSuite.ReadConfigFromNode(nodeCtx)
	apiSuite.Require().NoError(err)

	patchedCfg, err := patch(cfg)
	apiSuite.Require().NoError(err)

	bytes, err := patchedCfg.Bytes()
	apiSuite.Require().NoError(err)

	req := &machineapi.ApplyConfigurationRequest{
		Data: bytes,
		Mode: machineapi.ApplyConfigurationRequest_AUTO,
	}

	modeSetter(req)

	resp, err := apiSuite.Client.ApplyConfiguration(nodeCtx, req)
	apiSuite.Require().NoError(err)

	apiSuite.T().Logf("patched machine config: %s", resp.Messages[0].ModeDetails)
}

// PatchMachineConfig patches machine configuration on the node.
func (apiSuite *APISuite) PatchMachineConfig(nodeCtx context.Context, patches ...any) {
	apiSuite.PatchMachineConfigWithModeSetter(nodeCtx, func(*machineapi.ApplyConfigurationRequest) {}, patches...)
}

// PatchMachineConfigWithModeSetter patches machine configuration on the node with a specific mode.
func (apiSuite *APISuite) PatchMachineConfigWithModeSetter(
	nodeCtx context.Context, modeSetter func(*machineapi.ApplyConfigurationRequest), patches ...any,
) {
	configPatches := make([]configpatcher.Patch, 0, len(patches))

	for _, patch := range patches {
		marshaled, err := yaml.Marshal(patch)
		apiSuite.Require().NoError(err)

		configPatch, err := configpatcher.LoadPatch(marshaled)
		apiSuite.Require().NoError(err)

		configPatches = append(configPatches, configPatch)
	}

	apiSuite.UpdateMachineConfig(nodeCtx,
		modeSetter,
		func(cfg config.Provider) (config.Provider, error) {
			out, err := configpatcher.Apply(configpatcher.WithConfig(cfg), configPatches)
			if err != nil {
				return nil, err
			}

			return out.Config()
		})
}

// RemoveMachineConfigDocuments removes machine configuration documents of specified type from the node.
func (apiSuite *APISuite) RemoveMachineConfigDocuments(nodeCtx context.Context, docTypes ...string) {
	apiSuite.UpdateMachineConfig(nodeCtx,
		func(*machineapi.ApplyConfigurationRequest) {},
		func(cfg config.Provider) (config.Provider, error) {
			return container.New(xslices.Filter(cfg.Documents(), func(doc configconfig.Document) bool {
				return slices.Index(docTypes, doc.Kind()) == -1
			})...)
		})
}

// RemoveMachineConfigDocumentsByName removes machine configuration documents of specified type and names from the node.
func (apiSuite *APISuite) RemoveMachineConfigDocumentsByName(nodeCtx context.Context, docType string, names ...string) {
	apiSuite.UpdateMachineConfig(nodeCtx,
		func(*machineapi.ApplyConfigurationRequest) {},
		func(cfg config.Provider) (config.Provider, error) {
			return container.New(xslices.Filter(cfg.Documents(), func(doc configconfig.Document) bool {
				if doc.Kind() != docType {
					return true
				}

				namedDoc, ok := doc.(configconfig.NamedDocument)
				if !ok {
					return true
				}

				return slices.Index(names, namedDoc.Name()) == -1
			})...)
		})
}

// PatchV1Alpha1Config patches v1alpha1 config in the config provider.
func (apiSuite *APISuite) PatchV1Alpha1Config(provider config.Provider, patch func(*v1alpha1.Config)) []byte {
	ctr, err := provider.PatchV1Alpha1(func(c *v1alpha1.Config) error {
		patch(c)

		return nil
	})
	apiSuite.Require().NoError(err)

	bytes, err := ctr.Bytes()
	apiSuite.Require().NoError(err)

	return bytes
}

// ResetNode wraps the reset node sequence with checks, waiting for the reset to finish and verifying the result.
//
//nolint:gocyclo,cyclop
func (apiSuite *APISuite) ResetNode(ctx context.Context, node string, resetSpec *machineapi.ResetRequest, runHealthChecks bool) {
	apiSuite.T().Logf("resetting node %q with graceful %v mode %s, system %v, user %v", node, resetSpec.Graceful, resetSpec.Mode, resetSpec.SystemPartitionsToWipe, resetSpec.UserDisksToWipe)

	nodeCtx := client.WithNode(ctx, node)

	nodeClient := apiSuite.GetClientWithEndpoints(node)
	defer nodeClient.Close() //nolint:errcheck

	// any reset should lead to a reboot, so read boot_id before reboot
	bootIDBefore, err := apiSuite.ReadBootID(nodeCtx)
	apiSuite.Require().NoError(err)

	// Figure out whether the KUBELET volume's backing storage is going to be wiped, which
	// regenerates the kubelet PKI (and thus its serving cert). This happens on a full reset (the
	// whole system disk is wiped), when the KUBELET partition is wiped directly, or when KUBELET is
	// directory-backed (under EPHEMERAL) and EPHEMERAL is wiped. A dedicated KUBELET partition is
	// independent of EPHEMERAL and survives an EPHEMERAL-only wipe, preserving the cert.
	kubeletIsGoingToBeReset := false

	if len(resetSpec.SystemPartitionsToWipe) == 0 && len(resetSpec.UserDisksToWipe) == 0 {
		// full reset wipes the entire system disk, including the KUBELET volume
		kubeletIsGoingToBeReset = true
	} else {
		for _, part := range resetSpec.SystemPartitionsToWipe {
			if part.Label == constants.KubeletDataVolumeID {
				kubeletIsGoingToBeReset = true

				break
			}

			if part.Label == constants.EphemeralPartitionLabel && apiSuite.KubeletVolumeIsDirectory(ctx, node) {
				kubeletIsGoingToBeReset = true

				break
			}
		}
	}

	preReset, err := apiSuite.HashKubeletCert(ctx, node)
	apiSuite.Require().NoError(err)

	resp, err := nodeClient.ResetGenericWithResponse(nodeCtx, resetSpec)
	apiSuite.Require().NoError(err)

	actorID := resp.Messages[0].ActorId

	eventCh := make(chan client.EventResult)

	// watch for events
	apiSuite.Require().NoError(nodeClient.EventsWatchV2(nodeCtx, eventCh, client.WithActorID(actorID), client.WithTailEvents(-1)))

	waitTimer := time.NewTimer(5 * time.Minute)
	defer waitTimer.Stop()

waitLoop:
	for {
		select {
		case ev := <-eventCh:
			apiSuite.Require().NoError(ev.Error)

			switch msg := ev.Event.Payload.(type) {
			case *machineapi.SequenceEvent:
				if msg.Error != nil {
					apiSuite.FailNow("reset failed", "%s: %s", msg.Error.Message, msg.Error.Code)
				}
			case *machineapi.PhaseEvent:
				if msg.Action == machineapi.PhaseEvent_START && msg.Phase == "unmountSystem" {
					// about to be reset, break waitLoop
					break waitLoop
				}

				if msg.Action == machineapi.PhaseEvent_STOP {
					apiSuite.T().Logf("reset phase %q finished", msg.Phase)
				}
			}
		case <-waitTimer.C:
			apiSuite.FailNow("timeout waiting for reset to finish")
		case <-ctx.Done():
			apiSuite.FailNow("context canceled")
		}
	}

	// wait for the apid to be shut down
	time.Sleep(10 * time.Second)

	apiSuite.AssertBootIDChanged(nodeCtx, bootIDBefore, node, 3*time.Minute)

	apiSuite.ClearConnectionRefused(ctx, node)

	if runHealthChecks {
		if apiSuite.Cluster != nil {
			// without cluster state we can't do deep checks, but basic reboot test still works
			// NB: using `ctx` here to have client talking to init node by default
			apiSuite.AssertClusterHealthy(ctx)
		}

		postReset, err := apiSuite.HashKubeletCert(ctx, node)
		apiSuite.Require().NoError(err)

		switch {
		case preReset == "":
			// the KUBELET volume was not mounted when the reset was requested (e.g. the node was still
			// booting), so there is nothing to compare the cert against
			apiSuite.T().Log("skipping the kubelet cert check: the cert was not readable before the reset")
		case kubeletIsGoingToBeReset:
			apiSuite.Assert().NotEqual(preReset, postReset, "reset should lead to new kubelet cert being generated")
		default:
			apiSuite.Assert().Equal(preReset, postReset, "kubelet cert should be unchanged (KUBELET volume was not wiped)")
		}
	}
}

// KubeletVolumeIsDirectory reports whether the KUBELET system volume is backed by a directory under
// EPHEMERAL (vs. a dedicated partition) on the node.
func (apiSuite *APISuite) KubeletVolumeIsDirectory(ctx context.Context, node string) bool {
	nodeCtx := client.WithNode(ctx, node)

	volumeStatus, err := safe.StateGetByID[*block.VolumeStatus](nodeCtx, apiSuite.Client.State(), constants.KubeletDataVolumeID)
	apiSuite.Require().NoError(err)

	return volumeStatus.TypedSpec().Type == block.VolumeTypeDirectory
}

// DumpLogs dumps a set of logs from the node.
func (apiSuite *APISuite) DumpLogs(ctx context.Context, node string, service, pattern string) {
	nodeCtx := client.WithNode(ctx, node)

	logsStream, err := apiSuite.Client.Logs(
		nodeCtx,
		constants.SystemContainerdNamespace,
		common.ContainerDriver_CONTAINERD,
		service,
		false,
		-1,
	)
	apiSuite.Require().NoError(err)

	logReader, err := client.ReadStream(logsStream)
	apiSuite.Require().NoError(err)

	defer logReader.Close() //nolint:errcheck

	scanner := bufio.NewScanner(logReader)

	for scanner.Scan() {
		if pattern == "" || strings.Contains(scanner.Text(), pattern) {
			apiSuite.T().Logf("%s (%s): %s", node, service, scanner.Text())
		}
	}

	if err := scanner.Err(); err != nil {
		apiSuite.T().Logf("error reading logs from %s (%s): %v", node, service, err)
	}
}

// ReadFile reads file from the node.
func (apiSuite *APISuite) ReadFile(nodeCtx context.Context, path string) string {
	reader, err := apiSuite.Client.Read(nodeCtx, path)
	apiSuite.Require().NoError(err)

	defer reader.Close() //nolint:errcheck

	body, err := io.ReadAll(reader)
	apiSuite.Require().NoError(err)

	content := strings.TrimSpace(string(body))

	_, err = io.Copy(io.Discard, reader)
	apiSuite.Require().NoError(err)

	apiSuite.Require().NoError(reader.Close())

	return content
}

// ReadCmdline reads cmdline from the node.
func (apiSuite *APISuite) ReadCmdline(nodeCtx context.Context) string {
	return apiSuite.ReadFile(nodeCtx, "/proc/cmdline")
}

// ReadMachineArch reads machine architecture from the node.
func (apiSuite *APISuite) ReadMachineArch(nodeCtx context.Context) string {
	versionResp, err := apiSuite.Client.Version(nodeCtx)
	apiSuite.Require().NoError(err)
	apiSuite.Require().Len(versionResp.GetMessages(), 1)

	return versionResp.GetMessages()[0].GetVersion().GetArch()
}

// TearDownSuite closes Talos API client.
func (apiSuite *APISuite) TearDownSuite() {
	if apiSuite.Client != nil {
		apiSuite.Assert().NoError(apiSuite.Client.Close())
	}
}

// ReadMemTotal returns the node's MemTotal in bytes.
func (apiSuite *APISuite) ReadMemTotal(nodeCtx context.Context) uint64 {
	memory, err := apiSuite.Client.Memory(nodeCtx)
	apiSuite.Require().NoError(err)
	apiSuite.Require().Len(memory.GetMessages(), 1)

	memTotal := memory.GetMessages()[0].GetMeminfo().GetMemtotal() * 1024
	apiSuite.Require().NotZero(memTotal)

	return memTotal
}

// ReadNUMAMemoryCapacity returns the host memory the Talos-owned workload limits are resolved against.
func (apiSuite *APISuite) ReadNUMAMemoryCapacity(nodeCtx context.Context) uint64 {
	topology, err := safe.StateGetByID[*hardware.NUMATopology](nodeCtx, apiSuite.Client.State(), hardware.NUMATopologyID)
	apiSuite.Require().NoError(err)

	capacity := topology.TypedSpec().MemoryTotalBytes()
	apiSuite.Require().NotZero(capacity)

	return capacity
}

// WorkloadMemoryOnePercent returns the bytes one percent of a workload root limit resolves to on the node:
// one percent of the host memory beyond the reservation.
func (apiSuite *APISuite) WorkloadMemoryOnePercent(nodeCtx context.Context) uint64 {
	spec, err := safe.StateGetByID[*runtimeres.WorkloadMemorySpec](nodeCtx, apiSuite.Client.State(), runtimeres.WorkloadMemorySpecID)
	apiSuite.Require().NoError(err)

	onePercent := configconfig.MemoryLimit{Percent: 1}.Resolve(spec.TypedSpec().MemoryCapacity, spec.TypedSpec().MemoryReserved)
	apiSuite.Require().NotZero(onePercent)

	return onePercent
}

// AssertWorkloadRootLimit waits until the root's memory.max is the resolved limit, rounded down to the page size
// by the kernel, and returns the applied limit.
func (apiSuite *APISuite) AssertWorkloadRootLimit(nodeCtx context.Context, root string, limit configconfig.MemoryLimit) uint64 {
	apiSuite.T().Helper()

	// The kernel page size of the node is not exposed; no supported kernel uses pages above 64KiB.
	const maxPageSize = 64 << 10

	var applied uint64

	apiSuite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		spec, err := safe.StateGetByID[*runtimeres.WorkloadMemorySpec](nodeCtx, apiSuite.Client.State(), runtimeres.WorkloadMemorySpecID)
		if !assert.NoError(collect, err) {
			return
		}

		expected := limit.Resolve(spec.TypedSpec().MemoryCapacity, spec.TypedSpec().MemoryReserved)

		applied, err = apiSuite.ReadCgroupUint(nodeCtx, root, "memory.max")
		if assert.NoError(collect, err) {
			assert.LessOrEqual(collect, applied, expected, "%s/memory.max", root)
			assert.Less(collect, expected-min(applied, expected), uint64(maxPageSize), "%s/memory.max", root)
		}
	}, time.Minute, time.Second, "%s should be limited to %s", root, limit)

	return applied
}

// SnapshotWorkloadMemory returns the exact bytes of the node configuration, and a function waiting until the
// Talos-owned workload roots are back to their current limits once that configuration is restored.
func (apiSuite *APISuite) SnapshotWorkloadMemory(nodeCtx context.Context) ([]byte, func(context.Context)) {
	apiSuite.T().Helper()

	original, err := apiSuite.ReadConfigFromNode(nodeCtx)
	apiSuite.Require().NoError(err)

	originalBytes, err := original.Bytes()
	apiSuite.Require().NoError(err)

	roots := []string{constants.CgroupTalosContainersRoot, constants.CgroupVirtualMachines}
	originalMax := make([]string, len(roots))

	for i, root := range roots {
		originalMax[i], err = apiSuite.ReadCgroupFile(nodeCtx, root, "memory.max")
		apiSuite.Require().NoError(err)
	}

	return originalBytes, func(ctx context.Context) {
		for i, root := range roots {
			apiSuite.AssertCgroupFile(ctx, root, "memory.max", originalMax[i])
		}
	}
}

// ReadCgroupFile reads a file of a cgroup named relative to the cgroup root, returning the error
// instead of failing so that it can be polled.
func (apiSuite *APISuite) ReadCgroupFile(nodeCtx context.Context, root, file string) (string, error) {
	reader, err := apiSuite.Client.Read(nodeCtx, filepath.Join(constants.CgroupMountPath, root, file))
	if err != nil {
		return "", err
	}

	body, err := io.ReadAll(reader)
	closeErr := reader.Close()

	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(body)), closeErr
}

// ReadCgroupCounters parses a "key value" cgroup file such as memory.events or cgroup.events.
func (apiSuite *APISuite) ReadCgroupCounters(nodeCtx context.Context, root, file string) (map[string]uint64, error) {
	contents, err := apiSuite.ReadCgroupFile(nodeCtx, root, file)
	if err != nil {
		return nil, err
	}

	counters := map[string]uint64{}

	for line := range strings.Lines(contents) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}

		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse %s/%s line %q: %w", root, file, line, err)
		}

		counters[fields[0]] = value
	}

	return counters, nil
}

// ReadCgroupUint reads a single-integer cgroup file such as memory.current.
func (apiSuite *APISuite) ReadCgroupUint(nodeCtx context.Context, root, file string) (uint64, error) {
	contents, err := apiSuite.ReadCgroupFile(nodeCtx, root, file)
	if err != nil {
		return 0, err
	}

	return strconv.ParseUint(contents, 10, 64)
}

// AssertCgroupFile waits until the cgroup file reads exactly expected.
func (apiSuite *APISuite) AssertCgroupFile(nodeCtx context.Context, root, file, expected string) {
	apiSuite.T().Helper()

	apiSuite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		contents, err := apiSuite.ReadCgroupFile(nodeCtx, root, file)
		if assert.NoError(collect, err) {
			assert.Equal(collect, expected, contents, "%s/%s", root, file)
		}
	}, time.Minute, time.Second, "%s/%s should read %q", root, file, expected)
}

// RequireWorkloadRootIdle skips the test unless the workload root cgroup has no processes and
// returns its current charge, so that a test never squeezes a workload it does not own.
func (apiSuite *APISuite) RequireWorkloadRootIdle(nodeCtx context.Context, root string) uint64 {
	apiSuite.T().Helper()

	events, err := apiSuite.ReadCgroupCounters(nodeCtx, root, "cgroup.events")
	apiSuite.Require().NoError(err)

	if events["populated"] != 0 {
		apiSuite.T().Skipf("workload root %s is populated by a workload this test does not own", root)
	}

	current, err := apiSuite.ReadCgroupUint(nodeCtx, root, "memory.current")
	apiSuite.Require().NoError(err)

	return current
}

// MemoryEvents holds one cgroup's memory.events (hierarchical: includes descendants) and
// memory.events.local (this cgroup's own limit only).
type MemoryEvents struct {
	Hierarchical map[string]uint64
	Local        map[string]uint64
}

// ReadMemoryEvents reads both memory.events files of a cgroup.
func (apiSuite *APISuite) ReadMemoryEvents(nodeCtx context.Context, root string) (MemoryEvents, error) {
	hierarchical, err := apiSuite.ReadCgroupCounters(nodeCtx, root, "memory.events")
	if err != nil {
		return MemoryEvents{}, err
	}

	local, err := apiSuite.ReadCgroupCounters(nodeCtx, root, "memory.events.local")
	if err != nil {
		return MemoryEvents{}, err
	}

	return MemoryEvents{Hierarchical: hierarchical, Local: local}, nil
}

// MemoryEventsSnapshot reads the cumulative memory.events of the given roots, to diff against later.
func (apiSuite *APISuite) MemoryEventsSnapshot(nodeCtx context.Context, roots ...string) map[string]MemoryEvents {
	snapshot := make(map[string]MemoryEvents, len(roots))

	for _, root := range roots {
		events, err := apiSuite.ReadMemoryEvents(nodeCtx, root)
		apiSuite.Require().NoError(err, "read memory events of %s", root)

		snapshot[root] = events
	}

	return snapshot
}

// AssertMemcgOOMKill waits until the root's own memory.max caused an OOM kill in its subtree.
//
// memory.events.local counts only events caused by this cgroup's own limit, so `max` and `oom`
// moving there proves the root limit (not a child's limit, not the host) triggered the killer.
// `oom_kill` is taken hierarchically, as the kernel attributes the kill to the victim's own memcg.
func (apiSuite *APISuite) AssertMemcgOOMKill(nodeCtx context.Context, root string, before MemoryEvents, timeout time.Duration) MemoryEvents {
	apiSuite.T().Helper()

	var after MemoryEvents

	apiSuite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		events, err := apiSuite.ReadMemoryEvents(nodeCtx, root)
		if !assert.NoError(collect, err) {
			return
		}

		if assert.Greater(collect, events.Local["oom"], before.Local["oom"], "%s memory.events.local: %v", root, events.Local) &&
			assert.Greater(collect, events.Hierarchical["oom_kill"], before.Hierarchical["oom_kill"], "%s memory.events: %v", root, events.Hierarchical) {
			after = events
		}
	}, timeout, time.Second, "the %s limit should OOM-kill a task in its subtree", root)

	apiSuite.T().Logf("%s memory.events.local before %v, after %v; memory.events before %v, after %v",
		root, before.Local, after.Local, before.Hierarchical, after.Hierarchical)

	apiSuite.Assert().Greater(after.Local["max"], before.Local["max"], "%s memory.max was never hit", root)

	return after
}

// AssertNoNewOOMKills verifies that the roots unrelated to the test saw no OOM kills since the snapshot.
func (apiSuite *APISuite) AssertNoNewOOMKills(nodeCtx context.Context, before map[string]MemoryEvents, roots ...string) {
	apiSuite.T().Helper()

	for _, root := range roots {
		events, err := apiSuite.ReadMemoryEvents(nodeCtx, root)
		if !apiSuite.Assert().NoError(err, "read memory events of %s", root) {
			continue
		}

		apiSuite.Assert().Equal(before[root].Hierarchical["oom_kill"], events.Hierarchical["oom_kill"], "unrelated root %s saw OOM kills: %v", root, events.Hierarchical)
	}
}

// AssertNoUserspaceOOMSince verifies the Talos userspace OOM handler did not act on the node since
// the given time, i.e. the pressure stayed inside the limited root.
func (apiSuite *APISuite) AssertNoUserspaceOOMSince(nodeCtx context.Context, since time.Time) {
	apiSuite.T().Helper()

	actions, err := safe.StateListAll[*runtimeres.OOMAction](nodeCtx, apiSuite.Client.State())
	if !apiSuite.Assert().NoError(err) {
		return
	}

	for action := range actions.All() {
		apiSuite.Assert().True(action.Metadata().Created().Before(since),
			"userspace OOM handler killed %v at %s", action.TypedSpec().Processes, action.Metadata().Created())
	}
}

// RestoreMachineConfigOnCleanup registers restoring the exact original configuration of the node.
//
// It must be registered before the first apply: a failed assertion must not leave a limit on
// the shared cluster, and the test deadline may have expired by then, hence the fresh context.
// afterRestore, if set, waits for the node to converge back.
func (apiSuite *APISuite) RestoreMachineConfigOnCleanup(node string, originalBytes []byte, afterRestore func(cleanupCtx context.Context)) {
	apiSuite.T().Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cleanupCancel()

		cleanupCtx = client.WithNode(cleanupCtx, node)

		_, applyErr := apiSuite.Client.ApplyConfiguration(cleanupCtx, &machineapi.ApplyConfigurationRequest{
			Data: originalBytes,
			Mode: machineapi.ApplyConfigurationRequest_NO_REBOOT,
		})
		if !apiSuite.Assert().NoError(applyErr, "restore original configuration on node %s", node) {
			return
		}

		if afterRestore != nil {
			afterRestore(cleanupCtx)
		}
	})
}

func mapNodeInfosToInternalIPs(nodes []cluster.NodeInfo) []string {
	ips := make([]string, len(nodes))

	for i, node := range nodes {
		ips[i] = node.InternalIP.String()
	}

	return ips
}
