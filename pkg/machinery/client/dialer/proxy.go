// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package dialer

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"golang.org/x/net/http/httpproxy"
	"golang.org/x/net/proxy"
	"google.golang.org/grpc"

	"github.com/siderolabs/talos/pkg/machinery/redactable"
)

/*
 * Copyright 2023 gRPC authors.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

const grpcUA = "grpc-go/" + grpc.Version

// DynamicProxyDialer is a fork of grpc standard dialer which supports dynamic resolving of proxy settings
// on each request (vs. caching it once per process).
//
// DynamicProxyDialer assumes that the address is using 'tcp' network.
func DynamicProxyDialer(ctx context.Context, addr string) (net.Conn, error) {
	return DynamicProxyDialerWithTLSConfig(func() *tls.Config { return &tls.Config{} })(ctx, addr)
}

// DynamicProxyDialerWithTLSConfig is like DynamicProxyDialer but allows
// specifying custom TLS config to be used when connecting to HTTPS proxy.
func DynamicProxyDialerWithTLSConfig(tlsConfigFunc func() *tls.Config) func(ctx context.Context, addr string) (net.Conn, error) {
	return func(ctx context.Context, addr string) (net.Conn, error) {
		newAddr := addr

		proxyURL, err := mapAddress(addr)
		if err != nil {
			return nil, err
		}

		if proxyURL != nil {
			newAddr = proxyURL.Host
		}

		var conn net.Conn

		if proxyURL != nil && proxyURL.Scheme == "https" {
			conn, err = (&tls.Dialer{
				NetDialer: NetDialerWithTCPKeepalive(),
				Config:    tlsConfigFunc(),
			}).DialContext(ctx, "tcp", proxyURL.Host)
		} else {
			conn, err = NetDialerWithTCPKeepalive().DialContext(ctx, "tcp", newAddr)
		}

		if err != nil {
			return nil, err
		}

		if proxyURL == nil {
			// proxy is disabled if proxyURL is nil.
			return conn, err
		}

		// Support SOCKS5
		if proxyURL.Scheme == "socks5" {
			socks5Dialer, err := proxySocksFromURL(proxyURL)
			if err != nil {
				return nil, err
			}

			if cd, ok := socks5Dialer.(proxy.ContextDialer); ok {
				return cd.DialContext(ctx, "tcp", addr)
			}

			return socks5Dialer.Dial("tcp", addr)
		}

		// Standard HTTP/HTTPS proxy
		return doHTTPConnectHandshake(ctx, conn, addr, proxyURL, grpcUA)
	}
}

func proxySocksFromURL(u *url.URL) (proxy.Dialer, error) {
	var auth *proxy.Auth

	if u.User != nil {
		password, _ := u.User.Password()
		auth = &proxy.Auth{
			User:     u.User.Username(),
			Password: password,
		}
	}

	return proxy.SOCKS5("tcp", u.Host, auth, NetDialerWithTCPKeepalive())
}

const proxyAuthHeaderKey = "Proxy-Authorization"

func mapAddress(address string) (*url.URL, error) {
	req := &http.Request{
		URL: &url.URL{
			Scheme: "https",
			Host:   address,
		},
	}

	return httpproxy.FromEnvironment().ProxyFunc()(req.URL)
}

// ForProxyURL returns a context dialer that routes connections through the given proxy URL.
// Use "direct" to explicitly bypass any proxy (including env vars).
// Supported schemes: socks5, http, https.
func ForProxyURL(rawURL string) func(ctx context.Context, addr string) (net.Conn, error) {
	if rawURL == "direct" {
		return func(ctx context.Context, addr string) (net.Conn, error) {
			return NetDialerWithTCPKeepalive().DialContext(ctx, "tcp", addr)
		}
	}

	return func(ctx context.Context, addr string) (net.Conn, error) {
		proxyURL, err := url.Parse(rawURL)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy URL: %w", redactable.RedactURLError(err))
		}

		switch proxyURL.Scheme {
		case "socks5":
			socks5Dialer, err := proxySocksFromURL(proxyURL)
			if err != nil {
				return nil, err
			}

			if cd, ok := socks5Dialer.(proxy.ContextDialer); ok {
				return cd.DialContext(ctx, "tcp", addr)
			}

			return socks5Dialer.Dial("tcp", addr)
		case "http":
			conn, err := NetDialerWithTCPKeepalive().DialContext(ctx, "tcp", proxyURL.Host)
			if err != nil {
				return nil, err
			}

			return doHTTPConnectHandshake(ctx, conn, addr, proxyURL, grpcUA)
		case "https":
			conn, err := (&tls.Dialer{
				NetDialer: NetDialerWithTCPKeepalive(),
				Config:    &tls.Config{},
			}).DialContext(ctx, "tcp", proxyURL.Host)
			if err != nil {
				return nil, err
			}

			return doHTTPConnectHandshake(ctx, conn, addr, proxyURL, grpcUA)
		default:
			return nil, fmt.Errorf("unsupported proxy scheme %q", proxyURL.Scheme)
		}
	}
}

// To read a response from a net.Conn, http.ReadResponse() takes a bufio.Reader.
// It's possible that this reader reads more than what's need for the response and stores
// those bytes in the buffer.
// bufConn wraps the original net.Conn and the bufio.Reader to make sure we don't lose the
// bytes in the buffer.
type bufConn struct {
	net.Conn

	r io.Reader
}

func (c *bufConn) Read(b []byte) (int, error) {
	return c.r.Read(b)
}

func basicAuth(username, password string) string {
	auth := username + ":" + password

	return base64.StdEncoding.EncodeToString([]byte(auth))
}

func doHTTPConnectHandshake(ctx context.Context, conn net.Conn, backendAddr string, proxyURL *url.URL, grpcUA string) (_ net.Conn, err error) {
	defer func() {
		if err != nil {
			conn.Close() //nolint:errcheck
		}
	}()

	req := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: backendAddr},
		Header: map[string][]string{"User-Agent": {grpcUA}},
	}

	if t := proxyURL.User; t != nil {
		u := t.Username()
		p, _ := t.Password()
		req.Header.Add(proxyAuthHeaderKey, "Basic "+basicAuth(u, p))
	}

	if err := sendHTTPRequest(ctx, req, conn); err != nil {
		return nil, fmt.Errorf("failed to write the HTTP request: %v", err)
	}

	r := bufio.NewReader(conn)

	resp, err := http.ReadResponse(r, req)
	if err != nil {
		return nil, fmt.Errorf("reading server HTTP response: %v", err)
	}

	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode != http.StatusOK {
		dump, err := httputil.DumpResponse(resp, true)
		if err != nil {
			return nil, fmt.Errorf("failed to do connect handshake, status code: %s", resp.Status)
		}

		return nil, fmt.Errorf("failed to do connect handshake, response: %q", dump)
	}

	// The buffer could contain extra bytes from the target server, so we can't
	// discard it. However, in many cases where the server waits for the client
	// to send the first message (e.g. when TLS is being used), the buffer will
	// be empty, so we can avoid the overhead of reading through this buffer.
	if r.Buffered() != 0 {
		return &bufConn{Conn: conn, r: r}, nil
	}

	return conn, nil
}

func sendHTTPRequest(ctx context.Context, req *http.Request, conn net.Conn) error {
	req = req.WithContext(ctx)
	if err := req.Write(conn); err != nil {
		return fmt.Errorf("failed to write the HTTP request: %v", err)
	}

	return nil
}

// TCP keepalive settings for the Talos API client connections.
//
// Most long-running Talos API calls are server-streaming (e.g. `Events`), so the client sends
// nothing at all once the request is on the wire. A peer which goes away without closing the
// connection - a node kexec'ed into a new kernel by an upgrade is the common case - is therefore
// invisible at the HTTP/2 level: it produces silence, not an error, and the connection stays
// `READY` forever.
//
// TCP keepalives probe the connection from below HTTP/2, so unlike gRPC keepalive pings they are
// never seen by the server and can't trip its keepalive enforcement policy on a connection which
// is idle but perfectly valid (e.g. while the node is pulling an image).
//
// Only `Idle` and `Interval` are set: those are the knobs supported across the platforms
// `talosctl` runs on, while the probe count is not (it is unavailable on OpenBSD and on Windows
// releases before 10 1709). Leaving the count at the OS default (8-10 probes) puts the detection
// time at around two minutes.
const (
	tcpKeepaliveIdle     = 30 * time.Second
	tcpKeepaliveInterval = 10 * time.Second
)

// NetDialerWithTCPKeepalive returns a net.Dialer that enables TCP keepalives on
// the underlying connection to detect peers which went away without closing the connection.
func NetDialerWithTCPKeepalive() *net.Dialer {
	return &net.Dialer{
		KeepAliveConfig: net.KeepAliveConfig{
			Enable:   true,
			Idle:     tcpKeepaliveIdle,
			Interval: tcpKeepaliveInterval,
			// not set: unsupported on some platforms, so the OS default applies
			Count: -1,
		},
	}
}
