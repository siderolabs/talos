// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package server_test

import (
	"bytes"
	"context"
	"crypto/tls"
	stdx509 "crypto/x509"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/impl/inmem"
	"github.com/siderolabs/crypto/x509"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/encoding/gzip"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/app/trustd/internal/server"
	"github.com/siderolabs/talos/pkg/grpc/gen"
	"github.com/siderolabs/talos/pkg/grpc/middleware/auth/basic"
	"github.com/siderolabs/talos/pkg/machinery/api/security"
	"github.com/siderolabs/talos/pkg/machinery/config"
	gensecrets "github.com/siderolabs/talos/pkg/machinery/config/generate/secrets"
	"github.com/siderolabs/talos/pkg/machinery/resources/secrets"
)

const token = "test-token"

func startServer(t *testing.T, caOpts ...x509.Option) (string, *x509.CertificateAuthority) {
	t.Helper()

	ca, err := gensecrets.NewTalosCA(time.Now(), config.TalosVersionCurrent, caOpts...)
	require.NoError(t, err)

	resources := state.WrapCore(inmem.NewState())

	osRoot := secrets.NewOSRoot(secrets.OSRootID)
	osRoot.TypedSpec().IssuingCA = &x509.PEMEncodedCertificateAndKey{Crt: ca.CrtPEM, Key: ca.KeyPEM}
	osRoot.TypedSpec().AcceptedCAs = []*x509.PEMEncodedCertificate{{Crt: ca.CrtPEM}}
	osRoot.TypedSpec().Token = token
	require.NoError(t, resources.Create(t.Context(), osRoot))

	serverCert, err := x509.NewKeyPair(
		ca,
		x509.IPAddresses([]net.IP{net.IPv4(127, 0, 0, 1)}),
		x509.ExtKeyUsage([]stdx509.ExtKeyUsage{stdx509.ExtKeyUsageServerAuth}),
	)
	require.NoError(t, err)

	srv := server.New(resources, &tls.Config{Certificates: []tls.Certificate{*serverCert.Certificate}})

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go srv.Serve(listener) //nolint:errcheck

	t.Cleanup(srv.Stop)

	return listener.Addr().String(), ca
}

func connect(t *testing.T, address string, ca *x509.CertificateAuthority) *grpc.ClientConn {
	t.Helper()

	conn, err := basic.NewConnection(address, basic.NewTokenCredentials(token), []*x509.PEMEncodedCertificate{{Crt: ca.CrtPEM}})
	require.NoError(t, err)

	t.Cleanup(func() { conn.Close() }) //nolint:errcheck

	return conn
}

// assertIssuesCertificate requests a certificate the same way the workers do.
func assertIssuesCertificate(t *testing.T, address string, ca *x509.CertificateAuthority) {
	t.Helper()

	generator, err := gen.NewRemoteGenerator(token, []string{address}, []*x509.PEMEncodedCertificate{{Crt: ca.CrtPEM}})
	require.NoError(t, err)

	defer generator.Close() //nolint:errcheck

	// the number of SANs is way above what a node has
	dnsNames := make([]string, 256)
	for i := range dnsNames {
		dnsNames[i] = strings.Repeat("a", 63) + ".example.com"
	}

	csr, _, err := x509.NewCSRAndIdentityFromCA(ca.Crt, x509.CommonName("worker"), x509.DNSNames(dnsNames))
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	_, crt, err := generator.IdentityContext(ctx, csr)
	require.NoError(t, err)
	assert.NotEmpty(t, crt)
}

func TestCertificate(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		opts []x509.Option
	}{
		{name: "default"},
		{name: "RSA", opts: []x509.Option{x509.RSA(true)}},
		{name: "ML-DSA", opts: []x509.Option{x509.MLDSA(true)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			address, ca := startServer(t, test.opts...)

			assertIssuesCertificate(t, address, ca)
		})
	}
}

func TestRequestLimits(t *testing.T) {
	t.Parallel()

	address, ca := startServer(t)
	client := security.NewSecurityServiceClient(connect(t, address, ca))

	largeRequest := &security.CertificateRequest{Csr: make([]byte, server.MaxRecvMsgSize)}

	_, err := client.Certificate(t.Context(), largeRequest)
	assert.Equal(t, codes.ResourceExhausted, status.Code(err), "%v", err)

	// the limit applies to the uncompressed size as well
	_, err = client.Certificate(t.Context(), largeRequest, grpc.UseCompressor(gzip.Name))
	assert.Equal(t, codes.ResourceExhausted, status.Code(err), "%v", err)

	_, err = client.Certificate(
		metadata.AppendToOutgoingContext(t.Context(), "large", strings.Repeat("a", server.MaxHeaderListSize)),
		&security.CertificateRequest{},
	)
	assert.ErrorContains(t, err, "header list size")

	assertIssuesCertificate(t, address, ca)
}

func TestConcurrentStreamsLimit(t *testing.T) {
	t.Parallel()

	address, ca := startServer(t)
	conn := connect(t, address, ca)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	openStream := func(ctx context.Context) error {
		// the request message is never sent, so the request is never finished
		_, err := conn.NewStream(ctx, &grpc.StreamDesc{ClientStreams: true}, security.SecurityService_Certificate_FullMethodName)

		return err
	}

	for range server.MaxConcurrentStreams {
		require.NoError(t, openStream(ctx))
	}

	blockedCtx, blockedCancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer blockedCancel()

	assert.Equal(t, codes.DeadlineExceeded, status.Code(openStream(blockedCtx)))

	// other connections are not affected
	assertIssuesCertificate(t, address, ca)
}

func TestConnectionsLimit(t *testing.T) {
	t.Parallel()

	address, ca := startServer(t)

	tlsConfig := basic.NewTLSConfig([]*x509.PEMEncodedCertificate{{Crt: ca.CrtPEM}})
	tlsConfig.NextProtos = []string{"h2"}

	dialer := tls.Dialer{Config: tlsConfig}

	// idle connections which don't send any requests
	for range server.MaxConnections + 10 {
		conn, err := dialer.DialContext(t.Context(), "tcp", address)
		require.NoError(t, err)

		t.Cleanup(func() { conn.Close() }) //nolint:errcheck
	}

	assertIssuesCertificate(t, address, ca)
}

// smallFramesRequest builds an unfinished request sent as 1-byte frames, for which gRPC uses much more memory than its size.
func smallFramesRequest(t *testing.T) []byte {
	t.Helper()

	var headers, buf bytes.Buffer

	encoder := hpack.NewEncoder(&headers)

	for _, field := range []hpack.HeaderField{
		{Name: ":method", Value: "POST"},
		{Name: ":scheme", Value: "https"},
		{Name: ":path", Value: security.SecurityService_Certificate_FullMethodName},
		{Name: ":authority", Value: "trustd"},
		{Name: "content-type", Value: "application/grpc"},
		{Name: "te", Value: "trailers"},
	} {
		require.NoError(t, encoder.WriteField(field))
	}

	buf.WriteString(http2.ClientPreface)

	framer := http2.NewFramer(&buf, nil)
	require.NoError(t, framer.WriteSettings())
	require.NoError(t, framer.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: headers.Bytes(), EndHeaders: true}))
	// the message of 64 KiB
	require.NoError(t, framer.WriteData(1, false, []byte{0, 0, 1, 0, 0}))

	for range 60000 {
		require.NoError(t, framer.WriteData(1, false, []byte{0}))
	}

	return buf.Bytes()
}

//nolint:paralleltest // measures the heap size
func TestSmallFramesMemoryUsage(t *testing.T) {
	const (
		connections = 60
		// without the limit, it takes more than 100 MiB
		maxHeapGrowth = 48 * 1024 * 1024
	)

	address, ca := startServer(t)

	tlsConfig := basic.NewTLSConfig([]*x509.PEMEncodedCertificate{{Crt: ca.CrtPEM}})
	tlsConfig.NextProtos = []string{"h2"}

	dialer := tls.Dialer{Config: tlsConfig}
	request := smallFramesRequest(t)

	heapSize := func() int64 {
		var stats runtime.MemStats

		runtime.GC()
		runtime.ReadMemStats(&stats)

		return int64(stats.HeapAlloc)
	}

	before := heapSize()

	for range connections {
		conn, err := dialer.DialContext(t.Context(), "tcp", address)
		require.NoError(t, err)

		t.Cleanup(func() { conn.Close() }) //nolint:errcheck

		conn.Write(request) //nolint:errcheck // the server might close the connection
	}

	// let the server process everything it has received
	time.Sleep(500 * time.Millisecond)

	assert.Less(t, heapSize()-before, int64(maxHeapGrowth))

	assertIssuesCertificate(t, address, ca)
}
