// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/siderolabs/gen/channel"
	"github.com/siderolabs/gen/xiter"
	"github.com/siderolabs/go-kubernetes/kubernetes/manifests"
	"github.com/siderolabs/go-kubernetes/kubernetes/ssa"
	ssacli "github.com/siderolabs/go-kubernetes/kubernetes/ssa/cli"
	"github.com/siderolabs/go-kubernetes/kubernetes/upgrade"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/tools/cache"

	"github.com/siderolabs/talos/pkg/cluster"
	"github.com/siderolabs/talos/pkg/kubernetes"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config"
	"github.com/siderolabs/talos/pkg/machinery/config/configpatcher"
	"github.com/siderolabs/talos/pkg/machinery/config/generate/stdpatches"
	machinetype "github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
)

// UpgradeProvider are the cluster interfaces required by upgrade process.
type UpgradeProvider interface {
	cluster.ClientProvider
	cluster.K8sProvider
}

// ValidateImageReference validates if the provided string is a valid Docker image reference.
func ValidateImageReference(ref string) error {
	_, err := name.ParseReference(ref)
	if err != nil {
		return fmt.Errorf("invalid image reference: %w", err)
	}

	return nil
}

// Validate checks all image references in the upgrade options.
func (options *UpgradeOptions) Validate() error {
	images := map[string]string{
		"kubelet":            options.KubeletImage,
		"apiserver":          options.APIServerImage,
		"controller-manager": options.ControllerManagerImage,
		"scheduler":          options.SchedulerImage,
		"proxy":              options.ProxyImage,
	}

	for name, image := range images {
		if err := ValidateImageReference(image); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		if options.Path == nil || !strings.Contains(image, "@") {
			continue
		}

		tag, _ := kubernetes.VersionFromImageRef(image)
		if name == kubelet {
			tag = strings.TrimSuffix(tag, extractKubeletVersionSuffix(tag))
		}

		if tag != "v"+options.Path.ToVersion() {
			return fmt.Errorf("%s: pinned image must include the target version tag v%s", name, options.Path.ToVersion())
		}
	}

	return nil
}

// Upgrade the Kubernetes control plane components, manifests, kubelets.
//
//nolint:gocyclo,cyclop
func Upgrade(ctx context.Context, cluster UpgradeProvider, options UpgradeOptions) error {
	if err := options.Validate(); err != nil {
		return fmt.Errorf("invalid upgrade options: %w", err)
	}

	if !options.Path.IsSupported() {
		return fmt.Errorf("unsupported upgrade path %s (from %q to %q)", options.Path, options.Path.FromVersion(), options.Path.ToVersion())
	}

	k8sClient, err := cluster.K8sHelper(ctx)
	if err != nil {
		return fmt.Errorf("error building kubernetes client: %w", err)
	}

	defer k8sClient.Close() //nolint:errcheck

	options.controlPlaneNodes, err = k8sClient.NodeIPs(ctx, machinetype.TypeControlPlane)
	if err != nil {
		return fmt.Errorf("error fetching controlplane nodes: %w", err)
	}

	if len(options.controlPlaneNodes) == 0 {
		return errors.New("no controlplane nodes discovered")
	}

	options.Log("discovered controlplane nodes %q", options.controlPlaneNodes)

	if options.UpgradeKubelet {
		options.workerNodes, err = k8sClient.NodeIPs(ctx, machinetype.TypeWorker)
		if err != nil {
			return fmt.Errorf("error fetching worker nodes: %w", err)
		}

		options.Log("discovered worker nodes %q", options.workerNodes)
	}

	talosClient, err := cluster.Client()
	if err != nil {
		return err
	}

	k8sConfig, err := cluster.K8sRestConfig(ctx)
	if err != nil {
		return err
	}

	minTalosVersion, err := VerifyVersionCompatibility(ctx, talosClient, slices.Concat(options.controlPlaneNodes, options.workerNodes), options.Path.ToVersion(), options.Log)
	if err != nil {
		return err
	}

	upgradeChecks, err := upgrade.NewChecks(options.Path, talosClient.State(), k8sConfig, options.controlPlaneNodes, options.workerNodes, options.Log)
	if err != nil {
		return err
	}

	if err = upgradeChecks.Run(ctx); err != nil {
		return err
	}

	if options.PrePullImages {
		if err = prePullImages(ctx, talosClient, options); err != nil {
			return fmt.Errorf("failed pre-pulling images: %w", err)
		}
	}

	for _, service := range []string{kubeAPIServer, kubeControllerManager, kubeScheduler} {
		if err = upgradeStaticPod(ctx, cluster, options, service); err != nil {
			return fmt.Errorf("failed updating service %q: %w", service, err)
		}
	}

	if err = upgradeKubeProxy(ctx, cluster, options); err != nil {
		return fmt.Errorf("failed updating kube-proxy: %w", err)
	}

	if options.UpgradeKubelet {
		if err = upgradeKubelet(ctx, cluster, options); err != nil {
			return fmt.Errorf("failed upgrading kubelet: %w", err)
		}
	}

	useSSA := minTalosVersion.SupportsSSAManifestSync()

	return PerformManifestsSync(client.WithNode(ctx, options.controlPlaneNodes[0]), cluster, useSSA, options)
}

// A pin already includes the target tag. Keep the original reference for both pulls and patches.
func (options *UpgradeOptions) targetImage(image string) string {
	if strings.Contains(image, "@") {
		return image
	}

	return image + ":v" + options.Path.ToVersion()
}

func prePullImages(ctx context.Context, talosClient *client.Client, options UpgradeOptions) error {
	for _, imageRef := range []string{
		options.targetImage(options.APIServerImage),
		options.targetImage(options.ControllerManagerImage),
		options.targetImage(options.SchedulerImage),
	} {
		for _, node := range options.controlPlaneNodes {
			options.Log(" > %q: pre-pulling %s", node, imageRef)

			//nolint:staticcheck // using legacy method, but should be refactored
			err := talosClient.ImagePull(client.WithNode(ctx, node), common.ContainerdNamespace_NS_CRI, imageRef)
			if err != nil {
				if status.Code(err) == codes.Unimplemented {
					options.Log(" < %q: not implemented, skipping", node)
				} else {
					return fmt.Errorf("error pre-pulling %s on %s: %w", imageRef, node, err)
				}
			}
		}
	}

	if !options.UpgradeKubelet {
		return nil
	}

	for node := range xiter.Concat(slices.Values(options.controlPlaneNodes), slices.Values(options.workerNodes)) {
		kubeletSpec, err := safe.StateGet[*k8s.KubeletSpec](client.WithNode(ctx, node), talosClient.State(), resource.NewMetadata(k8s.NamespaceName, k8s.KubeletSpecType, kubelet, resource.VersionUndefined))
		if err != nil {
			return fmt.Errorf("error fetching kubelet spec on node %s: %w", node, err)
		}

		imageRef := options.targetKubeletImage(kubeletSpec.TypedSpec().Image)

		options.Log(" > %q: pre-pulling %s", node, imageRef)

		//nolint:staticcheck // using legacy method, but should be refactored
		err = talosClient.ImagePull(client.WithNode(ctx, node), common.ContainerdNamespace_NS_SYSTEM, imageRef)
		if err != nil {
			if status.Code(err) == codes.Unimplemented {
				options.Log(" < %q: not implemented, skipping", node)
			} else {
				return fmt.Errorf("error pre-pulling %s on %s: %w", imageRef, node, err)
			}
		}
	}

	return nil
}

func upgradeStaticPod(ctx context.Context, cluster UpgradeProvider, options UpgradeOptions, service string) error {
	options.Log("updating %q to version %q", service, options.Path.ToVersion())

	for _, node := range options.controlPlaneNodes {
		if err := upgradeStaticPodOnNode(ctx, cluster, options, service, node); err != nil {
			return fmt.Errorf("error updating node %q: %w", node, err)
		}
	}

	return nil
}

func upgradeKubeProxy(ctx context.Context, cluster UpgradeProvider, options UpgradeOptions) error {
	options.Log("updating kube-proxy to version %q", options.Path.ToVersion())

	for _, node := range options.controlPlaneNodes {
		options.Log(" > %q: starting update", node)

		if err := patchNodeConfig(ctx, cluster, node, options.EncoderOpt, patchKubeProxy(options)); err != nil {
			return fmt.Errorf("error updating node %q: %w", node, err)
		}
	}

	return nil
}

func patchKubeProxy(
	options UpgradeOptions,
) func(config.Container) (configpatcher.Patch, error) {
	return func(cfg config.Container) (configpatcher.Patch, error) {
		if options.DryRun {
			options.Log(" > skipped in dry-run")

			return nil, nil
		}

		return stdpatches.PreparePatch(stdpatches.WithKubeProxyImage(stdpatches.GuessVersionContractKubeProxy(cfg), options.targetImage(options.ProxyImage)))
	}
}

func controlplaneConfigResourceType(service string) resource.Type {
	switch service {
	case kubeAPIServer:
		return k8s.APIServerConfigType
	case kubeControllerManager:
		return k8s.ControllerManagerConfigType
	case kubeScheduler:
		return k8s.SchedulerConfigType
	}

	panic(fmt.Sprintf("unknown service ID %q", service))
}

var errConfigNotFound = errors.New("service configuration not found")

// watchControlPlaneConfigResource starts a watch on a single control plane component configuration resource,
// returning the watch channel along with the initial state of the resource.
//
// If the resource doesn't exist, errConfigNotFound is returned.
func watchControlPlaneConfigResource(ctx context.Context, c *client.Client, md resource.Metadata) (<-chan state.Event, resource.Resource, context.CancelFunc, error) {
	watchCtx, watchCancel := context.WithCancel(ctx)

	watchCh := make(chan state.Event)

	if err := c.State().Watch(watchCtx, md, watchCh); err != nil {
		watchCancel()

		return nil, nil, nil, fmt.Errorf("error watching service configuration %q: %w", md.ID(), err)
	}

	var ev state.Event

	select {
	case ev = <-watchCh:
	case <-ctx.Done():
		watchCancel()

		return nil, nil, nil, ctx.Err()
	}

	var err error

	switch ev.Type {
	case state.Created:
		return watchCh, ev.Resource, watchCancel, nil
	case state.Destroyed:
		err = errConfigNotFound
	case state.Errored:
		err = fmt.Errorf("error watching service configuration %q: %w", md.ID(), ev.Error)
	case state.Updated, state.Bootstrapped, state.Noop:
		err = fmt.Errorf("unexpected event type: %d", ev.Type)
	}

	watchCancel()

	return nil, nil, nil, err
}

// watchControlPlaneConfig starts a watch on the control plane component configuration resource which the node
// renders the static pod from.
//
// Talos 1.14+ renders the static pod from the "final-" prefixed configuration resource, and stamps the version of
// that resource into the pod annotation, while older versions of Talos use the non-prefixed resource for both.
// The two resources have independent version counters which are free to diverge, so the version compared against
// the pod annotation has to come from the resource the node actually rendered the pod from.
//
// Watch the "final-" resource first, falling back to the non-prefixed one if it doesn't exist. The probe is done
// per node, so a cluster running a mix of Talos versions is handled correctly.
func watchControlPlaneConfig(ctx context.Context, c *client.Client, service string) (<-chan state.Event, resource.Resource, context.CancelFunc, error) {
	resourceType := controlplaneConfigResourceType(service)

	for _, id := range []resource.ID{k8s.FinalPrefix + service, service} {
		watchCh, initialConfig, stopWatch, err := watchControlPlaneConfigResource(ctx, c,
			resource.NewMetadata(k8s.ControlPlaneNamespaceName, resourceType, id, resource.VersionUndefined))

		switch {
		case err == nil:
			return watchCh, initialConfig, stopWatch, nil
		case errors.Is(err, errConfigNotFound):
			// the resource doesn't exist, try the next ID
		default:
			return nil, nil, nil, err
		}
	}

	return nil, nil, nil, fmt.Errorf("configuration for service %q not found", service)
}

//nolint:gocyclo
func upgradeStaticPodOnNode(ctx context.Context, cluster UpgradeProvider, options UpgradeOptions, service, node string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	c, err := cluster.Client()
	if err != nil {
		return fmt.Errorf("error building Talos API client: %w", err)
	}

	ctx = client.WithNode(ctx, node)

	options.Log(" > %q: starting update", node)

	watchCh, initialConfig, stopWatch, err := watchControlPlaneConfig(ctx, c, service)
	if err != nil {
		return err
	}

	defer stopWatch()

	expectedConfigVersion := initialConfig.Metadata().Version()

	skipConfigWait := false

	err = patchNodeConfig(ctx, cluster, node, options.EncoderOpt, upgradeStaticPodPatcher(options, service, initialConfig))
	if err != nil {
		if errors.Is(err, errUpdateSkipped) {
			skipConfigWait = true
		} else {
			return fmt.Errorf("error patching node config: %w", err)
		}
	}

	if options.DryRun {
		return nil
	}

	options.Log(" > %q: machine configuration patched", node)
	options.Log(" > %q: waiting for %s pod update", node, service)

	if !skipConfigWait {
		select {
		case ev := <-watchCh:
			switch ev.Type {
			case state.Updated:
				expectedConfigVersion = ev.Resource.Metadata().Version()
			case state.Errored:
				return fmt.Errorf("error watching service configuration: %w", ev.Error)
			case state.Created, state.Destroyed, state.Bootstrapped, state.Noop:
				return fmt.Errorf("unexpected event type: %d", ev.Type)
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	if err = checkPodStatus(ctx, cluster, options, service, node, expectedConfigVersion); err != nil {
		return err
	}

	options.Log(" < %q: successfully updated", node)

	return nil
}

var errUpdateSkipped = errors.New("update skipped")

func staticPodImage(logUpdate func(oldImage string), imageName, containerImage string, options UpgradeOptions) (string, error) {
	image := options.targetImage(imageName)

	if containerImage == image {
		return "", errUpdateSkipped
	}

	logUpdate(containerImage)

	if options.DryRun {
		return "", errUpdateSkipped
	}

	return image, nil
}

//nolint:gocyclo
func upgradeStaticPodPatcher(
	options UpgradeOptions, service string, configResource resource.Resource,
) func(config.Container) (configpatcher.Patch, error) {
	return func(cfg config.Container) (configpatcher.Patch, error) {
		var configImage string

		switch r := configResource.(type) {
		case *k8s.APIServerConfig:
			configImage = r.TypedSpec().Image
		case *k8s.ControllerManagerConfig:
			configImage = r.TypedSpec().Image
		case *k8s.SchedulerConfig:
			configImage = r.TypedSpec().Image
		default:
			return nil, fmt.Errorf("unsupported service config %T", configResource)
		}

		logUpdate := func(oldImage string) {
			oldVersion, _ := kubernetes.VersionFromImageRef(oldImage)

			if oldVersion == "" {
				oldVersion = options.Path.FromVersion()
			}

			oldVersion = strings.TrimLeft(oldVersion, "v")

			options.Log(" > update %s: %s -> %s", service, oldVersion, options.Path.ToVersion())

			if options.DryRun {
				options.Log(" > skipped in dry-run")
			}
		}

		switch service {
		case kubeAPIServer:
			image, err := staticPodImage(logUpdate,
				options.APIServerImage,
				configImage,
				options)
			if err != nil {
				return nil, err
			}

			return stdpatches.PreparePatch(stdpatches.WithKubeAPIServerImage(stdpatches.GuessVersionContractKubeAPIServer(cfg), image))
		case kubeControllerManager:
			image, err := staticPodImage(logUpdate,
				options.ControllerManagerImage,
				configImage,
				options)
			if err != nil {
				return nil, err
			}

			return stdpatches.PreparePatch(stdpatches.WithKubeControllerManagerImage(stdpatches.GuessVersionContractKubeControllerManager(cfg), image))
		case kubeScheduler:
			image, err := staticPodImage(logUpdate,
				options.SchedulerImage,
				configImage,
				options)
			if err != nil {
				return nil, err
			}

			return stdpatches.PreparePatch(stdpatches.WithKubeSchedulerImage(stdpatches.GuessVersionContractKubeScheduler(cfg), image))
		default:
			return nil, fmt.Errorf("unsupported service %q", service)
		}
	}
}

// PerformManifestsSync performs manifests sync from Talos manifest list to Kubernetes.
//
// The context passed should be tied to a single Talos controlplane node.
func PerformManifestsSync(
	ctx context.Context,
	cluster UpgradeProvider,
	useSSA bool,
	options UpgradeOptions,
) error {
	objects, err := getManifests(ctx, cluster)
	if err != nil {
		return err
	}

	// Use server-side apply for Talos versions >= v1.13.0
	if useSSA {
		return syncManifestsSSA(ctx, objects, cluster, options)
	}

	return syncManifests(ctx, objects, cluster, options)
}

func getManifests(ctx context.Context, cluster UpgradeProvider) ([]*unstructured.Unstructured, error) {
	talosclient, err := cluster.Client()
	if err != nil {
		return nil, err
	}

	defer cluster.Close() //nolint:errcheck

	return manifests.GetBootstrapManifests(ctx, talosclient.State(), nil)
}

// syncManifests is the legacy non SSA manifests sync function.
// It should be removed once Talos v1.12 is no longer supported.
func syncManifests(ctx context.Context, objects []*unstructured.Unstructured, cluster UpgradeProvider, options UpgradeOptions) error {
	config, err := cluster.K8sRestConfig(ctx)
	if err != nil {
		return err
	}

	return manifests.SyncWithLog(ctx, objects, config, options.DryRun, options.Log)
}

//nolint:gocyclo
func syncManifestsSSA(ctx context.Context, objects []*unstructured.Unstructured, cluster UpgradeProvider, options UpgradeOptions) error {
	config, err := cluster.K8sRestConfig(ctx)
	if err != nil {
		return err
	}

	updatingManifestsLogline := "updating manifests"
	if options.DryRun {
		updatingManifestsLogline += " (dry run)"
	}

	options.Log("%s", updatingManifestsLogline)

	manager, err := ssa.NewManager(
		ctx, config,
		constants.KubernetesFieldManagerName,
		constants.KubernetesInventoryNamespace,
		constants.KubernetesBootstrapManifestsInventoryName,
	)
	if err != nil {
		return fmt.Errorf("error creating SSA manager: %w", err)
	}

	defer manager.Close()

	if options.DryRun {
		// only do the diff in dry-run mode
		changes, err := manager.Diff(ctx, objects, ssa.DiffOptions{
			NoPrune:         options.NoPrune,
			InventoryPolicy: options.InventoryPolicy,
		})
		if err != nil {
			return fmt.Errorf("error diffing manifests: %w", err)
		}

		for _, change := range changes {
			options.Log(" < %s %s", change.Action, change.Subject)

			if change.Diff != "" {
				options.Log("%s", change.Diff)
			}
		}

		return nil
	}

	changes, err := manager.Apply(ctx, objects, ssa.ApplyOptions{
		InventoryPolicy: options.InventoryPolicy,
		WaitTimeout:     options.ReconcileTimeout,
		NoPrune:         options.NoPrune,
		Force:           options.ForceManifests,
		CustomStageKinds: map[schema.GroupKind]struct{}{
			// perform sync for configmaps/secrets before e.g. deployments/daemonsets,
			// as there is a common pattern of linking them via a label/annotation checksum,
			// to ensure that the dependent resources are reconciled after the configmap/secret is updated.
			schema.ParseGroupKind("ConfigMap"): {},
			schema.ParseGroupKind("Secret"):    {},
		},
	})
	if err != nil {
		return fmt.Errorf("error applying manifests: %w", err)
	}

	ssacli.LogApplyResults(ctx, changes, manager, options.Log)

	if options.SkipManifestWait {
		options.Log("skipping waiting for manifest reconciliation")

		return nil
	}

	waitOptions := ssa.WaitOptions{
		Interval: 2 * time.Second,
		Timeout:  options.ReconcileTimeout,
		FailFast: true,
	}

	return ssacli.Wait(ctx, changes, options.Log, manager, waitOptions)
}

//nolint:gocyclo
func checkPodStatus(ctx context.Context, cluster UpgradeProvider, options UpgradeOptions, service, node string, configVersion resource.Version) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	k8sClient, err := cluster.K8sHelper(ctx)
	if err != nil {
		return fmt.Errorf("error building kubernetes client: %w", err)
	}

	defer k8sClient.Close() //nolint:errcheck

	informerFactory := informers.NewSharedInformerFactoryWithOptions(
		k8sClient, 10*time.Second,
		informers.WithNamespace(namespace),
		informers.WithTweakListOptions(func(options *metav1.ListOptions) {
			options.LabelSelector = fmt.Sprintf("k8s-app = %s", service)
		}),
	)

	notifyCh := make(chan *corev1.Pod)

	informer := informerFactory.Core().V1().Pods().Informer()

	if err := informer.SetWatchErrorHandler(func(r *cache.Reflector, err error) {
		options.Log("kubernetes endpoint watch error: %s", err)
	}); err != nil {
		return fmt.Errorf("error setting watch error handler: %w", err)
	}

	if _, err := informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    func(obj any) { channel.SendWithContext(ctx, notifyCh, obj.(*corev1.Pod)) },
		DeleteFunc: func(_ any) {},
		UpdateFunc: func(_, obj any) { channel.SendWithContext(ctx, notifyCh, obj.(*corev1.Pod)) },
	}); err != nil {
		return fmt.Errorf("error adding watch event handler: %w", err)
	}

	informerFactory.Start(ctx.Done())

	defer func() {
		cancel()
		informerFactory.Shutdown()
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case pod := <-notifyCh:
			if pod.Status.HostIP != node {
				continue
			}

			podConfigVersion, err := resource.ParseVersion(pod.Annotations[constants.AnnotationStaticPodConfigVersion])
			if err != nil || podConfigVersion.Value() < configVersion.Value() {
				// the config version is a monotonically growing counter, so the pod is up-to-date as soon as it
				// reaches the expected version: an unrelated config change might have bumped it even further
				// while the pod was being updated.
				options.Log(" > %q: %s: waiting, config version mismatch: got %q, expected %q", node, service, pod.Annotations[constants.AnnotationStaticPodConfigVersion], configVersion)

				continue
			}

			ready := false

			for _, condition := range pod.Status.Conditions {
				if condition.Type != corev1.PodReady {
					continue
				}

				if condition.Status == corev1.ConditionTrue {
					ready = true

					break
				}
			}

			if !ready {
				options.Log(" > %q: %s: pod is not ready, waiting", node, service)

				continue
			}

			return nil
		}
	}
}
