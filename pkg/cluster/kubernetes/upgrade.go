// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package kubernetes

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/distribution/reference"
	"github.com/siderolabs/go-kubernetes/kubernetes/ssa"
	"github.com/siderolabs/go-kubernetes/kubernetes/upgrade"

	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
)

const (
	namespace = "kube-system"

	kubeAPIServer         = "kube-apiserver"
	kubeControllerManager = "kube-controller-manager"
	kubeScheduler         = "kube-scheduler"
	kubeProxy             = "kube-proxy"
)

// UpgradeOptions represents Kubernetes control plane upgrade settings.
//
// For each component set either Image (repository only) or ImageRef (an
// exact reference tagged with the target version, optionally with a digest).
// An explicit KubeletImageRef applies to all nodes, regardless of variant.
type UpgradeOptions struct {
	Path *upgrade.Path

	DryRun               bool
	ControlPlaneEndpoint string
	LogOutput            io.Writer
	PrePullImages        bool
	UpgradeKubelet       bool
	EncoderOpt           encoder.Option

	KubeletImage           string
	APIServerImage         string
	ControllerManagerImage string
	SchedulerImage         string
	ProxyImage             string

	KubeletImageRef           string
	APIServerImageRef         string
	ControllerManagerImageRef string
	SchedulerImageRef         string
	ProxyImageRef             string

	NoPrune          bool
	ForceManifests   bool
	ReconcileTimeout time.Duration
	InventoryPolicy  ssa.InventoryPolicy
	SkipManifestWait bool

	images            map[string]imageTarget
	controlPlaneNodes []string
	workerNodes       []string
}

// Log writes the line to logger or to stdout if no logger was provided.
func (options *UpgradeOptions) Log(line string, args ...any) {
	if options.LogOutput != nil {
		fmt.Fprintf(options.LogOutput, line, args...) //nolint:errcheck

		return
	}

	fmt.Printf(line+"\n", args...)
}

// A literal reference is used unchanged. Only repositories inherit node-specific
// kubelet variants and existing pins.
type imageTarget struct {
	value      string
	repository string
}

// Validate checks and prepares the image targets for the upgrade.
func (options *UpgradeOptions) Validate() error {
	options.images = make(map[string]imageTarget)

	for _, input := range []struct {
		service, repository, ref string
	}{
		{kubelet, options.KubeletImage, options.KubeletImageRef},
		{kubeAPIServer, options.APIServerImage, options.APIServerImageRef},
		{kubeControllerManager, options.ControllerManagerImage, options.ControllerManagerImageRef},
		{kubeScheduler, options.SchedulerImage, options.SchedulerImageRef},
		{kubeProxy, options.ProxyImage, options.ProxyImageRef},
	} {
		target, err := parseImageTarget(input.service, input.repository, input.ref, options.Path)
		if err != nil {
			return fmt.Errorf("%s: %w", input.service, err)
		}

		options.images[input.service] = target
	}

	return nil
}

func parseImageTarget(service, repository, ref string, path *upgrade.Path) (imageTarget, error) {
	if repository != "" && ref != "" {
		return imageTarget{}, errors.New("image repository and image reference are mutually exclusive")
	}

	parsed, err := reference.ParseNormalizedNamed(cmp.Or(repository, ref))
	if err != nil {
		return imageTarget{}, fmt.Errorf("invalid image reference: %w", err)
	}

	if repository != "" {
		if !reference.IsNameOnly(parsed) {
			return imageTarget{}, errors.New("image repository cannot include a tag or digest, use the image reference option instead")
		}

		return imageTarget{value: repository, repository: parsed.Name()}, nil
	}

	if path == nil {
		return imageTarget{}, errors.New("image reference requires a target version")
	}

	var tag string

	if tagged, ok := parsed.(reference.Tagged); ok {
		tag = tagged.Tag()
	}

	if service == kubelet {
		tag = strings.TrimSuffix(tag, extractKubeletVersionSuffix(tag))
	}

	if tag != "v"+path.ToVersion() {
		return imageTarget{}, fmt.Errorf("image reference must include the target version tag v%s", path.ToVersion())
	}

	return imageTarget{value: ref}, nil
}

func (options *UpgradeOptions) targetImage(service, current string) string {
	target := options.images[service]
	if target.repository == "" {
		return target.value
	}

	tag := "v" + options.Path.ToVersion()

	parsed, err := reference.ParseNormalizedNamed(current)
	if err != nil {
		return target.value + ":" + tag
	}

	if tagged, ok := parsed.(reference.Tagged); ok {
		if service == kubelet {
			tag += extractKubeletVersionSuffix(tagged.Tag())
		}

		if _, pinned := parsed.(reference.Digested); pinned && parsed.Name() == target.repository && tagged.Tag() == tag {
			return current
		}
	}

	return target.value + ":" + tag
}

func (options *UpgradeOptions) imageForPatch(service, current string) (string, error) {
	image := options.targetImage(service, current)
	if image == current {
		options.Log(" > keeping %s image %s", service, current)

		return "", errUpdateSkipped
	}

	options.Log(" > update %s: %s -> %s", service, current, image)

	if options.DryRun {
		options.Log(" > skipped in dry-run")

		return "", errUpdateSkipped
	}

	return image, nil
}
