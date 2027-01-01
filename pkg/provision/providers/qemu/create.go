// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package qemu

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/provision"
	"github.com/siderolabs/talos/pkg/provision/providers/qemu/internal/numa"
	"github.com/siderolabs/talos/pkg/provision/providers/vm"
)

// Create Talos cluster as a set of qemu VMs.
//
//nolint:gocyclo,cyclop
func (p *provisioner) Create(ctx context.Context, request provision.ClusterRequest, opts ...provision.Option) (provision.Cluster, error) {
	options := provision.DefaultOptions()

	for _, opt := range opts {
		if err := opt(&options); err != nil {
			return nil, err
		}
	}

	bootMedia := LaunchConfig{
		ISOPath:         request.ISOPath,
		USBPath:         request.USBPath,
		UKIPath:         request.UKIPath,
		KernelImagePath: request.KernelPath,
	}

	if options.TPM2PPIEnabled && (!options.TPM2Enabled || !bootMedia.tpm2PPIBootMediaSupported()) {
		return nil, errors.New("TPM 2.0 PPI support requires TPM 2.0 emulation, and an ISO or no direct kernel, UKI or USB boot")
	}

	for _, node := range request.Nodes {
		if err := numa.Validate(options.NUMANodes, nodeVCPUCount(node.NanoCPUs), node.Memory/1024/1024); err != nil {
			return nil, fmt.Errorf("node %s: %w", node.Name, err)
		}
	}

	arch := Arch(options.TargetArch)
	if err := arch.Valid(); err != nil {
		return nil, err
	}

	if err := p.preflightChecks(ctx, request, options, arch); err != nil {
		return nil, err
	}

	statePath := filepath.Join(request.StateDirectory, request.Name)

	fmt.Fprintf(options.LogWriter, "creating state directory in %q\n", statePath)

	state, err := provision.NewState(
		statePath,
		p.Name,
		request.Name,
	)
	if err != nil {
		return nil, err
	}

	if options.SiderolinkEnabled {
		fmt.Fprintln(options.LogWriter, "creating siderolink agent")

		if err = p.CreateSiderolinkAgent(state, request); err != nil {
			return nil, err
		}

		fmt.Fprintln(options.LogWriter, "created siderolink agent")
	}

	fmt.Fprintln(options.LogWriter, "creating network", request.Network.Name)

	if err = p.CreateNetwork(ctx, state, request.Network, options); err != nil {
		return nil, fmt.Errorf("unable to provision CNI network: %w", err)
	}

	if options.NFSEnabled {
		fmt.Fprintln(options.LogWriter, "creating NFS server")

		if err = p.CreateNFS(state, request); err != nil {
			return nil, fmt.Errorf("error creating NFS server: %w", err)
		}
	}

	fmt.Fprintln(options.LogWriter, "creating load balancer")

	if err = p.CreateLoadBalancer(state, request); err != nil {
		return nil, fmt.Errorf("error creating loadbalancer: %w", err)
	}

	fmt.Fprintln(options.LogWriter, "creating dnsd")

	if err = p.CreateDNSd(state, request); err != nil {
		return nil, fmt.Errorf("error creating dnsd: %w", err)
	}

	if hasVirtiofsDisk(request.Nodes.WorkerNodes()) {
		virtiofsdBin, err := p.FindVirtiofsd()
		if err != nil {
			return nil, fmt.Errorf("virtiofsd lookup: %w", err)
		}

		if virtiofsdBin != "" {
			fmt.Fprintln(options.LogWriter, "creating virtiofsd using", virtiofsdBin)

			if err = p.CreateVirtiofsd(state, request, virtiofsdBin); err != nil {
				return nil, fmt.Errorf("error creating virtiofsd: %w", err)
			}
		} else {
			fmt.Fprintln(options.LogWriter, "virtiofsd not found, skipping")
		}
	}

	if request.Network.ImageCachePath != "" {
		fmt.Fprintln(options.LogWriter, "creating image cache")

		if err = p.CreateImageCache(state, request); err != nil {
			return nil, fmt.Errorf("error creating image cache: %w", err)
		}
	}

	if options.KMSEndpoint != "" {
		fmt.Fprintln(options.LogWriter, "creating KMS server")

		if err = p.CreateKMS(state, request, options); err != nil {
			return nil, fmt.Errorf("error creating KMS server: %w", err)
		}
	}

	if options.LLDPEnabled {
		fmt.Fprintln(options.LogWriter, "creating LLDP test advertiser")

		if err = p.CreateLLDP(state, request); err != nil {
			return nil, fmt.Errorf("error creating LLDP test advertiser: %w", err)
		}
	}

	if options.BGPEnabled {
		fmt.Fprintln(options.LogWriter, "creating BGP fabric peer")

		if err = p.CreateBGP(state, request, options); err != nil {
			return nil, fmt.Errorf("error creating BGP fabric peer: %w", err)
		}
	}

	if options.JSONLogsEndpoint != "" {
		fmt.Fprintln(options.LogWriter, "creating JSON logs server")

		if err = p.CreateJSONLogs(state, request, options); err != nil {
			return nil, fmt.Errorf("error creating JSON logs server: %w", err)
		}
	}

	if err = vm.DumpExtraIPAMRecords(statePath, request.Network); err != nil {
		return nil, err
	}

	var nodeInfo []provision.NodeInfo //nolint:prealloc // this is created by p.createNodes

	fmt.Fprintln(options.LogWriter, "creating controlplane nodes")

	if nodeInfo, err = p.createNodes(ctx, state, request, request.Nodes.ControlPlaneNodes(), &options); err != nil {
		return nil, err
	}

	// On darwin the bridge already exists here: CreateNetwork brought it up and holds it open for the
	// network lifetime, so the dhcpd finds it regardless of node creation order.
	fmt.Fprintln(options.LogWriter, "creating dhcpd")

	if err = p.CreateDHCPd(ctx, state, request); err != nil {
		return nil, fmt.Errorf("error creating dhcpd: %w", err)
	}

	fmt.Fprintln(options.LogWriter, "creating worker nodes")

	var workerNodeInfo []provision.NodeInfo

	if workerNodeInfo, err = p.createNodes(ctx, state, request, request.Nodes.WorkerNodes(), &options); err != nil {
		return nil, err
	}

	var pxeNodeInfo []provision.NodeInfo

	pxeNodes := request.Nodes.PXENodes()
	if len(pxeNodes) > 0 {
		fmt.Fprintln(options.LogWriter, "creating PXE nodes")

		if pxeNodeInfo, err = p.createNodes(ctx, state, request, pxeNodes, &options); err != nil {
			return nil, err
		}
	}

	nodeInfo = append(nodeInfo, workerNodeInfo...)

	lbPort := constants.DefaultControlPlanePort

	if len(request.Network.LoadBalancerPorts) > 0 {
		lbPort = request.Network.LoadBalancerPorts[0]
	}

	state.ClusterInfo = provision.ClusterInfo{
		ClusterName: request.Name,
		Network: provision.NetworkInfo{
			Name:              request.Network.Name,
			CIDRs:             request.Network.CIDRs,
			NoMasqueradeCIDRs: request.Network.NoMasqueradeCIDRs,
			GatewayAddrs:      request.Network.GatewayAddrs,
			MTU:               request.Network.MTU,
			ExtraDHCPRecords:  request.Network.ExtraDHCPRecords,
		},
		Nodes:              nodeInfo,
		ExtraNodes:         pxeNodeInfo,
		KubernetesEndpoint: p.GetExternalKubernetesControlPlaneEndpoint(request.Network, lbPort),
	}

	if err := state.Save(); err != nil {
		return nil, err
	}

	return state, nil
}

func hasVirtiofsDisk(nodes []provision.NodeRequest) bool {
	for _, node := range nodes {
		for _, disk := range node.Disks {
			if disk.Driver == "virtiofs" {
				return true
			}
		}
	}

	return false
}
