// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisord

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"runtime/debug"
	"slices"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngscale"
	"github.com/siderolabs/talos/internal/pkg/libvirt/domain"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
)

// WithScreenshotConnector enables screenshots. The connector must verify live ownership,
// UUID and running state, honor ctx, and write the PNG image to w.
func WithScreenshotConnector(capture func(ctx context.Context, d domain.Domain, w io.Writer) error) ServiceOption {
	return func(s *Service) { s.screenshot = capture }
}

// screenshotChunk is the largest message a screenshot is sent in, the size of libvirt stream packets.
const screenshotChunk = 256 * 1024

// Screenshot implements machine.HypervisorServiceServer.
//
// Only virtual machines with VNC enabled have a video device to capture. The image is streamed while it is
// captured, scaled on the way when the request bounds its size.
func (s *Service) Screenshot(req *machine.VirtualMachineScreenshotRequest, srv grpc.ServerStreamingServer[common.Data]) error {
	if s.screenshot == nil {
		return status.Error(codes.Unimplemented, "screenshot connector is not configured")
	}

	if req.GetName() == "" {
		return status.Error(codes.InvalidArgument, "virtual machine name is required")
	}

	ctx := srv.Context()

	// Checked before waiting for a turn, to fail fast, then again once it comes, as the virtual machine may have
	// changed meanwhile.
	if _, err := s.attachmentIdentity(ctx, req.GetName(), true); err != nil {
		return err
	}

	ctx, endTurn, err := s.screenshotTurns.acquire(ctx, req.GetName())
	if err != nil {
		return screenshotError(err)
	}

	defer endTurn()

	identity, err := s.attachmentIdentity(ctx, req.GetName(), true)
	if err != nil {
		return err
	}

	if req.GetMaxWidth() == 0 && req.GetMaxHeight() == 0 {
		return screenshotError(s.captureScreenshot(ctx, identity, &chunkSender{ctx: ctx, srv: srv}))
	}

	// Clamped to stay positive as int on 32-bit platforms.
	maxWidth := int(min(req.GetMaxWidth(), math.MaxInt32))
	maxHeight := int(min(req.GetMaxHeight(), math.MaxInt32))

	return s.scaledScreenshot(ctx, identity, maxWidth, maxHeight, srv)
}

// scaledScreenshot streams the image scaled down to fit within maxWidth × maxHeight while it is captured.
func (s *Service) scaledScreenshot(
	ctx context.Context, identity domain.Domain, maxWidth, maxHeight int, srv grpc.ServerStreamingServer[common.Data],
) error {
	r, w := io.Pipe()
	captured := make(chan struct{})

	// If scaling panics, the capture is unblocked, and waited for so that the turn ends only once it does.
	// Both are no-ops on return.
	defer func() {
		r.Close() //nolint:errcheck // Never fails.
		<-captured
	}()

	var writerErr error

	go func() {
		defer close(captured)

		writerErr = w.CloseWithError(s.captureScreenshot(ctx, identity, w))
	}()

	// Shrink returns capture errors as they are; if it fails first, the capture fails with its error.
	out := bufio.NewWriterSize(&chunkSender{ctx: ctx, srv: srv}, screenshotChunk)

	err := pngscale.Shrink(r, out, maxWidth, maxHeight)
	if err == nil {
		err = out.Flush()
	}

	readerErr := r.CloseWithError(err)

	<-captured

	// Closing a pipe never fails, but no error is dropped.
	for _, closeErr := range []error{readerErr, writerErr} {
		if err == nil {
			err = closeErr
		}
	}

	return screenshotError(err)
}

var errCapturePanic = errors.New("screenshot capture panicked")

func (s *Service) captureScreenshot(ctx context.Context, identity domain.Domain, w io.Writer) (err error) {
	defer func() {
		if p := recover(); p != nil {
			s.logger.Error("screenshot capture panicked", zap.Any("panic", p), zap.ByteString("stack", debug.Stack()))

			err = fmt.Errorf("%w: %v", errCapturePanic, p)
		}
	}()

	return s.screenshot(ctx, identity, w)
}

// screenshotError maps a screenshot capture or scaling error to a gRPC status.
func screenshotError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pngscale.ErrUnsupported):
		return status.Errorf(codes.FailedPrecondition, "scale virtual machine screenshot: %v", err)
	case errors.Is(err, pngscale.ErrTooLarge):
		return status.Errorf(codes.ResourceExhausted, "scale virtual machine screenshot: %v", err)
	case errors.Is(err, pngscale.ErrMalformed):
		return status.Errorf(codes.Internal, "scale virtual machine screenshot: %v", err)
	case errors.Is(err, errScreenshotQueueFull):
		return status.Error(codes.ResourceExhausted, err.Error())
	case errors.Is(err, errCapturePanic):
		return status.Error(codes.Internal, err.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	case errors.Is(err, domain.ErrScreenshotTooLarge):
		return status.Error(codes.ResourceExhausted, err.Error())
	default:
		return domainError(err, "take virtual machine screenshot")
	}
}

// chunkSender sends writes as common.Data messages of at most screenshotChunk bytes, within the gRPC limit.
// It stops once ctx is done, as a blocked send does not end with it.
type chunkSender struct {
	ctx context.Context //nolint:containedctx
	srv grpc.ServerStreamingServer[common.Data]
}

// Write implements io.Writer. p is copied: a sent message may still be read
// later by stats handlers, and an io.Writer must not retain p.
func (c *chunkSender) Write(p []byte) (int, error) {
	n := 0

	for chunk := range slices.Chunk(p, screenshotChunk) {
		if err := c.ctx.Err(); err != nil {
			return n, err
		}

		if err := c.srv.Send(&common.Data{Bytes: bytes.Clone(chunk)}); err != nil {
			return n, err
		}

		n += len(chunk)
	}

	return n, nil
}
