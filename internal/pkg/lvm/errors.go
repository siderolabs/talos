// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package lvm

import (
	"errors"
	"fmt"

	"github.com/siderolabs/go-cmd/pkg/cmd"

	"github.com/siderolabs/talos/internal/pkg/lvm/internal/lvmerrors"
)

// LVM exit codes, mirroring tools/errors.h in the upstream source.
//
// Note that ECMD_PROCESSED (1) is translated to 0 by lvm_return_code() before
// the process exits, so callers will never observe 1.
const (
	_                  = 1 // ECMD_PROCESSED - never seen by callers; rewritten to 0 by lvm_return_code()
	exitNoSuchCmd      = 2 // ENO_SUCH_CMD       - unknown subcommand
	exitInvalidCmdLine = 3 // EINVALID_CMD_LINE  - bad/unknown flags or args
	exitInitFailed     = 4 // EINIT_FAILED       - lock/config/setup failure
	_                  = 5 // ECMD_FAILED        - every operational failure; handled in sentinelFor default branch
)

// Sentinel errors returned by the package, defined in lvmerrors (see there
// for what each means). Callers should use errors.Is to dispatch on these.
var (
	ErrNotFound          = lvmerrors.ErrNotFound
	ErrInUse             = lvmerrors.ErrInUse
	ErrDevicePartitioned = lvmerrors.ErrDevicePartitioned
	ErrExists            = lvmerrors.ErrExists
	ErrNotEmpty          = lvmerrors.ErrNotEmpty
	ErrOpen              = lvmerrors.ErrOpen
	ErrInvalidCommand    = lvmerrors.ErrInvalidCommand
	ErrInitFailed        = lvmerrors.ErrInitFailed
	ErrCommand           = lvmerrors.ErrCommand
)

// ExecError carries the classified sentinel together with the raw exit code
// and stderr from a failed lvm subcommand. It is returned by (*LVM).run when
// the underlying command exits non-zero.
//
// The structured fields let server-side handlers log the full diagnostic
// (exit code, stderr, sentinel) without surfacing the raw lvm output to the
// API client — Error() only renders the sentinel for that reason.
//
// Callers may also `errors.Is(err, lvm.ErrXxx)` because Unwrap returns the
// embedded sentinel.
type ExecError struct {
	Sentinel error
	ExitCode int
	Stderr   []byte
}

// Error implements the error interface. Returns only the sentinel message so
// raw lvm stderr is never leaked through an %s or err.Error() call.
func (e *ExecError) Error() string {
	return e.Sentinel.Error()
}

// Unwrap returns the sentinel so errors.Is/As routes through it.
func (e *ExecError) Unwrap() error {
	return e.Sentinel
}

// classifyError maps a *cmd.ExitError to an *ExecError carrying the matching
// sentinel together with the raw exit code and stderr. Non-ExitError inputs
// (context cancellation, exec failures) are returned untouched so callers can
// still use errors.Is(err, context.Canceled).
//
// Order matters: stderr-based matchers run first because LVM collapses every
// operational failure into ECMD_FAILED=5, so the exit code alone cannot tell
// "VG not empty" from "PV in use" from "LV missing". Exit-code-derived
// sentinels handle only the cases where stderr is uninformative (unknown
// subcommand, malformed CLI, init failure).
func classifyError(err error) error {
	var exit *cmd.ExitError

	if !errors.As(err, &exit) {
		return err
	}

	sentinel := sentinelFor(exit)

	return &ExecError{
		Sentinel: sentinel,
		ExitCode: exit.ExitCode,
		Stderr:   exit.Output,
	}
}

// sentinelFor picks the most specific sentinel for an lvm ExitError, using
// stderr matchers first and falling back to exit-code categories.
func sentinelFor(exit *cmd.ExitError) error {
	if matched := lvmerrors.Match(exit.Output); matched != nil {
		return matched
	}

	switch exit.ExitCode {
	case exitNoSuchCmd, exitInvalidCmdLine:
		return ErrInvalidCommand
	case exitInitFailed:
		return ErrInitFailed
	}

	return fmt.Errorf("%w: %s", ErrCommand, exit.Output)
}
