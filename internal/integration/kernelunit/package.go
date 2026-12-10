// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

//go:embed hack/tests.txt
var testManifest string

func runPackage(test string, args []string, timeout time.Duration, name string, children filter, strict bool) error {
	// Let testing print its timeout stacks before terminating a stuck process group.
	ctx, cancel := context.WithTimeout(context.Background(), timeout+5*time.Second)
	defer cancel()

	args = append([]string{"-test.timeout=" + timeout.String()}, args...)

	args = append([]string{test}, args...)
	args = append(args, "-test.v=test2json")

	cmd := exec.CommandContext(ctx, "test2json", args...)
	cmd.Dir = filepath.Dir(test)
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

	output, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}

	if err = cmd.Start(); err != nil {
		return err
	}

	verdict := checkEvents(output, name, children, strict, os.Stdout)
	if verdict != nil {
		output.Close() //nolint:errcheck
	}

	return errors.Join(verdict, cmd.Wait())
}

func checkEvents(output io.Reader, name string, children filter, strict bool, log io.Writer) error {
	// A skip or failure must survive a later pass when -test.count repeats a test.
	result := "absent"

	decoder := json.NewDecoder(output)

	for {
		var event struct{ Action, Test, Output string }

		err := decoder.Decode(&event)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return err
		}

		if _, err := io.WriteString(log, event.Output); err != nil {
			return err
		}

		if !children.selected(name, event.Test) || result == "fail" {
			continue
		}

		switch event.Action {
		case "pass":
			if result == "absent" {
				result = "pass"
			}
		case "skip", "fail":
			result = event.Action
		}
	}

	return testVerdict(name, result, strict)
}

func testVerdict(name, result string, strict bool) error {
	if result == "pass" || (!strict && result == "skip") {
		return nil
	}

	return fmt.Errorf("%s: %s", name, result)
}
