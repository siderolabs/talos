// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package profile contains definition of the image generation profile.
package profile

import (
	"errors"
	"io"
	"strings"

	"github.com/siderolabs/gen/xerrors"
	"github.com/siderolabs/go-pointer"
	"go.yaml.in/yaml/v4"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/imager/quirks"
	"github.com/siderolabs/talos/pkg/machinery/overlay"
)

//go:generate go tool github.com/siderolabs/deep-copy -type Profile -type SecureBootAssets -header-file ../../../hack/boilerplate.txt -o deep_copy.generated.go .

//go:generate go tool github.com/dmarkham/enumer -type OutputKind,OutFormat,DiskFormat,SDBootEnrollKeys -linecomment -text

// Profile describes image generation result.
type Profile struct {
	// BaseProfileName is the profile name to inherit from.
	BaseProfileName string `yaml:"baseProfileName,omitempty"`
	// Architecture of the image: amd64 or arm64.
	Arch string `yaml:"arch"`
	// Platform name of the image: qemu, aws, gcp, etc.
	Platform string `yaml:"platform"`
	// SecureBoot enables SecureBoot (only for UEFI build).
	SecureBoot *bool `yaml:"secureboot"`
	// Name of Talos.
	//
	// Defaults to version.Name if not set, but can be overridden for custom builds.
	Name string `yaml:"name,omitempty"`
	// Version of Talos.
	// Version is Talos version.
	Version string `yaml:"version"`
	// Various customizations than can be applied to the image.
	Customization CustomizationProfile `yaml:"customization,omitempty"`

	// Input describes inputs for image generation.
	Input Input `yaml:"input"`
	// Overlay describes overlay options for image generation.
	Overlay *OverlayOptions `yaml:"overlay,omitempty"`
	// Output describes image generation result.
	Output Output `yaml:"output"`
}

// Exit-code tags for profile validation failures.
//
//nolint:revive
type (
	InvalidInputTag struct{}
	UnsupportedTag  struct{}
)

// OverlayOptions describes overlay options for image generation.
type OverlayOptions struct {
	// Name of the overlay installer, defaults to `default` if not set.
	Name string `yaml:"name"`
	// Image to use for the overlay.
	Image ContainerAsset `yaml:"image"`
	// Options for the overlay.
	overlay.ExtraOptions `yaml:"options,omitempty"` //nolint:embeddedstructfieldcheck
}

// SecureBootEnabled derefences SecureBoot.
func (p *Profile) SecureBootEnabled() bool {
	return pointer.SafeDeref(p.SecureBoot)
}

// Validate the profile.
//
//nolint:gocyclo,cyclop
func (p *Profile) Validate() error {
	if p.Arch != constants.ArchAmd64 && p.Arch != constants.ArchArm64 {
		return xerrors.NewTaggedf[InvalidInputTag]("invalid arch %q", p.Arch)
	}

	if p.Platform == "" {
		return xerrors.NewTagged[InvalidInputTag](errors.New("platform is required"))
	}

	if p.SecureBootEnabled() && !quirks.New(p.Version).SupportsUKI() {
		return xerrors.NewTaggedf[UnsupportedTag]("secureboot is not supported for Talos version %q", p.Version)
	}

	switch p.Output.Kind {
	case OutKindUnknown:
		return xerrors.NewTagged[InvalidInputTag](errors.New("unknown output kind"))
	case OutKindISO:
		// ISO supports all kinds of customization
		if quirks.New(p.Version).ISOSupportsSettingBootloader() {
			if p.Output.ISOOptions != nil && p.Output.ISOOptions.Bootloader == BootLoaderKindNone {
				return xerrors.NewTagged[InvalidInputTag](errors.New("bootloader cannot be 'none' for ISO output"))
			}
		}
	case OutKindCmdline:
		// cmdline supports all kinds of customization
	case OutKindImage:
		// Image supports all kinds of customization
		if p.Output.ImageOptions == nil {
			return xerrors.NewTagged[InvalidInputTag](errors.New("image options are required for image output"))
		}

		if p.Output.ImageOptions.DiskSize == 0 {
			return xerrors.NewTagged[InvalidInputTag](errors.New("disk size is required for image output"))
		}

		if p.Output.ImageOptions.Bootloader == BootLoaderKindNone {
			return xerrors.NewTagged[InvalidInputTag](errors.New("bootloader cannot be 'none' for disk image output"))
		}

		// the sector size is passed down to the GPT writer, which doesn't handle arbitrary values
		switch sectorSize := p.Output.ImageOptions.DiskSectorSize; sectorSize {
		case 0, 512, 4096: // zero means "use the default" (512)
		default:
			return xerrors.NewTaggedf[InvalidInputTag]("invalid disk sector size %d: must be 512 or 4096", sectorSize)
		}
	case OutKindInstaller:
		if len(p.Customization.MetaContents) > 0 {
			return xerrors.NewTaggedf[UnsupportedTag]("customization of meta partition is not supported for %s output", p.Output.Kind)
		}
	case OutKindKernel, OutKindInitramfs:
		if p.SecureBootEnabled() {
			return xerrors.NewTaggedf[UnsupportedTag]("secureboot is not supported for %s output", p.Output.Kind)
		}

		if len(p.Customization.ExtraKernelArgs) > 0 {
			return xerrors.NewTaggedf[UnsupportedTag]("customization of kernel args is not supported for %s output", p.Output.Kind)
		}

		if len(p.Customization.MetaContents) > 0 {
			return xerrors.NewTaggedf[UnsupportedTag]("customization of meta partition is not supported for %s output", p.Output.Kind)
		}
	case OutKindUKI:
	}

	// Each extension is extracted and compressed into the image separately, so a
	// repeated extension only costs build time and image size.
	seenExtensions := make(map[string]struct{}, len(p.Input.SystemExtensions))

	for _, ext := range p.Input.SystemExtensions {
		source := ext.source()
		if source == "" {
			continue
		}

		if _, seen := seenExtensions[source]; seen {
			return xerrors.NewTaggedf[InvalidInputTag]("duplicate system extension %q", source)
		}

		seenExtensions[source] = struct{}{}
	}

	// Only check that the embedded machine configuration is well-formed YAML (it might
	// contain several documents), the contents are not validated.
	if p.Customization.EmbeddedMachineConfiguration != "" {
		dec := yaml.NewDecoder(strings.NewReader(p.Customization.EmbeddedMachineConfiguration))

		for {
			var document any

			err := dec.Decode(&document)
			if errors.Is(err, io.EOF) {
				break
			}

			if err != nil {
				return xerrors.NewTaggedf[InvalidInputTag]("invalid embedded machine configuration: %w", err)
			}
		}
	}

	return nil
}

// OutputPath generates the output path for the profile.
//
//nolint:gocyclo
func (p *Profile) OutputPath() string {
	path := p.Platform

	path += "-" + p.Arch

	if p.SecureBootEnabled() {
		path += "-secureboot"
	}

	switch p.Output.Kind {
	case OutKindUnknown:
		panic("unknown output kind")
	case OutKindISO:
		path += ".iso"
	case OutKindImage:
		path += "." + p.Output.ImageOptions.DiskFormat.String()
	case OutKindInstaller:
		path = "installer-" + p.Arch

		if p.SecureBootEnabled() {
			path += "-secureboot"
		}

		path += ".tar"
	case OutKindKernel:
		path = "kernel-" + p.Arch
	case OutKindInitramfs:
		path = "initramfs-" + path + ".xz"
	case OutKindUKI:
		path += "-uki.efi"
	case OutKindCmdline:
		path = "cmdline-" + path
	}

	return path
}

// Dump the profile as YAML.
func (p *Profile) Dump(w io.Writer) error {
	encoder := yaml.NewEncoder(w)
	encoder.SetIndent(2)

	return encoder.Encode(p)
}
