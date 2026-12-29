// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package md_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/pkg/md"
)

func testMDMembers(t *testing.T, names ...string) string {
	t.Helper()

	sys := t.TempDir()
	for _, name := range names {
		memberDir := filepath.Join(sys, "md0", "md", "dev-"+name)
		require.NoError(t, os.MkdirAll(memberDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(memberDir, "state"), []byte("in_sync\n"), 0o644))
	}

	return sys
}

// detailFromExport returns the detail of an array, for which mdadm prints export.
func detailFromExport(t *testing.T, export string) md.Detail {
	t.Helper()

	dir := t.TempDir()
	exportPath := filepath.Join(dir, "export")
	require.NoError(t, os.WriteFile(exportPath, []byte(export), 0o644))

	m := newScriptMD(t, fmt.Sprintf(`[ "$*" = "--detail --export /dev/md0" ] || exit 2
cat '%s'
`, exportPath), md.WithSysBlockDir(testMDMembers(t, "sda", "sdb", "vda")), md.WithAvailabilityCheck(func(string) error { return nil }))

	detail, err := m.DetailDevice(t.Context(), "/dev/md0")
	require.NoError(t, err)

	return detail
}

func TestDetailDevice(t *testing.T) {
	detail := detailFromExport(t, `MD_LEVEL=raid1
MD_DEVICES=2
MD_METADATA=1.2
MD_UUID=8d84d1c8:95d9e5bc:dc9fdd7d:51f91234
MD_DEVNAME=data
MD_NAME=talos:data
MD_RESHAPE_ACTIVE=False
MD_DEVICE_dev_sda_ROLE=0
MD_DEVICE_dev_sda_DEV=/dev/sda
MD_DEVICE_dev_sdb_ROLE=1
MD_DEVICE_dev_sdb_DEV=/dev/sdb
`)

	assert.Equal(t, "raid1", detail.Level)
	assert.Equal(t, 2, detail.RaidDevices)
	assert.Equal(t, "1.2", detail.Metadata)
	assert.Equal(t, "8d84d1c8:95d9e5bc:dc9fdd7d:51f91234", detail.UUID)
	assert.Equal(t, "data", detail.DevName)
	assert.Equal(t, "talos:data", detail.Name)
	assert.Equal(t, "False", detail.ReshapeActive)
	assert.Equal(t, []string{"/dev/sda", "/dev/sdb"}, detail.Members)
	assert.Equal(t, map[string]string{"/dev/sda": "0", "/dev/sdb": "1"}, detail.MemberRoles)
}

func TestDetailDeviceDegradedMirrorRetainsConfiguredSlots(t *testing.T) {
	detail := detailFromExport(t, `MD_LEVEL=raid1
MD_DEVICES=2
MD_METADATA=1.0
MD_UUID=8d84d1c8:95d9e5bc:dc9fdd7d:51f91234
MD_NAME=talos:boot
MD_DEVICE_dev_vda_ROLE=0
MD_DEVICE_dev_vda_DEV=/dev/vda
`)

	// MD_DEVICES is the configured RAID slot count, not the number of healthy
	// members. Rejoining the absent second member must not imply a third slot.
	assert.Equal(t, 2, detail.RaidDevices)
	assert.Equal(t, []string{"/dev/vda"}, detail.Members)
	assert.Equal(t, map[string]string{"/dev/vda": "0"}, detail.MemberRoles)
	assert.Equal(t, "1.0", detail.Metadata)
	assert.Equal(t, "talos:boot", detail.Name)
	assert.Equal(t, "8d84d1c8:95d9e5bc:dc9fdd7d:51f91234", detail.UUID)
}

func TestSysfsHelpers(t *testing.T) {
	t.Parallel()

	sysBlockDir := t.TempDir()

	m, err := md.New(md.WithSysBlockDir(sysBlockDir))
	require.NoError(t, err)

	require.NoError(t, os.MkdirAll(filepath.Join(sysBlockDir, "md0", "md", "dev-sda"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sysBlockDir, "md0", "md", "array_state"), []byte("inactive\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(sysBlockDir, "md0", "md", "sync_action"), []byte("resync\n"), 0o644))

	// a second, active array: InactiveArrays must skip it, but ListArrays reports every
	// present array regardless of state.
	require.NoError(t, os.MkdirAll(filepath.Join(sysBlockDir, "md1", "md"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sysBlockDir, "md1", "md", "array_state"), []byte("clean\n"), 0o644))

	dev, err := m.FindDeviceByMember("/dev/sda")
	require.NoError(t, err)
	assert.Equal(t, "/dev/md0", dev)

	inactive, err := m.InactiveArrays()
	require.NoError(t, err)
	assert.Equal(t, []string{"/dev/md0"}, inactive)

	arrays, err := m.ListArrays()
	require.NoError(t, err)
	assert.Equal(t, []string{"/dev/md0", "/dev/md1"}, arrays)

	state, err := m.ArrayStateForDevice("/dev/md0")
	require.NoError(t, err)
	assert.Equal(t, "inactive", state)

	action, err := m.SyncActionForDevice("/dev/md0")
	require.NoError(t, err)
	assert.Equal(t, md.SyncActionResync, action)

	syncing, err := m.IsSyncing("/dev/md0")
	require.NoError(t, err)
	assert.True(t, syncing)
}

func TestInSyncMembers(t *testing.T) {
	t.Parallel()

	sysBlockDir := t.TempDir()

	m, err := md.New(md.WithSysBlockDir(sysBlockDir))
	require.NoError(t, err)

	mdDir := filepath.Join(sysBlockDir, "md0", "md")

	for member, state := range map[string]string{
		"sdb":     "in_sync\n",
		"sda":     "in_sync,writemostly\n",
		"sdc":     "spare\n",
		"nvme0n1": "faulty\n",
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(mdDir, "dev-"+member), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(mdDir, "dev-"+member, "state"), []byte(state), 0o644))
	}

	require.NoError(t, os.MkdirAll(filepath.Join(sysBlockDir, "sda"), 0o755))

	// the device node is looked up in sysfs by the name it resolves to
	devDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(devDir, "md0"), nil, 0o644))
	require.NoError(t, os.Symlink(filepath.Join(devDir, "md0"), filepath.Join(devDir, "md-name-talos:boot")))

	for _, device := range []string{filepath.Join(devDir, "md0"), filepath.Join(devDir, "md-name-talos:boot")} {
		members, err := m.InSyncMembers(device)
		require.NoError(t, err)
		assert.Equal(t, []string{"/dev/sda", "/dev/sdb"}, members)
	}

	require.NoError(t, os.WriteFile(filepath.Join(devDir, "sda"), nil, 0o644))

	_, err = m.InSyncMembers(filepath.Join(devDir, "sda"))
	assert.ErrorIs(t, err, md.ErrNotFound)

	_, err = m.InSyncMembers(filepath.Join(devDir, "missing"))
	assert.Error(t, err)
}

func TestMonitorStreamsEvents(t *testing.T) {
	log := filepath.Join(t.TempDir(), "args")
	script := filepath.Join(t.TempDir(), "mdadm")
	scriptBody := `#!/bin/sh
printf '%s\n' "$*" >> "$MDADM_ARGS"
printf 'mdadm: NewArray event detected on md device /dev/md0\n'
printf 'mdadm: RebuildStarted event detected on md device /dev/md0\n'
printf 'mdadm: RebuildFinished event detected on md device /dev/md0\n'
`
	require.NoError(t, os.WriteFile(script, []byte(scriptBody), 0o755))
	t.Setenv("MDADM_ARGS", log)

	m, err := md.New(md.WithMdadmPath(script))
	require.NoError(t, err)

	var events []string

	require.NoError(t, m.Monitor(context.Background(), func(event string) {
		events = append(events, event)
	}))

	out, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, "--monitor --scan --mail=talos@local\n", string(out))
	assert.NotContains(t, string(out), "--oneshot")
	assert.ElementsMatch(t, []string{
		"mdadm: NewArray event detected on md device /dev/md0",
		"mdadm: RebuildStarted event detected on md device /dev/md0",
		"mdadm: RebuildFinished event detected on md device /dev/md0",
	}, events)
}

// stderrMonitorScript emits recognized events and one ordinary line on fd 2,
// then blocks until the test writes a terminal action to the control FIFO.
// Only shell builtins are used: the producer stays alive in read, with no
// sleep descendant holding its output pipes during cancellation.
const stderrMonitorScript = `#!/bin/sh
printf '%s\n' "$*" > "$MDADM_ARGS"
exec 3< "$MDADM_CONTROL"
printf 'mdadm: PRIVATE_NON_EVENT_CANARY\n' >&2
printf 'mdadm: NewArray event detected on md device /dev/md0\n' >&2
printf 'mdadm: RebuildStarted event detected on md device /dev/md0\n' >&2
printf 'mdadm: RebuildFinished event det' >&2
printf 'ected on md device /dev/md0\n' >&2
read -r terminal <&3
case "$terminal" in
  command-error) printf 'mdadm: invalid option PRIVATE_ERROR_CANARY\n' >&2; exit 17 ;;
  exit) exit 0 ;;
  *) exit 18 ;;
esac
`

type stderrMonitorRun struct {
	dir     string
	control *os.File
	cancel  context.CancelFunc
	events  chan string
	done    chan struct{}
	err     error
}

func startStderrMonitor(t *testing.T) *stderrMonitorRun {
	t.Helper()

	run := &stderrMonitorRun{
		dir:    t.TempDir(),
		events: make(chan string, 8),
		done:   make(chan struct{}),
	}

	controlPath := filepath.Join(run.dir, "control")
	require.NoError(t, unix.Mkfifo(controlPath, 0o600))

	control, err := os.OpenFile(controlPath, os.O_RDWR, 0)
	require.NoError(t, err)

	run.control = control

	t.Cleanup(func() { require.NoError(t, control.Close()) })
	t.Setenv("MDADM_CONTROL", controlPath)
	t.Setenv("MDADM_ARGS", filepath.Join(run.dir, "args"))

	script := filepath.Join(run.dir, "mdadm")
	require.NoError(t, os.WriteFile(script, []byte(stderrMonitorScript), 0o700))

	monitor, err := md.New(md.WithMdadmPath(script))
	require.NoError(t, err)

	var ctx context.Context

	ctx, run.cancel = context.WithCancel(context.Background())

	go func() {
		defer close(run.done)

		run.err = monitor.Monitor(ctx, func(event string) { run.events <- event })
	}()

	t.Cleanup(func() {
		run.cancel()

		select {
		case <-run.done:
		case <-time.After(3 * time.Second):
			t.Error("monitor did not stop after cancellation")
		}
	})

	return run
}

func (run *stderrMonitorRun) requireLiveEvents(t *testing.T) {
	t.Helper()

	for _, event := range []string{"NewArray", "RebuildStarted", "RebuildFinished"} {
		select {
		case actual := <-run.events:
			require.Equal(t, "mdadm: "+event+" event detected on md device /dev/md0", actual)
		case <-run.done:
			t.Fatal("producer exited before release")
		case <-time.After(3 * time.Second):
			t.Fatal("stderr event was not delivered while producer remained alive")
		}
	}

	select {
	case <-run.done:
		t.Fatal("producer must still be blocked before release")
	default:
	}
}

func (run *stderrMonitorRun) release(t *testing.T, terminal string) {
	t.Helper()

	if terminal == "cancel" {
		run.cancel()
	} else {
		_, err := run.control.WriteString(terminal + "\n")
		require.NoError(t, err)
	}

	select {
	case <-run.done:
	case <-time.After(3 * time.Second):
		t.Fatal("monitor did not return after release")
	}
}

func TestMonitorStreamsStderrBeforeExit(t *testing.T) {
	for _, terminal := range []string{"exit", "command-error", "cancel"} {
		t.Run(terminal, func(t *testing.T) {
			run := startStderrMonitor(t)
			run.requireLiveEvents(t)

			args, err := os.ReadFile(filepath.Join(run.dir, "args"))
			require.NoError(t, err)
			require.Equal(t, "--monitor --scan --mail=talos@local\n", string(args))

			run.release(t, terminal)

			if terminal == "command-error" {
				require.ErrorIs(t, run.err, md.ErrInvalidArgument)

				var classified *md.ExecError

				require.ErrorAs(t, run.err, &classified)
				assert.Equal(t, 17, classified.ExitCode)
				assert.Contains(t, string(classified.Stderr), "PRIVATE_ERROR_CANARY")
				assert.NotContains(t, run.err.Error(), "PRIVATE_ERROR_CANARY")
			} else {
				require.NoError(t, run.err)
			}

			assert.Empty(t, run.events, "ordinary stderr must not reach the callback")
		})
	}
}

func TestMonitorNoArrayIsNotFound(t *testing.T) {
	script := filepath.Join(t.TempDir(), "mdadm")
	scriptBody := `#!/bin/sh
printf 'mdadm: No array with redundancy detected, stopping\n' >&2
exit 1
`
	require.NoError(t, os.WriteFile(script, []byte(scriptBody), 0o755))

	m, err := md.New(md.WithMdadmPath(script))
	require.NoError(t, err)

	// the "no array" condition must surface only via the return value; the
	// callback must not fire for it, otherwise it gets logged as a warning on
	// every restart.
	called := false
	err = m.Monitor(context.Background(), func(string) { called = true })
	require.Error(t, err)
	assert.True(t, errors.Is(err, md.ErrNotFound))
	assert.False(t, called, "callback must not fire for the no-array condition")
}

// scriptWrapper is the only executable the fake mdadm scripts run through. It is
// written before any test runs: an executable written while parallel tests fork
// can be held open by a forked child, and exec of it then fails with ETXTBSY.
var scriptWrapper string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "md-test")
	if err != nil {
		panic(err)
	}

	scriptWrapper = filepath.Join(dir, "wrapper")

	if err = os.WriteFile(scriptWrapper, []byte("#!/bin/sh\nexec /bin/sh \"$0.sh\" \"$@\"\n"), 0o700); err != nil {
		panic(err)
	}

	code := m.Run()

	os.RemoveAll(dir) //nolint:errcheck

	os.Exit(code)
}

// newScriptMD fakes mdadm with a shell script body. The body is plain data run by
// the wrapper through a per-test symlink, so no test writes a file it executes.
func newScriptMD(t *testing.T, body string, opts ...md.Option) *md.MD {
	t.Helper()

	script := filepath.Join(t.TempDir(), "mdadm")
	require.NoError(t, os.WriteFile(script+".sh", []byte(body), 0o600))
	require.NoError(t, os.Symlink(scriptWrapper, script))

	m, err := md.New(append([]md.Option{md.WithMdadmPath(script)}, opts...)...)
	require.NoError(t, err)

	return m
}

func TestMonitorIgnoresMalformedStderr(t *testing.T) {
	t.Setenv("MDADM_LONG", strings.Repeat("x", 1024))

	// Only the well-formed DegradedArray line is an event. The overlong line
	// carries the token past the line limit, so it must not count either.
	m := newScriptMD(t, `
printf '\n' >&2
printf '\001\377\376garbage\033[0m\n' >&2
printf 'mdadm: event detected\n' >&2
printf 'mdadm:Fail event detected\n' >&2
printf 'mdadm: Fail EVENT DETECTED on md device /dev/md1\n' >&2
i=0
while [ $i -lt 64 ]; do printf '%s' "$MDADM_LONG" >&2; i=$((i+1)); done
printf ' event detected on md device /dev/md2\n' >&2
printf 'mdadm: DegradedArray event detected on md device /dev/md0\n' >&2
printf 'unterminated garbage' >&2
`)

	var events []string

	require.NoError(t, m.Monitor(context.Background(), func(event string) {
		events = append(events, event)
	}))

	assert.Equal(t, []string{"mdadm: DegradedArray event detected on md device /dev/md0"}, events)
}

func TestMonitorStderrTailIsBounded(t *testing.T) {
	t.Setenv("MDADM_LONG", strings.Repeat("y", 1023))

	m := newScriptMD(t, `
printf 'mdadm: PRIVATE_FIRST_LINE\n' >&2
i=0
while [ $i -lt 256 ]; do printf 'filler %s\n' "$MDADM_LONG" >&2; i=$((i+1)); done
printf 'mdadm: No array with redundancy detected, stopping\n' >&2
exit 1
`)

	called := false
	err := m.Monitor(context.Background(), func(string) { called = true })
	require.ErrorIs(t, err, md.ErrNotFound)
	assert.False(t, called)

	var classified *md.ExecError

	require.ErrorAs(t, err, &classified)
	assert.Equal(t, 1, classified.ExitCode)
	assert.LessOrEqual(t, len(classified.Stderr), 64*1024)
	assert.True(t, strings.HasPrefix(string(classified.Stderr), "filler "), "the tail must start on a line boundary")
	assert.True(t, strings.HasSuffix(string(classified.Stderr), "mdadm: No array with redundancy detected, stopping\n"))
	assert.NotContains(t, string(classified.Stderr), "PRIVATE_FIRST_LINE")
}

func TestMonitorRestartDoesNotRepeatEvents(t *testing.T) {
	t.Setenv("MDADM_STARTED", filepath.Join(t.TempDir(), "started"))

	// The first run ends inside a line. The second run must neither replay the
	// first run's events nor complete its partial line.
	m := newScriptMD(t, `
if [ ! -e "$MDADM_STARTED" ]; then
  : > "$MDADM_STARTED"
  printf 'mdadm: RebuildStarted event detected on md device /dev/md0\n' >&2
  printf 'mdadm: RebuildFinished event det' >&2
  exit 0
fi
printf 'ected on md device /dev/md0\n' >&2
printf 'mdadm: RebuildFinished event detected on md device /dev/md0\n' >&2
`)

	var events []string

	onEvent := func(event string) { events = append(events, event) }

	require.NoError(t, m.Monitor(context.Background(), onEvent))
	require.NoError(t, m.Monitor(context.Background(), onEvent))

	assert.Equal(t, []string{
		"mdadm: RebuildStarted event detected on md device /dev/md0",
		"mdadm: RebuildFinished event detected on md device /dev/md0",
	}, events)
}

func TestDetailSkipsFaultyMemberButRejectsUnreadableState(t *testing.T) {
	sys := testMDMembers(t, "sda", "sdb")
	faultyState := filepath.Join(sys, "md0", "md", "dev-sdb", "state")
	require.NoError(t, os.WriteFile(faultyState, []byte("faulty\n"), 0o644))

	var checked []string

	m := newScriptMD(t, "printf 'MD_LEVEL=raid1\\n'", md.WithSysBlockDir(sys), md.WithAvailabilityCheck(func(path string) error {
		checked = append(checked, path)

		return nil
	}))
	_, err := m.DetailDevice(t.Context(), "/dev/md0")
	require.NoError(t, err)
	assert.Equal(t, []string{"/dev/sda"}, checked)

	require.NoError(t, os.Remove(faultyState))
	_, err = m.DetailDevice(t.Context(), "/dev/md0")
	require.Error(t, err)
}

func TestAdmissionBeforeMDCommands(t *testing.T) {
	for _, tc := range []struct {
		name    string
		call    func(*md.MD) error
		members []string
	}{
		{"detail", func(m *md.MD) error {
			_, err := m.DetailDevice(t.Context(), "/dev/md0")

			return err
		}, []string{"/dev/sda", "/dev/sdb"}},
		{"run", func(m *md.MD) error { return m.RunArray(t.Context(), "/dev/md0") }, []string{"/dev/sda", "/dev/sdb"}},
		{"grow", func(m *md.MD) error { return m.Grow(t.Context(), "/dev/md0", 3) }, []string{"/dev/sda", "/dev/sdb"}},
		{"add", func(m *md.MD) error { return m.Add(t.Context(), "/dev/md0", "/dev/sdc") }, []string{"/dev/sda", "/dev/sdb"}},
		{"create", func(m *md.MD) error {
			_, err := m.Create(t.Context(), "data", md.CreateOptions{Level: 1, RaidDevices: 2, Devices: []string{"/dev/sda", "/dev/sdc"}})

			return err
		}, []string{"/dev/sda", "/dev/sdc"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys := t.TempDir()
			for _, member := range []string{"sda", "sdb"} {
				memberDir := filepath.Join(sys, "md0", "md", "dev-"+member)
				require.NoError(t, os.MkdirAll(memberDir, 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(memberDir, "state"), []byte("in_sync\n"), 0o644))
			}

			calls := []string{}

			m, err := md.New(md.WithSysBlockDir(sys), md.WithMdadmPath("/bin/true"), md.WithAvailabilityCheck(func(path string) error {
				calls = append(calls, path)

				if path == "/dev/sdb" || path == "/dev/sdc" {
					return errors.New("unavailable")
				}

				return nil
			}))
			require.NoError(t, err)
			err = tc.call(m)
			require.ErrorContains(t, err, "unavailable")
			assert.Equal(t, tc.members, calls)
		})
	}
}

func TestAddChecksAttachedMembers(t *testing.T) {
	sys := testMDMembers(t, "sda")

	var checked []string

	m := newScriptMD(t, "exit 0", md.WithSysBlockDir(sys), md.WithAvailabilityCheck(func(path string) error {
		checked = append(checked, path)

		if path == "/dev/sda" {
			return errors.New("blocked")
		}

		return nil
	}))
	err := m.Add(t.Context(), "/dev/md0", "/dev/sdb")
	require.ErrorContains(t, err, "blocked")
	assert.Equal(t, []string{"/dev/sda"}, checked)
}

func TestMemberAdmissionWithArrayAliasAndBlockedState(t *testing.T) {
	sys := testMDMembers(t, "sda")
	alias := filepath.Join(t.TempDir(), "md-name-talos:data")
	node := filepath.Join(t.TempDir(), "md0")
	require.NoError(t, os.WriteFile(node, nil, 0o644))
	require.NoError(t, os.Symlink(node, alias))

	state := filepath.Join(sys, "md0", "md", "dev-sda", "state")
	require.NoError(t, os.WriteFile(state, []byte("blocked\n"), 0o644))

	m := newScriptMD(t, "exit 0", md.WithSysBlockDir(sys), md.WithAvailabilityCheck(func(string) error { return nil }))
	_, err := m.DetailDevice(t.Context(), alias)
	require.ErrorContains(t, err, "blocked")
	require.NotErrorIs(t, err, md.ErrNotFound)
}

func TestNoAccessibleMembersIsNotAbsence(t *testing.T) {
	sys := testMDMembers(t, "sda")
	require.NoError(t, os.WriteFile(filepath.Join(sys, "md0", "md", "dev-sda", "state"), []byte("faulty\n"), 0o644))
	m := newScriptMD(t, "exit 0", md.WithSysBlockDir(sys), md.WithAvailabilityCheck(func(string) error { return nil }))
	_, err := m.DetailDevice(t.Context(), "/dev/md0")
	require.Error(t, err)
	require.NotErrorIs(t, err, md.ErrNotFound)
}

func TestRunArrayChecksInactiveMembersNotArray(t *testing.T) {
	sys := t.TempDir()
	memberDir := filepath.Join(sys, "md0", "md", "dev-sda")
	require.NoError(t, os.MkdirAll(memberDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(memberDir, "state"), []byte("in_sync\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(sys, "md0", "md", "array_state"), []byte("inactive\n"), 0o644))

	var checked []string

	m, err := md.New(md.WithSysBlockDir(sys), md.WithMdadmPath("/bin/true"), md.WithAvailabilityCheck(func(path string) error {
		checked = append(checked, path)

		return nil
	}))
	require.NoError(t, err)
	require.NoError(t, m.RunArray(t.Context(), "/dev/md0"))
	assert.Equal(t, []string{"/dev/sda"}, checked)
}

func TestCommandArguments(t *testing.T) {
	log := filepath.Join(t.TempDir(), "args")
	script := filepath.Join(t.TempDir(), "mdadm")
	scriptBody := `#!/bin/sh
printf '%s\n' "$*" >> "$MDADM_ARGS"
case "$*" in *--detail*) printf 'MD_DEVICES=2\nMD_DEVICE_dev_sda_DEV=/dev/sda\nMD_DEVICE_dev_sdb_DEV=/dev/sdb\n' ;; esac
`
	require.NoError(t, os.WriteFile(script, []byte(scriptBody), 0o755))
	t.Setenv("MDADM_ARGS", log)

	m, err := md.New(md.WithMdadmPath(script), md.WithSysBlockDir(testMDMembers(t, "sda", "sdb")), md.WithAvailabilityCheck(func(string) error { return nil }))
	require.NoError(t, err)
	require.NoError(t, m.Add(context.Background(), "/dev/md0", "/dev/sdc"))
	require.NoError(t, m.Grow(context.Background(), "/dev/md0", 3))
	_, err = m.Create(context.Background(), "data", md.CreateOptions{Level: 1, RaidDevices: 2, Devices: []string{"/dev/sda", "/dev/sdb"}})
	require.NoError(t, err)

	out, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Contains(t, string(out), "--add /dev/md0 /dev/sdc")
	assert.Contains(t, string(out), "--grow /dev/md0 --raid-devices=3")
	assert.Contains(t, string(out), "--create /dev/md1 --name data --homehost=talos --run --assume-clean --level=1 --raid-devices=2 --bitmap=internal /dev/sda /dev/sdb")
}
