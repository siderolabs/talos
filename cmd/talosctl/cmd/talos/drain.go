// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	drainpkg "github.com/siderolabs/talos/cmd/talosctl/cmd/talos/drain"
	"github.com/siderolabs/talos/cmd/talosctl/pkg/talos/global"
	"github.com/siderolabs/talos/cmd/talosctl/pkg/talos/kubeclient"
	"github.com/siderolabs/talos/cmd/talosctl/pkg/talos/nodedrain"
	"github.com/siderolabs/talos/pkg/reporter"
)

// nodeUpdate carries a progress update from a per-node goroutine to the
// aggregator goroutine that owns the ProgressWriter + Reporter.
type nodeUpdate struct {
	node   string
	update reporter.Update
}

// drainNodes runs Phase 1: resolves the Kubernetes node name for each Talos node
// and performs cordon + drain on all of them in parallel.
//
// Nodes which don't run Kubernetes (or don't register with it) are skipped. If no node
// needs draining, the Kubernetes client is not created at all.
//
// It returns a map of talosIP -> k8sNodeName for use in the uncordon phase.
func drainNodes(ctx context.Context, clientFactory *global.ClientFactory, k8sEndpoint string, drainTimeout time.Duration, rep *reporter.Reporter) (map[string]string, error) {
	k8sNames, err := resolveKubernetesNodeNames(ctx, clientFactory, rep)
	if err != nil {
		return nil, err
	}

	if len(k8sNames) == 0 {
		return k8sNames, nil
	}

	// For kubeconfig - build a random endpoint client (to go to the controlplane).
	c, err := clientFactory.BuildRandomEndpointClient(ctx)
	if err != nil {
		return nil, err
	}

	// Fetch kubeconfig once - it is cluster-global, not node-specific.
	clientset, err := kubeclient.FromTalosClient(ctx, c, kubeclient.WithEndpoint(k8sEndpoint))
	if err != nil {
		return nil, fmt.Errorf("error creating Kubernetes client for drain: %w", err)
	}

	// Channel for per-node progress updates -> single aggregator goroutine.
	updateCh := make(chan nodeUpdate)

	var eg errgroup.Group

	// Aggregator goroutine: reads from updateCh, updates ProgressWriter, prints.
	// It exits when updateCh is closed (after all workers finish).
	aggregatorDone := make(chan struct{})

	go func() {
		defer close(aggregatorDone)

		var w drainpkg.ProgressWriter

		for upd := range updateCh {
			w.UpdateNode(upd.node, upd.update.Message, upd.update.Status)
			w.PrintProgress(rep)
		}
	}()

	// Launch a goroutine per node.
	for _, k8sNodeName := range k8sNames {
		eg.Go(func() error {
			// reportFn sends progress through the channel to the aggregator.
			reportFn := func(upd reporter.Update) {
				updateCh <- nodeUpdate{node: k8sNodeName, update: upd}
			}

			return nodedrain.CordonAndDrain(ctx, clientset, k8sNodeName, nodedrain.Options{
				DrainTimeout: drainTimeout,
			}, reportFn)
		})
	}

	err = eg.Wait()

	close(updateCh)

	<-aggregatorDone

	if err != nil {
		return nil, err
	}

	return k8sNames, nil
}

// resolveKubernetesNodeNames resolves the Kubernetes node name for each Talos node in parallel.
//
// Nodes which are not registered in Kubernetes are reported and left out of the result.
func resolveKubernetesNodeNames(ctx context.Context, clientFactory *global.ClientFactory, rep *reporter.Reporter) (map[string]string, error) {
	var (
		mu       sync.Mutex
		k8sNames = make(map[string]string, len(clientFactory.Nodes()))
		skipped  []string
		eg       errgroup.Group
	)

	for _, node := range clientFactory.Nodes() {
		eg.Go(func() error {
			ctx, c, err := clientFactory.BuildClient(ctx, node)
			if err != nil {
				return fmt.Errorf("error building client for node %s: %w", node, err)
			}

			k8sNodeName, err := nodedrain.GetKubernetesNodeName(ctx, c)
			if err != nil {
				return fmt.Errorf("error resolving Kubernetes node name for %s: %w", node, err)
			}

			mu.Lock()
			defer mu.Unlock()

			if k8sNodeName != "" {
				k8sNames[node] = k8sNodeName
			} else {
				skipped = append(skipped, node)
			}

			return nil
		})
	}

	if err := eg.Wait(); err != nil {
		return nil, err
	}

	if len(skipped) > 0 {
		slices.Sort(skipped)

		var w drainpkg.ProgressWriter

		for _, node := range skipped {
			w.UpdateNode(node, fmt.Sprintf("%s: node is not registered in Kubernetes, skipping drain", node), reporter.StatusSucceeded)
		}

		w.PrintProgress(rep)
	}

	return k8sNames, nil
}

// uncordonNodes runs Phase 3: waits for each Kubernetes node to become Ready,
// then uncordons all of them in parallel.
//
// nodeNames maps talosIP -> k8sNodeName (produced by drainNodes).
func uncordonNodes(
	ctx context.Context, clientFactory *global.ClientFactory, k8sEndpoint string, nodeNames map[string]string, timeout time.Duration, rep *reporter.Reporter,
) error {
	// Nothing was drained (e.g. Kubernetes is not configured on any of the nodes).
	if len(nodeNames) == 0 {
		return nil
	}

	// For kubeconfig - build a random endpoint client (to go to the controlplane).
	c, err := clientFactory.BuildRandomEndpointClient(ctx)
	if err != nil {
		return err
	}

	// Fetch a fresh kubeconfig (the previous connection may be stale after reboot).
	// The context has no "nodes" metadata (called from WithClientAndNodes), so the
	// request routes to the endpoint which is a control-plane node by convention.
	clientset, err := kubeclient.FromTalosClient(ctx, c, kubeclient.WithEndpoint(k8sEndpoint))
	if err != nil {
		return fmt.Errorf("error creating Kubernetes client for uncordon: %w", err)
	}

	updateCh := make(chan nodeUpdate)

	var eg errgroup.Group

	aggregatorDone := make(chan struct{})

	go func() {
		defer close(aggregatorDone)

		var w drainpkg.ProgressWriter

		for upd := range updateCh {
			w.UpdateNode(upd.node, upd.update.Message, upd.update.Status)
			w.PrintProgress(rep)
		}
	}()

	for _, k8sNodeName := range nodeNames {
		eg.Go(func() error {
			reportFn := func(upd reporter.Update) {
				updateCh <- nodeUpdate{node: k8sNodeName, update: upd}
			}

			reportFn(reporter.Update{
				Message: fmt.Sprintf("%s: waiting for node to become Ready", k8sNodeName),
				Status:  reporter.StatusRunning,
			})

			if waitErr := nodedrain.WaitForNodeReady(ctx, clientset, k8sNodeName, timeout); waitErr != nil {
				return fmt.Errorf("error waiting for node %q to become Ready: %w", k8sNodeName, waitErr)
			}

			return nodedrain.Uncordon(ctx, clientset, k8sNodeName, reportFn)
		})
	}

	err = eg.Wait()

	close(updateCh)

	<-aggregatorDone

	return err
}
