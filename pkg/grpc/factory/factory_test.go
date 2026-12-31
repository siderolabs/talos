// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package factory_test

import (
	"context"
	"crypto/tls"
	stdx509 "crypto/x509"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/siderolabs/crypto/x509"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/pkg/grpc/factory"
)

// maxPendingHandshakes matches the limit in the package.
const maxPendingHandshakes = 256

type healthService struct{}

func (healthService) Register(server *grpc.Server) {
	healthpb.RegisterHealthServer(server, health.NewServer())
}

// startServer starts a server which requires client certificates, and returns its address and the client TLS config.
//
// ML-DSA-87 is used, as it has the largest handshake of all supported key types.
func startServer(t *testing.T, opts ...factory.Option) (string, *tls.Config) {
	t.Helper()

	_, address, clientConfig := newServer(t, opts...)

	return address, clientConfig
}

func newServer(t *testing.T, opts ...factory.Option) (*factory.Server, string, *tls.Config) {
	t.Helper()

	ca, err := x509.NewSelfSignedCertificateAuthority(x509.SignatureAlgorithm(stdx509.MLDSA87))
	require.NoError(t, err)

	serverCert, err := x509.NewKeyPair(
		ca,
		x509.IPAddresses([]net.IP{net.IPv4(127, 0, 0, 1)}),
		x509.ExtKeyUsage([]stdx509.ExtKeyUsage{stdx509.ExtKeyUsageServerAuth}),
	)
	require.NoError(t, err)

	clientCert, err := x509.NewKeyPair(
		ca,
		x509.CommonName("client"),
		x509.ExtKeyUsage([]stdx509.ExtKeyUsage{stdx509.ExtKeyUsageClientAuth}),
	)
	require.NoError(t, err)

	// send the CA as well, so that the client sends the largest handshake we expect
	clientChain := *clientCert.Certificate
	clientChain.Certificate = append(clientChain.Certificate[:1:1], ca.Crt.Raw)

	caPool := stdx509.NewCertPool()
	caPool.AddCert(ca.Crt)

	server := factory.NewServer(
		healthService{},
		append([]factory.Option{
			factory.WithTLSConfig(&tls.Config{
				Certificates: []tls.Certificate{*serverCert.Certificate},
				ClientCAs:    caPool,
				ClientAuth:   tls.RequireAndVerifyClientCert,
				MinVersion:   tls.VersionTLS13,
			}),
		}, opts...)...,
	)

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go server.Serve(listener) //nolint:errcheck

	t.Cleanup(server.Stop)

	return server, listener.Addr().String(), &tls.Config{
		Certificates: []tls.Certificate{clientChain},
		RootCAs:      caPool,
	}
}

func dial(t *testing.T, address string) net.Conn {
	t.Helper()

	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
	require.NoError(t, err)

	t.Cleanup(func() { conn.Close() }) //nolint:errcheck

	return conn
}

// isClosed checks if the server closes the connection before the timeout.
func isClosed(t *testing.T, conn net.Conn, timeout time.Duration) bool {
	t.Helper()

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(timeout)))

	_, err := io.Copy(io.Discard, conn)

	return !errors.Is(err, os.ErrDeadlineExceeded)
}

func countClosed(t *testing.T, conns []net.Conn) int {
	t.Helper()

	var closed int

	for _, conn := range conns {
		if isClosed(t, conn, time.Millisecond) {
			closed++
		}
	}

	return closed
}

func newClient(t *testing.T, address string, clientConfig *tls.Config) healthpb.HealthClient {
	t.Helper()

	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(credentials.NewTLS(clientConfig)))
	require.NoError(t, err)

	t.Cleanup(func() { conn.Close() }) //nolint:errcheck

	return healthpb.NewHealthClient(conn)
}

func assertServes(t *testing.T, client healthpb.HealthClient) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	// the request is larger than the handshake limit, which should not apply after the handshake
	_, err := client.Check(ctx, &healthpb.HealthCheckRequest{
		Service: strings.Repeat("a", 256*1024),
	})
	assert.Equal(t, codes.NotFound, status.Code(err), "%v", err)
}

func TestHandshakeSizeLimit(t *testing.T) {
	t.Parallel()

	address, clientConfig := startServer(t)

	conn := dial(t, address)

	// ClientHello of 60000 bytes split into the records of 10000 bytes, without the last record
	fragment := make([]byte, 10000)

	for i := range 5 {
		record := append([]byte{22, 3, 1, 10000 >> 8, 10000 & 0xff}, fragment...)

		if i == 0 {
			copy(record[5:], []byte{1, 0, (60000 - 4) >> 8, (60000 - 4) & 0xff})
		}

		if _, err := conn.Write(record); err != nil {
			// already closed by the server
			break
		}
	}

	assert.True(t, isClosed(t, conn, 10*time.Second))

	assertServes(t, newClient(t, address, clientConfig))
}

func TestPendingHandshakesLimit(t *testing.T) {
	t.Parallel()

	const extra = 50

	address, clientConfig := startServer(t)

	// the established connection should not be affected by the limit
	established := newClient(t, address, clientConfig)
	assertServes(t, established)

	conns := make([]net.Conn, 0, maxPendingHandshakes+extra)

	for range cap(conns) {
		conns = append(conns, dial(t, address))
	}

	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		assert.Equal(collect, extra, countClosed(t, conns))
	}, 10*time.Second, 100*time.Millisecond)

	// new clients can still connect
	assertServes(t, newClient(t, address, clientConfig))
	assertServes(t, established)
}

func TestMaxConnections(t *testing.T) {
	t.Parallel()

	const (
		maxConnections = 4
		extra          = 3
	)

	address, clientConfig := startServer(t, factory.WithMaxConnections(maxConnections))

	tlsConfig := clientConfig.Clone()
	tlsConfig.ServerName = "127.0.0.1"
	tlsConfig.NextProtos = []string{"h2"}

	connect := func() net.Conn {
		conn := tls.Client(dial(t, address), tlsConfig)
		require.NoError(t, conn.HandshakeContext(t.Context()))

		return conn
	}

	// closed connections should not count towards the limit
	oldest := connect()

	for range 2 * maxConnections {
		conn := connect()
		// complete the HTTP/2 preface, so that the server notices that the connection is closed
		_, err := conn.Write([]byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\x00\x00\x00\x04\x00\x00\x00\x00\x00"))
		require.NoError(t, err)
		require.NoError(t, conn.Close())

		time.Sleep(50 * time.Millisecond)
	}

	assert.False(t, isClosed(t, oldest, 100*time.Millisecond))

	conns := make([]net.Conn, 0, maxConnections+extra)

	for range cap(conns) {
		conns = append(conns, connect())
	}

	for i, conn := range conns {
		if i < extra {
			assert.True(t, isClosed(t, conn, 10*time.Second), "connection %d", i)
		} else {
			assert.False(t, isClosed(t, conn, 100*time.Millisecond), "connection %d", i)
		}
	}

	assertServes(t, newClient(t, address, clientConfig))
}

func TestMaxReadBytes(t *testing.T) {
	t.Parallel()

	address, clientConfig := startServer(t, factory.WithMaxConnections(16), factory.WithMaxReadBytes(256*1024))

	tlsConfig := clientConfig.Clone()
	tlsConfig.ServerName = "127.0.0.1"
	tlsConfig.NextProtos = []string{"h2"}

	connect := func() net.Conn {
		conn := tls.Client(dial(t, address), tlsConfig)
		require.NoError(t, conn.HandshakeContext(t.Context()))

		return conn
	}

	small, large := connect(), connect()

	_, err := large.Write([]byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\x00\x00\x00\x04\x00\x00\x00\x00\x00"))
	require.NoError(t, err)

	// frames of unknown type are ignored by the server
	frame := append([]byte{0, 0x20, 0, 0xff, 0, 0, 0, 0, 0}, make([]byte, 0x2000)...)

	for range 64 {
		if _, err = large.Write(frame); err != nil {
			// already closed by the server
			break
		}
	}

	assert.True(t, isClosed(t, large, 10*time.Second))
	assert.False(t, isClosed(t, small, 100*time.Millisecond))
}

func TestGracefulStop(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		opts []factory.Option
		// connect opens a connection which blocks the server from stopping
		connect func(t *testing.T, address string, tlsConfig *tls.Config)

		shutdownTimeout time.Duration
	}{
		{
			name: "pending TLS handshake",
			connect: func(t *testing.T, address string, _ *tls.Config) {
				dial(t, address)
			},
			// should be closed immediately
			shutdownTimeout: time.Minute,
		},
		{
			name: "pending HTTP/2 handshake",
			connect: func(t *testing.T, address string, tlsConfig *tls.Config) {
				require.NoError(t, tls.Client(dial(t, address), tlsConfig).HandshakeContext(t.Context()))
			},
			shutdownTimeout: 500 * time.Millisecond,
		},
		{
			name: "pending HTTP/2 handshake with connection limit",
			opts: []factory.Option{factory.WithMaxConnections(16)},
			connect: func(t *testing.T, address string, tlsConfig *tls.Config) {
				require.NoError(t, tls.Client(dial(t, address), tlsConfig).HandshakeContext(t.Context()))
			},
			shutdownTimeout: 500 * time.Millisecond,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			server, address, clientConfig := newServer(t, test.opts...)

			tlsConfig := clientConfig.Clone()
			tlsConfig.ServerName = "127.0.0.1"
			tlsConfig.NextProtos = []string{"h2"}

			test.connect(t, address, tlsConfig)

			// make sure the server has accepted the connection
			assertServes(t, newClient(t, address, clientConfig))

			ctx, cancel := context.WithTimeout(context.Background(), test.shutdownTimeout)
			defer cancel()

			start := time.Now()

			factory.ServerGracefulStop(server, ctx)

			assert.Less(t, time.Since(start), 10*time.Second)
		})
	}
}

func TestInvalidOptions(t *testing.T) {
	t.Parallel()

	assert.Panics(t, func() { factory.WithTLSConfig(nil) })
	assert.Panics(t, func() { factory.NewServer(healthService{}, factory.WithMaxConnections(1)) })
	assert.Panics(t, func() {
		factory.NewServer(healthService{}, factory.WithTLSConfig(&tls.Config{}), factory.WithMaxReadBytes(1))
	})
}

// stallingConn blocks writes once stalled until it is closed, as if the peer stopped receiving.
type stallingConn struct {
	net.Conn

	stalled   atomic.Bool
	closed    chan struct{}
	closeOnce sync.Once
}

func (c *stallingConn) Write(b []byte) (int, error) {
	if c.stalled.Load() {
		<-c.closed

		return 0, net.ErrClosed
	}

	return c.Conn.Write(b)
}

func (c *stallingConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })

	return c.Conn.Close()
}

func (c *stallingConn) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

type stallingListener struct {
	net.Listener

	conns chan *stallingConn
}

func (l *stallingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}

	stalling := &stallingConn{Conn: conn, closed: make(chan struct{})}
	l.conns <- stalling

	return stalling, nil
}

// connectStalling establishes an HTTP/2 connection, and returns both sides of it.
func connectStalling(t *testing.T, server *factory.Server, clientConfig *tls.Config) (*tls.Conn, *stallingConn) {
	t.Helper()

	tcpListener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	listener := &stallingListener{Listener: tcpListener, conns: make(chan *stallingConn, 1)}

	go server.Serve(listener) //nolint:errcheck

	tlsConfig := clientConfig.Clone()
	tlsConfig.ServerName = "127.0.0.1"
	tlsConfig.NextProtos = []string{"h2"}

	client := tls.Client(dial(t, listener.Addr().String()), tlsConfig)
	require.NoError(t, client.HandshakeContext(t.Context()))
	require.NoError(t, client.SetDeadline(time.Now().Add(10*time.Second)))

	conn := <-listener.conns

	t.Cleanup(func() { conn.Close() }) //nolint:errcheck

	_, err = client.Write([]byte(http2.ClientPreface))
	require.NoError(t, err)
	require.NoError(t, http2.NewFramer(client, nil).WriteSettings())

	return client, conn
}

// waitForFrame reads the frames until the one with the type.
func waitForFrame(t *testing.T, framer *http2.Framer, frameType http2.FrameType) {
	t.Helper()

	for {
		frame, err := framer.ReadFrame()
		require.NoError(t, err)

		if frame.Header().Type == frameType {
			return
		}
	}
}

func TestMaxConnectionsStalledClose(t *testing.T) {
	t.Parallel()

	server, address, clientConfig := newServer(t, factory.WithMaxConnections(1))

	client, conn := connectStalling(t, server, clientConfig)
	framer := http2.NewFramer(client, client)

	require.NoError(t, framer.WritePing(false, [8]byte{}))
	waitForFrame(t, framer, http2.FramePing)

	conn.stalled.Store(true)

	// the frame is too large, so the server closes the connection, but it can't send the TLS alert
	_, err := client.Write([]byte{0xff, 0xff, 0xff, 0, 0, 0, 0, 0, 1})
	require.NoError(t, err)

	time.Sleep(500 * time.Millisecond)

	// the connection should be still counted, so it should be closed to accept the new one
	assertServes(t, newClient(t, address, clientConfig))
	assert.True(t, conn.isClosed())
}

func TestMaxReadBytesStalledClose(t *testing.T) {
	t.Parallel()

	const maxReadBytes = 1024 * 1024

	server, address, clientConfig := newServer(t, factory.WithMaxConnections(16), factory.WithMaxReadBytes(maxReadBytes))

	client, conn := connectStalling(t, server, clientConfig)
	framer := http2.NewFramer(client, client)

	// the server closes the connection because of too many pings in a second after sending GOAWAY, and it still reads from it
	for range 10 {
		require.NoError(t, framer.WritePing(false, [8]byte{}))
	}

	waitForFrame(t, framer, http2.FrameGoAway)

	conn.stalled.Store(true)

	time.Sleep(1500 * time.Millisecond)

	for range 2 * maxReadBytes / 8192 {
		// frames of unknown type are ignored by the server
		if err := framer.WriteRawFrame(0xff, 0, 0, make([]byte, 8192)); err != nil {
			// already closed by the server
			break
		}
	}

	time.Sleep(200 * time.Millisecond)

	// the data received while closing the connection should not count forever
	assertServes(t, newClient(t, address, clientConfig))
}
