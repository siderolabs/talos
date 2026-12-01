// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisord //nolint:testpackage // to test the unexported screenshot limiter without exporting test-only APIs

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"math/rand/v2"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/impl/inmem"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/pkg/libvirt/domain"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
)

// turnState returns resource state holding the system information and running virtual machines with VNC.
func turnState(t *testing.T, vms ...string) state.State {
	t.Helper()

	st := state.WrapCore(inmem.NewState())

	system := hardware.NewSystemInformation(hardware.SystemInformationID)
	system.TypedSpec().UUID = "c737f778-82a1-48dd-990b-67901031bcc5"
	require.NoError(t, st.Create(t.Context(), system))

	for _, name := range vms {
		vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, name)
		vm.TypedSpec().PowerState = "running"
		vm.TypedSpec().Console.VNC = true
		require.NoError(t, st.Create(t.Context(), vm))
	}

	return st
}

// blockingCapture is a screenshot connector writing a small PNG image, whose first capture waits for release.
type blockingCapture struct {
	image   []byte
	calls   atomic.Int32
	first   chan struct{} // closed once the first capture has started
	release chan struct{}
}

func newBlockingCapture(t *testing.T) *blockingCapture {
	t.Helper()

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewGray(image.Rect(0, 0, 64, 48))))

	return &blockingCapture{image: buf.Bytes(), first: make(chan struct{}), release: make(chan struct{})}
}

func (b *blockingCapture) capture(ctx context.Context, _ domain.Domain, w io.Writer) error {
	if b.calls.Add(1) == 1 {
		close(b.first)

		select {
		case <-b.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	_, err := w.Write(b.image)

	return err
}

// turnStream is a Screenshot stream which discards what it is sent, after waiting for unblock if it is set.
type turnStream struct {
	grpc.ServerStreamingServer[common.Data]

	ctx     context.Context //nolint:containedctx
	unblock chan struct{}
}

func (s turnStream) Context() context.Context { return s.ctx }

func (s turnStream) Send(*common.Data) error {
	if s.unblock != nil {
		<-s.unblock
	}

	return nil
}

// screenshot requests a screenshot of vm in a goroutine, and returns the channel its result is sent to.
func screenshot(t *testing.T, s *Service, req *machine.VirtualMachineScreenshotRequest, stream turnStream) <-chan error {
	t.Helper()

	if stream.ctx == nil {
		stream.ctx = t.Context()
	}

	done := make(chan error, 1)

	go func() { done <- s.Screenshot(req, stream) }()

	return done
}

// TestScreenshotSameVMWaits checks that screenshots of a virtual machine wait for each other, then all succeed.
func TestScreenshotSameVMWaits(t *testing.T) {
	b := newBlockingCapture(t)
	s := NewService(turnState(t, "vm1"), zap.NewNop(), nil, WithScreenshotConnector(b.capture))

	first := screenshot(t, s, &machine.VirtualMachineScreenshotRequest{Name: "vm1"}, turnStream{})

	<-b.first

	second := screenshot(t, s, &machine.VirtualMachineScreenshotRequest{Name: "vm1", MaxWidth: 10}, turnStream{})

	waitQueued(t, s.screenshotTurns, 1)
	require.EqualValues(t, 1, b.calls.Load(), "the second capture waits for the first")

	close(b.release)
	require.NoError(t, <-first)
	require.NoError(t, <-second)
	require.EqualValues(t, 2, b.calls.Load())
}

// TestScreenshotOtherVMsRun checks that a slow capture does not delay screenshots of other virtual machines.
func TestScreenshotOtherVMsRun(t *testing.T) {
	b := newBlockingCapture(t)

	// The slow capture holds one slot: another one is needed whatever the number of CPUs.
	s := NewService(turnState(t, "vm1", "vm2"), zap.NewNop(), nil, WithScreenshotConnector(b.capture), WithScreenshotConcurrency(2))

	slow := screenshot(t, s, &machine.VirtualMachineScreenshotRequest{Name: "vm1", MaxWidth: 10}, turnStream{})

	<-b.first

	require.NoError(t, <-screenshot(t, s, &machine.VirtualMachineScreenshotRequest{Name: "vm2", MaxWidth: 10}, turnStream{}))

	close(b.release)
	require.NoError(t, <-slow)
}

// TestScreenshotRecheckedAfterWait checks that a virtual machine is checked again once a screenshot gets its turn.
func TestScreenshotRecheckedAfterWait(t *testing.T) {
	st := turnState(t, "vm1")
	b := newBlockingCapture(t)
	s := NewService(st, zap.NewNop(), nil, WithScreenshotConnector(b.capture))

	first := screenshot(t, s, &machine.VirtualMachineScreenshotRequest{Name: "vm1"}, turnStream{})

	<-b.first

	second := screenshot(t, s, &machine.VirtualMachineScreenshotRequest{Name: "vm1"}, turnStream{})

	waitQueued(t, s.screenshotTurns, 1)

	_, err := safe.StateUpdateWithConflicts(t.Context(), st, hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "vm1").Metadata(),
		func(vm *hypervisor.VirtualMachineSpec) error {
			vm.TypedSpec().Console.VNC = false

			return nil
		})
	require.NoError(t, err)

	close(b.release)
	require.NoError(t, <-first)
	require.Equal(t, codes.FailedPrecondition, status.Code(<-second))
	require.EqualValues(t, 1, b.calls.Load(), "the second screenshot is not captured")
}

// TestScreenshotTurnTimeout checks that a client which stops reading holds its turn only until the turn times out.
func TestScreenshotTurnTimeout(t *testing.T) {
	b := newBlockingCapture(t)
	close(b.release)

	// Noise does not compress, so the image, scaled or not, takes several messages: the stream stops between them.
	noise := image.NewGray(image.Rect(0, 0, 1024, 1024))
	for i := range noise.Pix {
		noise.Pix[i] = uint8(rand.Uint32())
	}

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, noise))

	b.image = buf.Bytes()

	s := NewService(turnState(t, "vm1", "vm2"), zap.NewNop(), nil, WithScreenshotConnector(b.capture))
	s.screenshotTurns = newScreenshotLimiter(1, maxQueuedScreenshots, 50*time.Millisecond)

	for i, maxWidth := range []uint32{0, 1000} {
		stalled := turnStream{unblock: make(chan struct{})}
		stuck := screenshot(t, s, &machine.VirtualMachineScreenshotRequest{Name: "vm1", MaxWidth: maxWidth}, stalled)

		// Each iteration captures twice: the stalled screenshot holds the turn once its capture has started.
		require.Eventually(t, func() bool { return b.calls.Load() == int32(2*i+1) }, 10*time.Second, time.Millisecond)

		// The only turn is passed on once the stalled one times out.
		require.NoError(t, <-screenshot(t, s, &machine.VirtualMachineScreenshotRequest{Name: "vm2"}, turnStream{}), "max width %d", maxWidth)

		close(stalled.unblock)
		require.Equal(t, codes.DeadlineExceeded, status.Code(<-stuck), "max width %d", maxWidth)
	}
}
