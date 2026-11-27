// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package domain

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"strings"
	"time"

	libvirt "github.com/digitalocean/go-libvirt"
	"github.com/digitalocean/go-libvirt/socket/dialers"
	"libvirt.org/go/libvirtxml"
)

// MaxScreenshotSize bounds the encoded image accepted from libvirt.
const MaxScreenshotSize = 64 * 1024 * 1024

// screenshotTimeout bounds a whole capture, including the time the caller's writer blocks.
const screenshotTimeout = 30 * time.Second

var (
	pngSignature = []byte("\x89PNG\r\n\x1a\n")
	pngTrailer   = []byte("\x00\x00\x00\x00IEND\xaeB`\x82") // empty IEND chunk with its CRC
)

// Screenshot captures the primary screen of an active, owned domain and writes it
// to w as PNG while it arrives. On error, w may have received part of the image.
func (c *Connector) Screenshot(ctx context.Context, d Domain, w io.Writer) error {
	return c.ScreenshotWithTimeout(ctx, d, w, screenshotTimeout)
}

// ScreenshotWithTimeout is Screenshot with a custom internal timeout. When the timeout
// expires while ctx is still live, it returns ErrScreenshotTimeout.
func (c *Connector) ScreenshotWithTimeout(ctx context.Context, d Domain, w io.Writer, timeout time.Duration) error {
	if err := validateDomain(d); err != nil {
		return err
	}

	session, cancel := context.WithTimeoutCause(ctx, timeout, ErrScreenshotTimeout)
	defer cancel()

	conn, err := (&net.Dialer{}).DialContext(session, "unix", c.socket)
	if err != nil {
		return err
	}

	defer closeTransport(conn)

	// go-libvirt RPCs have no context argument, so cancellation closes the transport.
	stop := context.AfterFunc(session, func() { closeTransport(conn) })
	defer stop()

	rpc := libvirt.NewWithDialer(dialers.NewAlreadyConnected(conn))

	err = CaptureScreenshot(rpc, c.uri, d, w)
	if err != nil && session.Err() != nil {
		// Report the caller's cancellation or deadline as is, and the internal
		// timeout as ErrScreenshotTimeout, so it is not mistaken for the caller's.
		if ctx.Err() != nil {
			return ctx.Err()
		}

		return context.Cause(session)
	}

	return err
}

// ScreenshotRPC is the subset of the go-libvirt client a screenshot needs.
type ScreenshotRPC interface {
	ConnectToURI(libvirt.ConnectURI) error
	Disconnect() error
	DomainLookupByName(string) (libvirt.Domain, error)
	DomainIsActive(libvirt.Domain) (int32, error)
	DomainGetXMLDesc(libvirt.Domain, libvirt.DomainXMLFlags) (string, error)
	DomainScreenshot(libvirt.Domain, io.Writer, uint32, uint32) (libvirt.OptString, error)
}

// CaptureScreenshot captures the primary screen of an active, owned domain over an
// established libvirt connection to uri, writing the PNG to w while it arrives.
// The signature is verified as it arrives and the trailer once the stream ends; on
// error, w may have received part of the image. Callers bound its duration by closing the transport.
func CaptureScreenshot(rpc ScreenshotRPC, uri string, d Domain, w io.Writer) error {
	if err := rpc.ConnectToURI(libvirt.ConnectURI(uri)); err != nil {
		return err
	}

	//nolint:errcheck // The transport is closed regardless.
	defer rpc.Disconnect()

	found, err := screenshotDomain(rpc, d)
	if err != nil {
		return err
	}

	stream := &pngStream{w: w}

	// The reported MIME type is not used: the signature check rejects anything but PNG.
	_, err = rpc.DomainScreenshot(found, stream, 0, 0)
	if stream.err != nil {
		return stream.err
	}

	// go-libvirt decodes the MIME type only after the stream has ended, from the
	// stream's final, empty packet, so a complete transfer still fails with an
	// XDR decode error. Transfer and libvirt failures are not XDR errors.
	if err != nil && !isXDRDecodeError(err) {
		return err
	}

	if stream.complete() {
		return nil
	}

	if err != nil {
		return err
	}

	return errors.New("screenshot PNG is truncated")
}

// isXDRDecodeError reports whether err or an error it wraps is a go-libvirt XDR
// decode error. The error type is internal to go-libvirt, so only its message identifies it.
func isXDRDecodeError(err error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if strings.HasPrefix(err.Error(), "xdr:") {
			return true
		}
	}

	return false
}

func screenshotDomain(rpc ScreenshotRPC, d Domain) (libvirt.Domain, error) {
	found, err := rpc.DomainLookupByName(d.Name)
	if err != nil {
		return found, err
	}

	if found.Name != d.Name || found.UUID != libvirt.UUID(d.UUID) || found.ID <= 0 {
		return found, consolePreconditionError("screenshot domain identity or active ID mismatch")
	}

	active, err := rpc.DomainIsActive(found)
	if err != nil {
		return found, err
	}

	if active != 1 {
		return found, consolePreconditionError("screenshot domain is not active")
	}

	text, err := rpc.DomainGetXMLDesc(found, 0)
	if err != nil {
		return found, err
	}

	return found, screenshotDomainXML(text, d)
}

// screenshotDomainXML checks the live definition is owned by Talos and has a screen to capture.
func screenshotDomainXML(text string, d Domain) error {
	var desc libvirtxml.Domain
	if err := desc.Unmarshal(text); err != nil {
		return consolePreconditionError("malformed screenshot domain XML")
	}

	if desc.Name != d.Name || desc.UUID != d.UUID.String() || desc.Metadata == nil {
		return consolePreconditionError("screenshot domain XML ownership mismatch")
	}

	var metadata struct {
		Digest string `xml:"https://talos.dev/libvirt/domain definition"`
	}
	if err := xml.Unmarshal([]byte("<metadata>"+desc.Metadata.XML+"</metadata>"), &metadata); err != nil || metadata.Digest == "" {
		return consolePreconditionError("screenshot domain has no Talos ownership metadata")
	}

	if desc.Devices == nil || len(desc.Devices.Videos) == 0 {
		return consolePreconditionError("screenshot domain has no video device")
	}

	return nil
}

// ErrScreenshotTimeout reports a screenshot that did not finish within the internal timeout,
// while the caller's context was still live.
var ErrScreenshotTimeout = errors.New("screenshot timed out")

// ErrScreenshotTooLarge reports a screenshot larger than MaxScreenshotSize.
var ErrScreenshotTooLarge = errors.New("screenshot exceeds the maximum size")

// ErrScreenshotNotPNG reports a screenshot in another format, which QEMU produces when built without libpng.
// It is returned wrapped in a ConsolePreconditionError.
var ErrScreenshotNotPNG = errors.New("screenshot is not a PNG image; PNG screenshots require QEMU built with libpng")

// pngStream passes a PNG through to w, verifying its signature as it arrives and
// remembering its last bytes to verify the trailer. Any error aborts the libvirt stream.
type pngStream struct {
	w       io.Writer
	err     error
	tail    []byte
	size    int
	matched int // signature bytes verified so far
}

func (s *pngStream) Write(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}

	s.size += len(p)
	if s.size > MaxScreenshotSize {
		s.err = ErrScreenshotTooLarge

		return 0, s.err
	}

	if s.matched < len(pngSignature) {
		k := min(len(pngSignature)-s.matched, len(p))
		if !bytes.Equal(p[:k], pngSignature[s.matched:s.matched+k]) {
			s.err = &ConsolePreconditionError{cause: ErrScreenshotNotPNG}

			return 0, s.err
		}

		s.matched += k
	}

	s.tail = append(s.tail, p[max(0, len(p)-len(pngTrailer)):]...)
	s.tail = s.tail[max(0, len(s.tail)-len(pngTrailer)):]

	if _, err := s.w.Write(p); err != nil {
		s.err = err

		return 0, err
	}

	return len(p), nil
}

// complete reports whether a whole PNG, from signature to trailer, went through.
func (s *pngStream) complete() bool {
	return s.matched == len(pngSignature) && bytes.Equal(s.tail, pngTrailer)
}
