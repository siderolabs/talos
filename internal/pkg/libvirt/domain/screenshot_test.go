// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package domain_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	libvirt "github.com/digitalocean/go-libvirt"
	"github.com/digitalocean/go-libvirt/socket/dialers"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	libvirtdomain "github.com/siderolabs/talos/internal/pkg/libvirt/domain"
)

var _ libvirtdomain.ScreenshotRPC = (*fakeScreenshotRPC)(nil)

var pngImage = []byte("\x89PNG\r\n\x1a\nrest-of-image\x00\x00\x00\x00IEND\xaeB`\x82")

type fakeScreenshotRPC struct {
	domain libvirt.Domain
	active int32
	xml    string
	image  []byte
	chunk  int // stream packet size, 4 when unset
	err    error

	captured     bool
	disconnected bool
}

func (f *fakeScreenshotRPC) ConnectToURI(libvirt.ConnectURI) error { return nil }

func (f *fakeScreenshotRPC) Disconnect() error {
	f.disconnected = true

	return nil
}

func (f *fakeScreenshotRPC) DomainLookupByName(string) (libvirt.Domain, error) {
	return f.domain, nil
}

func (f *fakeScreenshotRPC) DomainIsActive(libvirt.Domain) (int32, error) { return f.active, nil }

func (f *fakeScreenshotRPC) DomainGetXMLDesc(libvirt.Domain, libvirt.DomainXMLFlags) (string, error) {
	return f.xml, nil
}

func (f *fakeScreenshotRPC) DomainScreenshot(_ libvirt.Domain, w io.Writer, screen, flags uint32) (libvirt.OptString, error) {
	f.captured = true

	if screen != 0 || flags != 0 {
		return nil, errors.New("unexpected screen or flags")
	}

	// Deliver in chunks as libvirt stream packets would.
	for chunk := range slicesChunk(f.image, cmp.Or(f.chunk, 4)) {
		if _, err := w.Write(chunk); err != nil {
			return nil, err
		}
	}

	return nil, f.err
}

func slicesChunk(b []byte, n int) func(func([]byte) bool) {
	return func(yield func([]byte) bool) {
		for len(b) > 0 {
			k := min(n, len(b))
			if !yield(b[:k]) {
				return
			}

			b = b[k:]
		}
	}
}

func screenshotXML(d libvirtdomain.Domain, devices string) string {
	return fmt.Sprintf(`<domain><name>%s</name><uuid>%s</uuid>
<metadata><definition xmlns="https://talos.dev/libvirt/domain">digest</definition></metadata>
<devices>%s</devices></domain>`, d.Name, d.UUID, devices)
}

//nolint:gocyclo // Table cases share one fake.
func TestScreenshot(t *testing.T) {
	t.Parallel()

	d := libvirtdomain.Domain{Name: "guest", UUID: uuid.New()}
	video := `<graphics type="vnc"/><video><model type="vga"/></video>`
	owned := libvirt.Domain{Name: d.Name, UUID: libvirt.UUID(d.UUID), ID: 3}
	decodeErr := errors.New("xdr:DecodeUint: EOF while decoding 4 bytes - read: '[]'")

	truncated := pngImage[:len(pngImage)-1]
	oversized := append(bytes.Clone(pngImage), make([]byte, libvirtdomain.MaxScreenshotSize)...)

	for _, tt := range []struct {
		name    string
		rpc     fakeScreenshotRPC
		written []byte
		wantErr func(*testing.T, error)
		capture bool
	}{
		{
			name:    "complete PNG",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, video), image: pngImage},
			written: pngImage,
			capture: true,
		},
		{
			name:    "MIME decode failure after complete PNG",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, video), image: pngImage, err: decodeErr},
			written: pngImage,
			capture: true,
		},
		{
			name:    "wrapped MIME decode failure after complete PNG",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, video), image: pngImage, err: fmt.Errorf("decode screenshot mime: %w", decodeErr)},
			written: pngImage,
			capture: true,
		},
		{
			name:    "MIME decode failure after truncated PNG",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, video), image: truncated, err: decodeErr},
			written: truncated,
			wantErr: func(t *testing.T, err error) {
				require.ErrorIs(t, err, decodeErr)
			},
			capture: true,
		},
		{
			name:    "truncated PNG",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, video), image: truncated},
			written: truncated,
			wantErr: func(t *testing.T, err error) {
				require.ErrorContains(t, err, "truncated")
			},
			capture: true,
		},
		{
			name:    "PPM",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, video), image: []byte("P6\n2 1\n255\nabcdef"), err: decodeErr},
			wantErr: requireNotPNG,
			capture: true,
		},
		{
			// The first packet matches the signature, so it was already passed through.
			name:    "PNG signature mismatch past its first packet",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, video), image: []byte("\x89PNG\r\n\x1a\x00rest")},
			written: []byte("\x89PNG"),
			wantErr: requireNotPNG,
			capture: true,
		},
		{
			name: "MIME decode failure without data",
			rpc:  fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, video), err: decodeErr},
			wantErr: func(t *testing.T, err error) {
				require.ErrorIs(t, err, decodeErr)
			},
			capture: true,
		},
		{
			name:    "libvirt error after partial data",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, video), image: pngImage, err: libvirt.ErrInterrupted},
			written: pngImage,
			wantErr: func(t *testing.T, err error) {
				require.ErrorIs(t, err, libvirt.ErrInterrupted)
			},
			capture: true,
		},
		{
			name: "too large",
			rpc: fakeScreenshotRPC{
				domain: owned, active: 1, xml: screenshotXML(d, video),
				image: oversized,
				chunk: 1024 * 1024,
			},
			// Data within the limit was already passed through.
			written: oversized[:libvirtdomain.MaxScreenshotSize],
			wantErr: func(t *testing.T, err error) {
				require.ErrorIs(t, err, libvirtdomain.ErrScreenshotTooLarge)
			},
			capture: true,
		},
		{
			name:    "inactive",
			rpc:     fakeScreenshotRPC{domain: owned, active: 0, xml: screenshotXML(d, video)},
			wantErr: requirePrecondition,
		},
		{
			name:    "foreign UUID",
			rpc:     fakeScreenshotRPC{domain: libvirt.Domain{Name: d.Name, UUID: libvirt.UUID(uuid.New()), ID: 3}, active: 1, xml: screenshotXML(d, video)},
			wantErr: requirePrecondition,
		},
		{
			name:    "unowned",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: strings.ReplaceAll(screenshotXML(d, video), "digest", "")},
			wantErr: requirePrecondition,
		},
		{
			name:    "no video device",
			rpc:     fakeScreenshotRPC{domain: owned, active: 1, xml: screenshotXML(d, "")},
			wantErr: requirePrecondition,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rpc := tt.rpc

			var buf bytes.Buffer

			err := libvirtdomain.CaptureScreenshot(&rpc, "qemu:///system", d, &buf)
			require.Equal(t, tt.capture, rpc.captured)
			require.True(t, rpc.disconnected)

			if tt.wantErr != nil {
				require.Error(t, err)
				tt.wantErr(t, err)
			} else {
				require.NoError(t, err)
			}

			require.Equal(t, tt.written, buf.Bytes())
		})
	}
}

func requireNotPNG(t *testing.T, err error) {
	t.Helper()

	require.ErrorIs(t, err, libvirtdomain.ErrScreenshotNotPNG)
	requirePrecondition(t, err)
}

// A failure to write the image aborts the capture with that failure.
func TestScreenshotWriteError(t *testing.T) {
	t.Parallel()

	d := libvirtdomain.Domain{Name: "guest", UUID: uuid.New()}
	rpc := fakeScreenshotRPC{
		domain: libvirt.Domain{Name: d.Name, UUID: libvirt.UUID(d.UUID), ID: 3},
		active: 1,
		xml:    screenshotXML(d, `<graphics type="vnc"/><video><model type="vga"/></video>`),
		image:  pngImage,
	}

	writeErr := errors.New("client went away")

	err := libvirtdomain.CaptureScreenshot(&rpc, "qemu:///system", d, failingWriter{writeErr})
	require.ErrorIs(t, err, writeErr)
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func requirePrecondition(t *testing.T, err error) {
	t.Helper()

	var pre *libvirtdomain.ConsolePreconditionError
	require.ErrorAs(t, err, &pre)
}

// liveStreamRPC captures through a real go-libvirt client, so the stream and its
// decode error come from go-libvirt itself rather than from the fake.
type liveStreamRPC struct {
	*fakeScreenshotRPC

	client *libvirt.Libvirt
}

func (r liveStreamRPC) DomainScreenshot(d libvirt.Domain, w io.Writer, screen, flags uint32) (libvirt.OptString, error) {
	return r.client.DomainScreenshot(d, w, screen, flags)
}

// TestScreenshotGoLibvirtStream pins the go-libvirt behavior that the screenshot
// decode-error handling works around: libvirtd sends the MIME type in the reply
// before the stream, but go-libvirt decodes it from the stream's final, empty packet.
func TestScreenshotGoLibvirtStream(t *testing.T) {
	t.Parallel()

	image := append(bytes.Repeat(pngImage[:len(pngImage)-12], 100), pngImage[len(pngImage)-12:]...)

	newClient := func(t *testing.T) *libvirt.Libvirt {
		t.Helper()

		server, conn := net.Pipe()

		go serveFakeLibvirtd(server, image)

		client := libvirt.NewWithDialer(dialers.NewAlreadyConnected(conn))
		require.NoError(t, client.ConnectToURI(libvirt.QEMUSystem))

		t.Cleanup(func() {
			client.Disconnect() //nolint:errcheck
		})

		return client
	}

	t.Run("go-libvirt fails to decode the MIME type", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer

		// If this starts passing, go-libvirt decodes the MIME type correctly and
		// the decode-error handling in CaptureScreenshot can be removed.
		_, err := newClient(t).DomainScreenshot(libvirt.Domain{}, &buf, 0, 0)
		require.ErrorContains(t, err, "xdr:")
		require.Equal(t, image, buf.Bytes())
	})

	t.Run("screenshot succeeds", func(t *testing.T) {
		t.Parallel()

		d := libvirtdomain.Domain{Name: "guest", UUID: uuid.New()}
		rpc := liveStreamRPC{
			fakeScreenshotRPC: &fakeScreenshotRPC{
				domain: libvirt.Domain{Name: d.Name, UUID: libvirt.UUID(d.UUID), ID: 3},
				active: 1,
				xml:    screenshotXML(d, `<graphics type="vnc"/><video><model type="vga"/></video>`),
			},
			client: newClient(t),
		}

		var got bytes.Buffer

		require.NoError(t, libvirtdomain.CaptureScreenshot(rpc, "qemu:///system", d, &got))
		require.Equal(t, image, got.Bytes())
	})
}

// Wire constants of the libvirt RPC protocol used by serveFakeLibvirtd.
const (
	fakeProgram        = 0x20008086
	fakeProcOpen       = 1
	fakeProcClose      = 2
	fakeProcAuthList   = 66
	fakeProcScreenshot = 211
	fakeTypeReply      = 1
	fakeTypeStream     = 3
	fakeStatusOK       = 0
	fakeStatusContinue = 2
	fakeHeaderSize     = 28
)

// serveFakeLibvirtd answers the RPCs of a connection and one screenshot the way
// libvirtd does: a reply carrying the MIME type, stream data packets, and an
// empty packet ending the stream.
func serveFakeLibvirtd(conn net.Conn, image []byte) {
	defer conn.Close() //nolint:errcheck

	for {
		header := make([]byte, fakeHeaderSize)
		if _, err := io.ReadFull(conn, header); err != nil {
			return
		}

		if _, err := io.CopyN(io.Discard, conn, int64(binary.BigEndian.Uint32(header[0:])-fakeHeaderSize)); err != nil {
			return
		}

		proc, serial := binary.BigEndian.Uint32(header[12:]), binary.BigEndian.Uint32(header[20:])

		if err := answerFakeRPC(conn, proc, serial, image); err != nil {
			return
		}
	}
}

// answerFakeRPC writes libvirtd's answer to one RPC call.
func answerFakeRPC(conn net.Conn, proc, serial uint32, image []byte) error {
	switch proc {
	case fakeProcAuthList:
		// One entry: no authentication.
		return writeFakePacket(conn, proc, fakeTypeReply, serial, fakeStatusOK, []byte{0, 0, 0, 1, 0, 0, 0, 0})
	case fakeProcOpen, fakeProcClose:
		return writeFakePacket(conn, proc, fakeTypeReply, serial, fakeStatusOK, nil)
	case fakeProcScreenshot:
		// The MIME type as a present XDR optional string, padded to 4 bytes.
		mime := []byte("\x00\x00\x00\x01\x00\x00\x00\x09image/png\x00\x00\x00")

		if err := writeFakePacket(conn, proc, fakeTypeReply, serial, fakeStatusOK, mime); err != nil {
			return err
		}

		for chunk := range slicesChunk(image, 64) {
			if err := writeFakePacket(conn, proc, fakeTypeStream, serial, fakeStatusContinue, chunk); err != nil {
				return err
			}
		}

		return writeFakePacket(conn, proc, fakeTypeStream, serial, fakeStatusOK, nil)
	default:
		return fmt.Errorf("unexpected procedure %d", proc)
	}
}

// writeFakePacket writes one libvirt RPC packet: the header, then the payload.
func writeFakePacket(conn net.Conn, proc, typ, serial, status uint32, payload []byte) error {
	packet := make([]byte, fakeHeaderSize+len(payload))
	binary.BigEndian.PutUint32(packet[0:], uint32(len(packet)))
	binary.BigEndian.PutUint32(packet[4:], fakeProgram)
	binary.BigEndian.PutUint32(packet[8:], 1)
	binary.BigEndian.PutUint32(packet[12:], proc)
	binary.BigEndian.PutUint32(packet[16:], typ)
	binary.BigEndian.PutUint32(packet[20:], serial)
	binary.BigEndian.PutUint32(packet[24:], status)
	copy(packet[fakeHeaderSize:], payload)

	_, err := conn.Write(packet)

	return err
}

// A libvirtd that never answers must time out as libvirtdomain.ErrScreenshotTimeout, distinct
// from the caller's own deadline or cancellation.
func TestScreenshotTimeout(t *testing.T) {
	t.Parallel()

	dir, err := os.MkdirTemp("", "screenshot") //nolint:usetesting // t.TempDir may exceed the unix socket path limit
	require.NoError(t, err)

	t.Cleanup(func() { os.RemoveAll(dir) }) //nolint:errcheck

	socket := filepath.Join(dir, "libvirt.sock")

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	require.NoError(t, err)

	t.Cleanup(func() { listener.Close() }) //nolint:errcheck

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() {
				defer conn.Close() //nolint:errcheck

				io.Copy(io.Discard, conn) //nolint:errcheck
			}()
		}
	}()

	connector := libvirtdomain.New(socket, "qemu:///system")
	d := libvirtdomain.Domain{Name: "guest", UUID: uuid.New()}

	t.Run("internal timeout", func(t *testing.T) {
		t.Parallel()

		err := connector.ScreenshotWithTimeout(t.Context(), d, io.Discard, 50*time.Millisecond)
		require.ErrorIs(t, err, libvirtdomain.ErrScreenshotTimeout)
		require.NotErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("caller deadline", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()

		err := connector.ScreenshotWithTimeout(ctx, d, io.Discard, time.Minute)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.NotErrorIs(t, err, libvirtdomain.ErrScreenshotTimeout)
	})

	t.Run("caller cancellation", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(50*time.Millisecond, cancel)

		err := connector.ScreenshotWithTimeout(ctx, d, io.Discard, time.Minute)
		require.ErrorIs(t, err, context.Canceled)
	})
}
