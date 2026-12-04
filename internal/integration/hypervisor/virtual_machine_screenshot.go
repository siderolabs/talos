// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package hypervisor

import (
	"bytes"
	"cmp"
	"context"
	"image/png"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngscale"
	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngstream"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	hypervisorcfg "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
)

// ScreenshotSuite verifies capturing the display of a virtual machine.
type ScreenshotSuite struct{ LibvirtSuite }

// SuiteName implements base.NamedSuite.
func (suite *ScreenshotSuite) SuiteName() string { return "hypervisor.ScreenshotSuite" }

// SetupTest skips the suite in short mode: each test boots a guest.
func (suite *ScreenshotSuite) SetupTest() {
	if testing.Short() {
		suite.T().Skip("skipping screenshot tests in short mode")
	}

	suite.LibvirtSuite.SetupTest()
}

// prepareScreenshotVM starts a diskless guest, whose firmware keeps drawing to the display.
func (suite *ScreenshotSuite) prepareScreenshotVM(node string, vnc bool, video hypervisorcfg.VirtualMachineVideo) (context.Context, string) {
	suite.T().Helper()

	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	name := "vm-screenshot-" + uuid.NewString()
	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")
	doc.ConsoleConfig.SerialConfig.SerialEnabled = new(true)
	doc.ConsoleConfig.VNCConfig.VNCEnabled = new(vnc)
	doc.VideoConfig = video

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertVirtualMachineStatus(nodeCtx, name, hypervisorhelpers.VirtualMachinePowerStateRunning)

	return nodeCtx, name
}

// TestScreenshotWithVNC captures a PNG from a guest with a VNC console.
func (suite *ScreenshotSuite) TestScreenshotWithVNC() {
	suite.assertScreenshot(true, hypervisorcfg.VirtualMachineVideo{})
}

// TestScreenshotWithoutVNC captures a PNG from a guest without a VNC console: every guest has a video device.
func (suite *ScreenshotSuite) TestScreenshotWithoutVNC() {
	suite.assertScreenshot(false, hypervisorcfg.VirtualMachineVideo{})
}

// TestScreenshotConfiguredVideo captures a PNG from a guest with a configured video model and VRAM,
// which arm64 replaces with virtio: its firmware does not draw to vga.
func (suite *ScreenshotSuite) TestScreenshotConfiguredVideo() {
	suite.assertScreenshot(false, hypervisorcfg.VirtualMachineVideo{ModelConfig: "vga", VRAMMiBConfig: 32})
}

// QEMU shows a placeholder of this size until the guest draws to the display.
const placeholderWidth, placeholderHeight = 640, 480

func (suite *ScreenshotSuite) assertScreenshot(vnc bool, video hypervisorcfg.VirtualMachineVideo) {
	node := suite.RandomDiscoveredNodeInternalIP()
	arch := suite.guestArch(node)

	nodeCtx, name := suite.prepareScreenshotVM(node, vnc, video)

	model, vramKiB := cmp.Or(video.ModelConfig, arch.videoModel), uint(video.VRAMMiBConfig)*1024
	if arch.videoFixed {
		model, vramKiB = arch.videoModel, 0
	}

	suite.assertLiveVideo(node, name, model, vramKiB)

	var captured []byte

	// The domain is reported running before QEMU has initialized its display, and the firmware draws to it later still.
	// A device the firmware cannot draw to keeps showing the placeholder.
	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		var err error

		captured, err = suite.screenshot(nodeCtx, name)
		if !assert.NoError(collect, err) {
			return
		}

		config, err := png.DecodeConfig(bytes.NewReader(captured))
		if !assert.NoError(collect, err, "screenshot must be a valid PNG") {
			return
		}

		assert.False(collect, config.Width == placeholderWidth && config.Height == placeholderHeight,
			"screenshot must not be QEMU's placeholder: the guest has not drawn to the display")
	}, 2*time.Minute, time.Second, "screenshot of %q must show the guest's display", name)

	img, err := png.Decode(bytes.NewReader(captured))
	suite.Require().NoError(err, "screenshot must be a valid PNG")

	bounds := img.Bounds()
	suite.Require().Positive(bounds.Dx(), "screenshot must have a width")
	suite.Require().Positive(bounds.Dy(), "screenshot must have a height")

	// Scaling decodes only the PNG layout QEMU writes: catch a QEMU or libvirt upgrade which changes it.
	header, err := pngstream.ReadHeader(bytes.NewReader(captured))
	suite.Require().NoError(err)
	suite.Require().NoError(header.Check(), "QEMU's screenshot PNG layout is no longer supported by scaling: %+v", header)
	suite.Require().LessOrEqual(header.Width, pngscale.MaxWidth, "screenshot must not be too wide to scale")
	suite.Require().LessOrEqual(header.Height, pngscale.MaxHeight, "screenshot must not be too tall to scale")

	suite.assertScreenshotScaled(nodeCtx, name)
}

// assertScreenshotScaled checks that bounded screenshots are scaled down to fit, keeping their aspect ratio.
func (suite *ScreenshotSuite) assertScreenshotScaled(nodeCtx context.Context, name string) {
	for _, tc := range []struct {
		name string
		// bounds returns the request bounds for a native image size.
		bounds func(width, height int) (maxWidth, maxHeight int)
		// scaled is whether the image must come back smaller than native.
		scaled bool
	}{
		{
			name:   "width",
			bounds: func(w, _ int) (int, int) { return max(1, w/2), 0 },
			scaled: true,
		},
		{
			name:   "height",
			bounds: func(_, h int) (int, int) { return 0, max(1, h/2) },
			scaled: true,
		},
		{
			name:   "width binds",
			bounds: func(w, h int) (int, int) { return max(1, w/4), max(1, h/2) },
			scaled: true,
		},
		{
			name:   "height binds",
			bounds: func(w, h int) (int, int) { return max(1, w/2), max(1, h/4) },
			scaled: true,
		},
		{
			name:   "exact native",
			bounds: func(w, h int) (int, int) { return w, h },
		},
		{
			name:   "beyond native",
			bounds: func(w, h int) (int, int) { return w * 2, h * 2 },
		},
	} {
		suite.Run(tc.name, func() {
			// The guest may switch display mode between captures, e.g. while booting: retry until the sizes agree.
			suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
				native, err := suite.screenshotHeader(nodeCtx, name)
				if !assert.NoError(collect, err) {
					return
				}

				maxWidth, maxHeight := tc.bounds(native.Width, native.Height)

				data, err := suite.screenshotRequest(nodeCtx, &machine.VirtualMachineScreenshotRequest{
					Name:      name,
					MaxWidth:  uint32(maxWidth),
					MaxHeight: uint32(maxHeight),
				})
				if !assert.NoError(collect, err) {
					return
				}

				// Decode fully to verify the re-encoded pixel data and checksums.
				img, err := png.Decode(bytes.NewReader(data))
				if !assert.NoError(collect, err, "scaled screenshot must be a valid PNG") {
					return
				}

				width, height := img.Bounds().Dx(), img.Bounds().Dy()

				if !tc.scaled {
					assert.Equal(collect, native.Width, width, "screenshot must not be scaled")
					assert.Equal(collect, native.Height, height, "screenshot must not be scaled")

					return
				}

				if maxWidth > 0 {
					assert.LessOrEqual(collect, width, maxWidth, "scaled screenshot must fit the width bound")
				}

				if maxHeight > 0 {
					assert.LessOrEqual(collect, height, maxHeight, "scaled screenshot must fit the height bound")
				}

				// The tighter bound is met exactly.
				assert.True(collect, width == maxWidth || height == maxHeight,
					"scaled screenshot %dx%d must meet a bound of %dx%d", width, height, maxWidth, maxHeight)

				// Cross-multiplied, the aspect ratio holds up to rounding one side by half a pixel.
				assert.InDelta(collect, float64(native.Width)*float64(height), float64(native.Height)*float64(width),
					float64(max(native.Width, native.Height)), "scaled screenshot must keep the aspect ratio of %dx%d", native.Width, native.Height)
			}, time.Minute, time.Second, "scaled screenshot of %q must fit its bounds", name)
		})
	}
}

// screenshotHeader reads only the PNG header of a screenshot, then cancels the rest of the capture.
func (suite *ScreenshotSuite) screenshotHeader(ctx context.Context, name string) (pngstream.Header, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream, err := suite.Client.HypervisorService().Screenshot(ctx, &machine.VirtualMachineScreenshotRequest{Name: name})
	if err != nil {
		return pngstream.Header{}, err
	}

	r, err := client.ReadStream(stream)
	if err != nil {
		return pngstream.Header{}, err
	}

	defer r.Close() //nolint:errcheck

	return pngstream.ReadHeader(r)
}

// screenshot reads a whole screenshot stream.
func (suite *ScreenshotSuite) screenshot(ctx context.Context, name string) ([]byte, error) {
	return suite.screenshotRequest(ctx, &machine.VirtualMachineScreenshotRequest{Name: name})
}

// screenshotRequest is screenshot with a full request.
func (suite *ScreenshotSuite) screenshotRequest(ctx context.Context, req *machine.VirtualMachineScreenshotRequest) ([]byte, error) {
	stream, err := suite.Client.HypervisorService().Screenshot(ctx, req)
	if err != nil {
		return nil, err
	}

	r, err := client.ReadStream(stream)
	if err != nil {
		return nil, err
	}

	defer r.Close() //nolint:errcheck

	return io.ReadAll(r)
}

func init() {
	allSuites = append(allSuites, new(ScreenshotSuite))
}
