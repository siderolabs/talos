// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package trustd implements trustd functionality.
package trustd

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os/signal"
	"syscall"
	"time"

	"github.com/cosi-project/runtime/api/v1alpha1"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/protobuf/client"
	debug "github.com/siderolabs/go-debug"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/siderolabs/talos/internal/app/trustd/internal/provider"
	"github.com/siderolabs/talos/internal/app/trustd/internal/reg"
	"github.com/siderolabs/talos/internal/pkg/listenerset"
	"github.com/siderolabs/talos/pkg/grpc/factory"
	"github.com/siderolabs/talos/pkg/grpc/middleware/auth/basic"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/secrets"
	"github.com/siderolabs/talos/pkg/startup"
)

func runDebugServer(ctx context.Context) {
	const debugAddr = ":9983"

	debugLogFunc := func(msg string) {
		log.Print(msg)
	}

	if err := debug.ListenAndServe(ctx, debugAddr, debugLogFunc); err != nil {
		log.Fatalf("failed to start debug server: %s", err)
	}
}

// Main is the entrypoint into trustd.
func Main() {
	if err := trustdMain(); err != nil {
		log.Fatal(err)
	}
}

func trustdMain() error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	log.SetFlags(log.Lshortfile | log.Ldate | log.Lmicroseconds | log.Ltime)

	flag.Parse()

	go runDebugServer(ctx)

	startup.LimitMaxProcs(constants.TrustdMaxProcs)

	var err error

	runtimeConn, err := grpc.NewClient(
		"unix://"+constants.TrustdRuntimeSocketPath,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithNoProxy(),
	)
	if err != nil {
		return fmt.Errorf("failed to dial runtime connection: %w", err)
	}

	stateClient := v1alpha1.NewStateClient(runtimeConn)
	resources := state.WrapCore(client.NewAdapter(stateClient))

	tlsConfig, err := provider.NewTLSConfig(ctx, resources)
	if err != nil {
		return fmt.Errorf("failed to create remote certificate provider: %w", err)
	}

	serverTLSConfig, err := tlsConfig.ServerConfig()
	if err != nil {
		return fmt.Errorf("failed to create OS-level TLS configuration: %w", err)
	}

	creds := basic.NewTokenCredentialsDynamic(tokenGetter(resources))

	networkServer := factory.NewServer(
		&reg.Registrator{Resources: resources},
		factory.WithDefaultLog(),
		factory.WithUnaryInterceptor(creds.UnaryInterceptor()),
		factory.WithStreamInterceptor(creds.StreamInterceptor()),
		factory.ServerOptions(
			grpc.Creds(
				credentials.NewTLS(serverTLSConfig),
			),
		),
	)

	errGroup, ctx := errgroup.WithContext(ctx)

	errGroup.Go(func() error {
		return serveOnConfiguredAddresses(ctx, resources, networkServer)
	})

	errGroup.Go(func() error {
		return tlsConfig.Watch(ctx)
	})

	errGroup.Go(func() error {
		<-ctx.Done()

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()

		factory.ServerGracefulStop(networkServer, shutdownCtx)

		return nil
	})

	return errGroup.Wait()
}

// serveOnConfiguredAddresses serves on the addresses from the trustd service config, following its changes.
func serveOnConfiguredAddresses(ctx context.Context, resources state.State, server *grpc.Server) error {
	configWatchCh := make(chan safe.WrappedStateEvent[*runtime.TrustdServiceConfig])

	if err := safe.StateWatch(ctx, resources, runtime.NewTrustdServiceConfig().Metadata(), configWatchCh); err != nil {
		return fmt.Errorf("failed to set up watch for trustd service config: %w", err)
	}

	var listenConfig net.ListenConfig

	listeners := listenerset.New(
		ctx,
		server,
		func(ctx context.Context, address netip.Addr) (net.Listener, error) {
			return listenConfig.Listen(ctx, "tcp", netip.AddrPortFrom(address, constants.TrustdPort).String())
		},
		log.Printf,
	)
	defer listeners.Close()

	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-listeners.Err():
			return err
		case event := <-configWatchCh:
			if stop, err := handleConfigEvent(ctx, listeners, event); stop || err != nil {
				return err
			}
		}
	}
}

// handleConfigEvent reconciles the listeners with the trustd service config event, and reports whether to stop serving.
func handleConfigEvent(ctx context.Context, listeners *listenerset.Set, event safe.WrappedStateEvent[*runtime.TrustdServiceConfig]) (stop bool, err error) {
	switch event.Type() {
	case state.Created, state.Updated:
		cfg, err := event.Resource()
		if err != nil {
			return true, fmt.Errorf("failed to get trustd service config from watch event: %w", err)
		}

		listeners.Reconcile(cfg.TypedSpec().ListenAddresses)
	case state.Errored:
		select {
		case <-ctx.Done():
			// the watch is canceled on shutdown, which is not an error
			return true, nil
		default:
			// otherwise fail trustd, as it would stop listening while still running
			return true, fmt.Errorf("trustd service config watch error: %w", event.Error())
		}
	case state.Destroyed:
		// node addresses are gone: stop listening until the config is published again
		listeners.Reconcile(nil)
	case state.Bootstrapped, state.Noop:
	}

	return false, nil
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
