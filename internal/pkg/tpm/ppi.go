// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package tpm

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Kernel interface to the TPM Physical Presence Interface (PPI).
const (
	// PPIRequestPath accepts an operation to run in the firmware on the next boot.
	PPIRequestPath = "/sys/class/tpm/tpm0/ppi/request"
	// PPIOperationsPath lists the firmware status of each operation, one "<operation> <status>: <description>" per line.
	PPIOperationsPath = "/sys/class/tpm/tpm0/ppi/tcg_operations"
)

// PPIOperationClear is the PPI operation which clears the TPM.
const PPIOperationClear = 5

// PPIStatus is the firmware status of a PPI operation, as reported by the kernel in [PPIOperationsPath].
type PPIStatus int

// PPI operation status values, the ones below [PPIStatusUserRequired] mean the OS can't request the operation.
const (
	PPIStatusNotImplemented  PPIStatus = 0
	PPIStatusUserRequired    PPIStatus = 3
	PPIStatusUserNotRequired PPIStatus = 4
)

// ParsePPIOperationStatus returns the status of the operation from the contents of [PPIOperationsPath].
//
// An operation which is not listed is reported as [PPIStatusNotImplemented].
func ParsePPIOperationStatus(operations []byte, operation int) (PPIStatus, error) {
	scanner := bufio.NewScanner(bytes.NewReader(operations))

	for scanner.Scan() {
		fields, _, _ := strings.Cut(scanner.Text(), ":")

		op, status, ok := strings.Cut(fields, " ")
		if !ok || op != strconv.Itoa(operation) {
			continue
		}

		s, err := strconv.Atoi(status)
		if err != nil {
			return 0, fmt.Errorf("failed to parse status of PPI operation %d: %w", operation, err)
		}

		return PPIStatus(s), nil
	}

	if err := scanner.Err(); err != nil {
		return 0, err
	}

	return PPIStatusNotImplemented, nil
}
