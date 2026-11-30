// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package machined provides machined implementation.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/hashicorp/go-cleanhttp"
	"github.com/siderolabs/go-blockdevice/v2/devicemapper"
	"github.com/siderolabs/go-cmd/pkg/cmd/proc"
	"github.com/siderolabs/go-cmd/pkg/cmd/proc/reaper"
	debug "github.com/siderolabs/go-debug"
	"github.com/siderolabs/go-kmsg"
	"github.com/siderolabs/go-procfs/procfs"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/app/apid"
	"github.com/siderolabs/talos/internal/app/dashboard"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime/emergency"
	v1alpha1runtime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime/v1alpha1"
	"github.com/siderolabs/talos/internal/app/machined/pkg/sandboxd"
	startuptasks "github.com/siderolabs/talos/internal/app/machined/pkg/startup"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/services"
	"github.com/siderolabs/talos/internal/app/modprobe"
	"github.com/siderolabs/talos/internal/app/poweroff"
	"github.com/siderolabs/talos/internal/app/trustd"
	"github.com/siderolabs/talos/internal/pkg/containermode"
	"github.com/siderolabs/talos/internal/pkg/ctrltrace"
	"github.com/siderolabs/talos/internal/pkg/mount/v3"
	"github.com/siderolabs/talos/pkg/httpdefaults"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/version"
	"github.com/siderolabs/talos/pkg/startup"
)

func init() {
	// Patch a default HTTP client with updated transport to handle cases when default client is being used.
	//
	// The transport is built lazily, as it loads the trusted CA bundle, and most of the processes started
	// from this binary (apid, trustd, dashboard, etc.) never use the default HTTP client.
	http.DefaultClient.Transport = httpdefaults.LazyTransport(func() *http.Transport {
		return httpdefaults.PatchTransport(cleanhttp.DefaultPooledTransport())
	})
}

func recovery(ctx context.Context) {
	if r := recover(); r != nil {
		var (
			err error
			ok  bool
		)

		err, ok = r.(error)
		if ok {
			handle(ctx, err)
		}
	}
}

// syncNonVolatileStorageBuffers invokes unix.Sync and waits up to 30 seconds
// for it to finish.
//
// See http://man7.org/linux/man-pages/man2/reboot.2.html.
func syncNonVolatileStorageBuffers() {
	syncdone := make(chan struct{})

	go func() {
		defer close(syncdone)

		unix.Sync()
	}()

	log.Printf("waiting for sync...")

	for i := 29; i >= 0; i-- {
		select {
		case <-syncdone:
			log.Printf("sync done")

			return
		case <-time.After(time.Second):
		}

		if i != 0 {
			log.Printf("waiting %d more seconds for sync to finish", i)
		}
	}

	log.Printf("sync hasn't completed in time, aborting...")
}

// removeAllDeviceMapperDevices removes every device-mapper device which is not in use.
//
// The kernel refuses to remove a device which is open (still mounted, or holding another
// device-mapper device stacked on top of it) with EBUSY, so such devices are left alone.
// A device under a stack becomes removable once the device above it is gone, so removal
// is repeated as long as the previous round removed something.
//
//nolint:gocyclo
func removeAllDeviceMapperDevices() {
	// a bound for the case of devices being created concurrently, it is way above any sane stack depth
	const maxRounds = 32

	if containermode.InContainer() {
		// /dev/mapper/control would be the host's one
		return
	}

	dm, err := devicemapper.NewControl()
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("error opening device-mapper control: %s", err)
		}

		return
	}

	defer dm.Close() //nolint:errcheck

	for range maxRounds {
		devices, err := dm.ListDevices()
		if err != nil {
			log.Printf("error listing device-mapper devices: %s", err)

			return
		}

		removed := 0

		for _, device := range devices {
			if err = dm.RemoveDevice(devicemapper.ByName(device.Name)); err != nil {
				// EBUSY: in use, ENXIO: gone since the listing
				if !errors.Is(err, unix.EBUSY) && !errors.Is(err, unix.ENXIO) {
					log.Printf("error removing device-mapper device: %s", err)
				}

				continue
			}

			log.Printf("removed device-mapper device %s", device.Name)

			removed++
		}

		if removed == 0 {
			if busy := len(devices); busy > 0 {
				log.Printf("%d device-mapper device(s) are still in use", busy)
			}

			return
		}
	}
}

//nolint:gocyclo
func handle(ctx context.Context, err error) {
	rebootCmd := int(emergency.RebootCmd.Load())

	if rebootErr, ok := errors.AsType[runtime.RebootError](err); ok {
		// not a failure, but wrapped reboot command
		rebootCmd = rebootErr.Cmd

		err = nil
	}

	if err != nil {
		log.Print(err)
		revertBootloader(ctx)

		if p := procfs.ProcCmdline().Get(constants.KernelParamPanic).First(); p != nil {
			if *p == "0" {
				log.Printf("panic=0 kernel flag found, sleeping forever")

				rebootCmd = 0
			}
		}

		if rebootCmd == unix.LINUX_REBOOT_CMD_RESTART {
			for i := 10; i >= 0; i-- {
				log.Printf("rebooting in %d seconds\n", i)
				time.Sleep(1 * time.Second)
			}
		}
	}

	if err = proc.KillAll(); err != nil {
		log.Printf("error killing all procs: %s", err)
	}

	if err = mount.UnmountAll(); err != nil {
		log.Printf("error unmounting: %s", err)
	}

	removeAllDeviceMapperDevices()

	syncNonVolatileStorageBuffers()

	if rebootCmd == 0 {
		exitSignal := make(chan os.Signal, 1)

		signal.Notify(exitSignal, syscall.SIGINT, syscall.SIGTERM)

		<-exitSignal
	} else if unix.Reboot(rebootCmd) == nil {
		// Wait forever.
		select {}
	}
}

func runDebugServer(ctx context.Context) {
	const debugAddr = ":9982"

	debugLogFunc := func(msg string) {
		log.Print(msg)
	}

	if err := debug.ListenAndServe(ctx, debugAddr, debugLogFunc); err != nil {
		log.Fatalf("failed to start debug server: %s", err)
	}
}

func run() error {
	// Limit GOMAXPROCS.
	startup.LimitMaxProcs(constants.MachinedMaxProcs)

	// Start the controller runtime tracer (no-op unless enabled via `talos.trace=1`).
	//
	// This has to happen before the resource state is created, as the tracer wraps it.
	defer ctrltrace.Setup(version.Tag).Close() //nolint:errcheck

	// Initialize the controller without a config.
	c, err := v1alpha1runtime.NewController()
	if err != nil {
		return err
	}

	revertSetState(c.Runtime().State().V1Alpha2().Resources())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger, err := c.V1Alpha2().MakeLogger("early-startup")
	if err != nil {
		return err
	}

	start := time.Now()

	// Run startup tasks, and then run the entrypoint.
	return startuptasks.RunTasks(ctx, logger, c.Runtime(), append(
		startuptasks.DefaultTasks(),
		func(ctx context.Context, log *zap.Logger, _ runtime.Runtime, _ startuptasks.NextTaskFunc) error {
			logger.Info("early startup done", zap.Duration("duration", time.Since(start)))

			return runEntrypoint(ctx, c)
		},
	)...)
}

//nolint:gocyclo,cyclop
func runEntrypoint(ctx context.Context, c *v1alpha1runtime.Controller) (returnErr error) {
	errCh := make(chan error)

	var controllerWaitGroup sync.WaitGroup
	defer controllerWaitGroup.Wait() // wait for controller-runtime to finish before rebooting

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	drainer := runtime.NewDrainer()

	defer func() {
		drainCtx, drainCtxCancel := context.WithTimeout(context.Background(), time.Second*10)
		defer drainCtxCancel()

		if e := drainer.Drain(drainCtx); e != nil {
			log.Printf("WARNING: failed to drain controllers: %s", e)
		}
	}()

	go runDebugServer(ctx)

	// Run emergency volume cleanup on fatal errors before canceling the context,
	// so that the COSI controller runtime is still alive and can react to
	// volume lifecycle teardown.
	defer func() {
		if returnErr == nil {
			return
		}

		if _, ok := errors.AsType[runtime.RebootError](returnErr); ok { //nolint:errcheck
			// successful reboot/shutdown sequences already performed volume cleanup
			return
		}

		log.Printf("running emergency volume cleanup")

		emergencyCtx, emergencyCancel := context.WithTimeout(context.Background(), constants.EmergencyCleanupTimeout)
		defer emergencyCancel()

		if e := c.Run(emergencyCtx, runtime.SequenceEmergencyVolumeCleanup, nil, runtime.WithTakeover()); e != nil {
			log.Printf("WARNING: emergency volume cleanup failed: %s", e)
		}
	}()

	// Schedule service shutdown on any return.
	defer system.Services(c.Runtime()).Shutdown(ctx)

	// Start signal and ACPI listeners.
	go func() {
		if e := c.ListenForEvents(ctx); e != nil {
			log.Printf("WARNING: signals and ACPI events will be ignored: %s", e)
		}
	}()

	controllerWaitGroup.Go(func() {
		if e := c.V1Alpha2().Run(ctx, drainer); e != nil {
			ctrlErr := fmt.Errorf("fatal controller runtime error: %s", e)

			log.Printf("controller runtime goroutine error: %s", ctrlErr)

			errCh <- ctrlErr
		}

		log.Printf("controller runtime finished")
	})

	controllerWaitGroup.Go(func() {
		if e := c.Runtime().State().V1Alpha2().RunBackgroundCleanup(ctx); e != nil {
			errCh <- e
		}
	})

	// Load machined service.
	system.Services(c.Runtime()).Load(
		&services.Machined{Controller: c},
	)

	initializeCanceled := false

	// Initialize the machine.
	if err := c.Run(ctx, runtime.SequenceInitialize, nil); err != nil {
		if errors.Is(err, context.Canceled) {
			initializeCanceled = true
		} else {
			return err
		}
	}

	// If Initialize sequence was canceled, don't run any other sequence.
	if !initializeCanceled {
		// Perform an installation if required.
		if err := c.Run(ctx, runtime.SequenceInstall, nil); err != nil {
			return err
		}

		// Boot the machine.
		if err := c.Run(ctx, runtime.SequenceBoot, nil); err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
	}

	// Watch and handle runtime events.
	//nolint:errcheck
	_ = c.Runtime().Events().Watch(
		func(events <-chan runtime.EventInfo) {
			for {
				for event := range events {
					switch msg := event.Payload.(type) {
					case *machine.SequenceEvent:
						if msg.Error != nil {
							if msg.Error.GetCode() == common.Code_LOCKED ||
								msg.Error.GetCode() == common.Code_CANCELED {
								// ignore sequence lock and canceled errors, they're not fatal
								continue
							}

							errCh <- fmt.Errorf(
								"fatal sequencer error in %q sequence: %v",
								msg.GetSequence(),
								msg.GetError().String(),
							)
						}
					case *machine.RestartEvent:
						errCh <- runtime.RebootError{Cmd: int(msg.Cmd)}
					}
				}
			}
		},
	)

	return <-errCh
}

//nolint:gocyclo
func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	switch filepath.Base(os.Args[0]) {
	case "apid":
		apid.Main()

		return
	case "sandboxd":
		// PID 1 of the sandbox PID+mount namespace: forks the container-plane
		// services (cri, kubelet, pods) and walls them off from machined.
		sandboxd.Main()

		return
	case "trustd":
		trustd.Main()

		return
	// Azure uses the hv_utils kernel module to shutdown the node in hyper-v by calling perform_shutdown which will call orderly_poweroff which will call /sbin/poweroff.
	// Hyper-V restart requests call orderly_reboot which will call /sbin/reboot.
	case "poweroff", "shutdown", "reboot":
		// These are invoked by the kernel usermode helper (and machined is the static
		// usermode helper), which has no console, so set up kmsg logging to make the
		// invocation and its result visible in `talosctl dmesg`.
		if !containermode.InContainer() {
			kmsg.SetupLogger(nil, filepath.Base(os.Args[0]), nil) //nolint:errcheck // best effort logging to kmsg
		}

		log.Printf("usermode helper invoked as %q (args %v)", os.Args[0], os.Args[1:])

		poweroff.Main(os.Args)

		return
	case "dashboard":
		dashboard.Main()

		return
	case "modprobe":
		// The kernel invokes `/sbin/modprobe` via the static usermode helper (machined) to load a module
		// on demand (request_module()), e.g. when a driver loads a helper module while probing a device.
		//
		// The invocation itself is not logged, as userspace triggers requests for subsystem aliases
		// (e.g. a socket of an unsupported family) which are refused silently, like `modprobe -q` does.
		if !containermode.InContainer() {
			kmsg.SetupLogger(nil, "modprobe", nil) //nolint:errcheck // best effort logging to kmsg
		}

		modprobe.Main(os.Args)

		return
	case "init", "machined":
		// fall through to the main machined entrypoint
	default:
		// unknown name
		if !containermode.InContainer() {
			kmsg.SetupLogger(nil, "machined", nil) //nolint:errcheck // best effort logging to kmsg
		}

		log.Printf("unknown executable name %q (args %v)", os.Args[0], os.Args[1:])

		os.Exit(1) //nolint:gocritic // we don't care about defering context cancellation in this case
	}

	// Setup panic handler.
	defer recovery(ctx)

	// Initialize the process reaper.
	reaper.Run()

	defer reaper.Shutdown()

	handle(ctx, run())
}
