// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package factory

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"

	grpc_recovery "github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/recovery"
	_ "github.com/siderolabs/proto-codec/codec" // register codec v2
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	grpclog "github.com/siderolabs/talos/pkg/grpc/middleware/log"
)

// Registrator describes the set of methods required in order for a concrete
// type to be used with the Listen function.
type Registrator interface {
	Register(*grpc.Server)
}

// Options is the functional options struct.
type Options struct {
	Address            string
	Port               int
	SocketPath         string
	Network            string
	ServerOptions      []grpc.ServerOption
	UnaryInterceptors  []grpc.UnaryServerInterceptor
	StreamInterceptors []grpc.StreamServerInterceptor
	Reflection         bool
	TLSConfig          *tls.Config
	MaxConnections     int
	MaxReadBytes       int
	logPrefix          string
	logDestination     io.Writer
	limiter            *connLimiter
}

// Server is a gRPC server which should be stopped with ServerGracefulStop.
type Server struct {
	*grpc.Server

	limiter *connLimiter
}

// Option is the functional option func.
type Option func(*Options)

// Address sets the listen address of the server.
func Address(a string) Option {
	return func(args *Options) {
		args.Address = a
	}
}

// Port sets the listen port of the server.
func Port(o int) Option {
	return func(args *Options) {
		args.Port = o
	}
}

// SocketPath sets the listen unix file socket path of the server.
func SocketPath(o string) Option {
	return func(args *Options) {
		args.SocketPath = o
	}
}

// Network sets the network type of the listener.
func Network(o string) Option {
	return func(args *Options) {
		args.Network = o
	}
}

// ServerOptions appends to the gRPC server options of the server.
func ServerOptions(o ...grpc.ServerOption) Option {
	return func(args *Options) {
		args.ServerOptions = append(args.ServerOptions, o...)
	}
}

// WithTLSConfig sets the TLS config of the server.
//
// It should be used instead of grpc.Creds for the servers listening on the network,
// as it also limits the size and the number of the TLS handshakes in progress.
func WithTLSConfig(config *tls.Config) Option {
	if config == nil {
		// don't fall back to serving without TLS
		panic("TLS config is required")
	}

	return func(args *Options) {
		args.TLSConfig = config
	}
}

// WithMaxConnections limits the number of open connections, it requires WithTLSConfig.
//
// When the limit is reached, the oldest connection is closed to accept the new one, so it should be used only for
// the servers which don't authenticate the clients with TLS, and which don't have long-lived connections.
func WithMaxConnections(n int) Option {
	return func(args *Options) {
		args.MaxConnections = n
	}
}

// WithMaxReadBytes limits the total number of bytes read from all open connections, it requires WithMaxConnections.
//
// gRPC might use several times more memory than the size of the data received (e.g. if it is split into many small frames),
// and this limits the memory usage no matter what is sent.
//
// When the limit is reached, the connection which has sent the most is closed.
func WithMaxReadBytes(n int) Option {
	return func(args *Options) {
		args.MaxReadBytes = n
	}
}

// WithUnaryInterceptor appends to the list of gRPC server unary interceptors.
func WithUnaryInterceptor(i grpc.UnaryServerInterceptor) Option {
	return func(args *Options) {
		args.UnaryInterceptors = append(args.UnaryInterceptors, i)
	}
}

// WithStreamInterceptor appends to the list of gRPC server stream interceptors.
func WithStreamInterceptor(i grpc.StreamServerInterceptor) Option {
	return func(args *Options) {
		args.StreamInterceptors = append(args.StreamInterceptors, i)
	}
}

// WithLog sets up request logging to specified destination.
func WithLog(prefix string, w io.Writer) Option {
	return func(args *Options) {
		args.logPrefix = prefix
		args.logDestination = w
	}
}

// WithDefaultLog sets up request logging to default destination.
func WithDefaultLog() Option {
	return func(args *Options) {
		args.logDestination = log.Writer()
	}
}

// WithReflection enables gRPC reflection APIs: https://github.com/grpc/grpc/blob/master/doc/server-reflection.md
func WithReflection() Option {
	return func(args *Options) {
		args.Reflection = true
	}
}

func recoveryHandler(logger *log.Logger) grpc_recovery.RecoveryHandlerFunc {
	return func(p any) error {
		if logger != nil {
			logger.Printf("panic: %v\n%s", p, string(debug.Stack()))
		}

		return status.Errorf(codes.Internal, "%v", p)
	}
}

// NewDefaultOptions initializes the Options struct with default values.
func NewDefaultOptions(setters ...Option) *Options {
	opts := &Options{
		Network:    "tcp",
		SocketPath: "/run/factory/factory.sock",
	}

	for _, setter := range setters {
		setter(opts)
	}

	var logger *log.Logger

	if opts.logDestination != nil {
		logger = log.New(opts.logDestination, opts.logPrefix, log.Flags())
	}

	// Recovery is installed as the first middleware in the chain to handle panics (via defer and recover()) in all subsequent middlewares.
	recoveryOpt := grpc_recovery.WithRecoveryHandler(recoveryHandler(logger))
	opts.UnaryInterceptors = append(
		[]grpc.UnaryServerInterceptor{grpc_recovery.UnaryServerInterceptor(recoveryOpt)},
		opts.UnaryInterceptors...,
	)
	opts.StreamInterceptors = append(
		[]grpc.StreamServerInterceptor{grpc_recovery.StreamServerInterceptor(recoveryOpt)},
		opts.StreamInterceptors...,
	)

	if logger != nil {
		// Logging is installed as the first middleware (even before recovery middleware) in the chain
		// so that request in the form it was received and status sent on the wire is logged (error/success).
		// It also tracks the whole duration of the request, including other middleware overhead.
		logMiddleware := grpclog.NewMiddleware(logger)
		opts.UnaryInterceptors = append(
			[]grpc.UnaryServerInterceptor{logMiddleware.UnaryInterceptor()},
			opts.UnaryInterceptors...,
		)
		opts.StreamInterceptors = append(
			[]grpc.StreamServerInterceptor{logMiddleware.StreamInterceptor()},
			opts.StreamInterceptors...,
		)
	}

	if opts.MaxConnections > 0 && opts.TLSConfig == nil {
		panic("WithMaxConnections requires WithTLSConfig")
	}

	if opts.MaxReadBytes > 0 && opts.MaxConnections == 0 {
		panic("WithMaxReadBytes requires WithMaxConnections")
	}

	if opts.TLSConfig != nil {
		opts.limiter = newConnLimiter(credentials.NewTLS(opts.TLSConfig), opts.MaxConnections, opts.MaxReadBytes)
		opts.ServerOptions = append(opts.ServerOptions, grpc.Creds(opts.limiter))
	}

	// the last option wins, so put the defaults first to allow overriding them
	opts.ServerOptions = slices.Concat(
		[]grpc.ServerOption{
			grpc.InitialWindowSize(65535 * 32),
			grpc.InitialConnWindowSize(65535 * 16),
		},
		opts.ServerOptions,
	)

	opts.ServerOptions = append(
		opts.ServerOptions,
		grpc.ChainUnaryInterceptor(opts.UnaryInterceptors...),
		grpc.ChainStreamInterceptor(opts.StreamInterceptors...),
	)

	return opts
}

// NewServer builds grpc server and binds it to the Registrator.
func NewServer(r Registrator, setters ...Option) *Server {
	opts := NewDefaultOptions(setters...)

	server := grpc.NewServer(opts.ServerOptions...)
	r.Register(server)

	if opts.Reflection {
		reflection.Register(server)
	}

	return &Server{
		Server:  server,
		limiter: opts.limiter,
	}
}

// NewListener builds listener for grpc server.
func NewListener(ctx context.Context, setters ...Option) (net.Listener, error) {
	opts := NewDefaultOptions(setters...)

	if opts.Network == "tcp" && opts.Port == 0 {
		return nil, errors.New("a port is required for TCP listener")
	}

	var address string

	switch opts.Network {
	case "unix":
		address = opts.SocketPath

		// Unlink the address or we will get the error:
		// bind: address already in use.
		if _, err := os.Stat(address); err == nil {
			if err := os.Remove(address); err != nil {
				return nil, err
			}
		}

		// Make any dirs on the path to the listening socket.
		if err := os.MkdirAll(filepath.Dir(address), 0o700); err != nil {
			return nil, fmt.Errorf("error creating containing directory for the file socket; %w", err)
		}
	case "tcp":
		address = net.JoinHostPort(opts.Address, strconv.Itoa(opts.Port))
	default:
		return nil, fmt.Errorf("unknown network: %s", opts.Network)
	}

	return (&net.ListenConfig{}).Listen(ctx, opts.Network, address)
}

// ListenAndServe configures TLS for mutual authentication by loading the CA into a
// CertPool and configuring the server's policy for TLS Client Authentication.
// Once TLS is configured, the gRPC options are built to make use of the TLS
// configuration and the receiver (Server) is registered to the gRPC server.
// Finally the gRPC server is started.
func ListenAndServe(ctx context.Context, r Registrator, setters ...Option) (err error) {
	server := NewServer(r, setters...)

	listener, err := NewListener(ctx, setters...)
	if err != nil {
		return err
	}

	return server.Serve(listener)
}

// ServerGracefulStop the server with a timeout.
//
// Core gRPC doesn't support timeouts.
func ServerGracefulStop(server *Server, shutdownCtx context.Context) { //nolint:revive
	if server.limiter != nil {
		server.limiter.stop()
	}

	stopped := make(chan struct{})

	go func() {
		defer close(stopped)

		server.GracefulStop()
	}()

	select {
	case <-shutdownCtx.Done():
		if server.limiter != nil {
			server.limiter.stopAll()
		}

		server.Stop()
	case <-stopped:
		server.Stop()
	}
}
