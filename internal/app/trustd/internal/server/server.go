// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package server provides the trustd gRPC server.
package server

import (
	"context"
	"crypto/tls"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"google.golang.org/grpc"

	"github.com/siderolabs/talos/internal/app/trustd/internal/reg"
	"github.com/siderolabs/talos/pkg/grpc/factory"
	"github.com/siderolabs/talos/pkg/grpc/middleware/auth/basic"
	"github.com/siderolabs/talos/pkg/machinery/resources/secrets"
)

// Limits on the resources held by the clients.
//
// trustd doesn't request a client certificate, and the token is verified only when the whole request is received,
// so any peer which is able to connect can use up to these limits.
//
// A legitimate client sends a single request with a CSR (several KiB) per connection.
// The limits multiply (every connection might use all of them), and the total should fit into constants.CgroupTrustdMaxMemory.
const (
	// MaxConnections is the maximum number of open connections.
	MaxConnections = 256

	// MaxReadBytes is the maximum number of bytes read from all open connections.
	//
	// A request split into 1-byte frames takes about 4 times more memory than the number of bytes received.
	// It allows 16 KiB per connection with all connections open, while a legitimate client sends several KiB
	// (about 12 KiB with an ML-DSA key), including the TLS handshake.
	MaxReadBytes = 4 * 1024 * 1024

	// MaxConcurrentStreams is the maximum number of concurrent requests per connection.
	MaxConcurrentStreams = 1

	// MaxRecvMsgSize is the maximum size of the request, both compressed and uncompressed.
	MaxRecvMsgSize = 64 * 1024

	// MaxHeaderListSize is the maximum size of the request headers.
	MaxHeaderListSize = 8 * 1024

	// windowSize is the HTTP/2 flow control window, i.e. the maximum amount of data buffered before it is read by the handler.
	//
	// This is the minimum value supported by gRPC.
	windowSize = 65535

	// bufferSize is the size of the read and write buffers of each connection, the default is 32 KiB.
	bufferSize = 4 * 1024
)

// New creates the trustd gRPC server.
func New(resources state.State, tlsConfig *tls.Config) *factory.Server {
	creds := basic.NewTokenCredentialsDynamic(tokenGetter(resources))

	return factory.NewServer(
		&reg.Registrator{Resources: resources},
		factory.WithDefaultLog(),
		factory.WithUnaryInterceptor(creds.UnaryInterceptor()),
		factory.WithStreamInterceptor(creds.StreamInterceptor()),
		factory.WithTLSConfig(tlsConfig),
		factory.WithMaxConnections(MaxConnections),
		factory.WithMaxReadBytes(MaxReadBytes),
		factory.ServerOptions(
			grpc.MaxConcurrentStreams(MaxConcurrentStreams),
			grpc.MaxRecvMsgSize(MaxRecvMsgSize),
			grpc.MaxHeaderListSize(MaxHeaderListSize),
			grpc.InitialWindowSize(windowSize),
			grpc.InitialConnWindowSize(windowSize),
			grpc.ReadBufferSize(bufferSize),
			grpc.WriteBufferSize(bufferSize),
		),
	)
}

func tokenGetter(state state.State) basic.TokenGetterFunc {
	return func(ctx context.Context) (string, error) {
		osRoot, err := safe.StateGet[*secrets.OSRoot](ctx, state, resource.NewMetadata(secrets.NamespaceName, secrets.OSRootType, secrets.OSRootID, resource.VersionUndefined))
		if err != nil {
			return "", err
		}

		return osRoot.TypedSpec().Token, nil
	}
}
