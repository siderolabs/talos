// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cri

import (
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/internal/registry"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
)

//docgen:jsonschema

// ImagePullConfigKind is the ImagePullConfig configuration document kind.
const ImagePullConfigKind = "ImagePullConfig"

func init() {
	registry.Register(ImagePullConfigKind, func(version string) config.Document {
		switch version {
		case "v1alpha1": //nolint:goconst
			return &ImagePullConfigV1Alpha1{}
		default:
			return nil
		}
	})
}

// Check interfaces.
var (
	_ config.ImagePullConfig = &ImagePullConfigV1Alpha1{}
)

// ImagePullConfigV1Alpha1 configures image pulls done by Talos.
//
//	description: |
//	  ImagePullConfig applies to the images pulled by Talos itself (e.g. etcd, kubelet, installer,
//	  Talos containers, and images pulled via the Talos API), and to image signature verification.
//
//	  It doesn't apply to the images pulled by CRI (Kubernetes pods).
//	examples:
//	  - value: exampleImagePullConfigV1Alpha1()
//	alias: ImagePullConfig
//	schemaRoot: true
//	schemaMeta: v1alpha1/ImagePullConfig
type ImagePullConfigV1Alpha1 struct {
	meta.Meta `yaml:",inline"`

	//   description: |
	//     Enforce the destination policy on the requests sent during image pulls.
	//
	//     The policy restricts where a registry can send Talos to with redirects, token realms and
	//     layer URLs: only public IPs, and IPs of the same class (e.g. private) as the registry
	//     endpoint itself are allowed, and HTTPS can't be downgraded to HTTP.
	//
	//     If set to `false`, the requests which violate the policy are allowed, and a warning is logged.
	//
	//     Defaults to `true`.
	ConfigEnforceDestinationPolicy *bool `yaml:"enforceDestinationPolicy,omitempty"`
}

// NewImagePullConfigV1Alpha1 creates a new ImagePullConfig config document.
func NewImagePullConfigV1Alpha1() *ImagePullConfigV1Alpha1 {
	return &ImagePullConfigV1Alpha1{
		MetaKind:       ImagePullConfigKind,
		MetaAPIVersion: "v1alpha1",
	}
}

func exampleImagePullConfigV1Alpha1() *ImagePullConfigV1Alpha1 {
	cfg := NewImagePullConfigV1Alpha1()
	cfg.ConfigEnforceDestinationPolicy = new(false)

	return cfg
}

// Clone implements config.Document interface.
func (s *ImagePullConfigV1Alpha1) Clone() config.Document {
	return s.DeepCopy()
}

// ImagePullConfigSignal implements config.ImagePullConfig interface.
func (s *ImagePullConfigV1Alpha1) ImagePullConfigSignal() {}

// EnforceDestinationPolicy implements config.ImagePullConfig interface.
func (s *ImagePullConfigV1Alpha1) EnforceDestinationPolicy() bool {
	// enforce by default
	return s.ConfigEnforceDestinationPolicy == nil || *s.ConfigEnforceDestinationPolicy
}
