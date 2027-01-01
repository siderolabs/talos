// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package qemu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"time"
)

type qmpMessage struct {
	Event  string          `json:"event"`
	Data   json.RawMessage `json:"data"`
	Return json.RawMessage `json:"return"`
	Error  *struct {
		Class string `json:"class"`
		Desc  string `json:"desc"`
	} `json:"error"`
}

// qmpClient is a minimal QMP client: commands are executed one at a time by a single owner.
type qmpClient struct {
	conn    net.Conn
	enc     *json.Encoder
	replies chan qmpMessage
	events  chan qmpMessage
}

func dialQMP(ctx context.Context, path string) (*qmpClient, error) {
	var (
		conn net.Conn
		err  error
	)

	for {
		conn, err = (&net.Dialer{}).DialContext(ctx, "unix", path)
		if err == nil {
			break
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("dial QMP: %w", err)
		case <-time.After(100 * time.Millisecond):
		}
	}

	dec := json.NewDecoder(conn)

	var greeting json.RawMessage

	if err = dec.Decode(&greeting); err != nil {
		conn.Close() //nolint:errcheck

		return nil, fmt.Errorf("read QMP greeting: %w", err)
	}

	c := &qmpClient{
		conn:    conn,
		enc:     json.NewEncoder(conn),
		replies: make(chan qmpMessage),
		// buffered so that the reader doesn't block on events while a command waits for its reply
		events: make(chan qmpMessage, 32),
	}

	go func() {
		defer close(c.replies)
		defer close(c.events)

		for {
			var m qmpMessage

			if err := dec.Decode(&m); err != nil {
				return
			}

			if m.Event != "" {
				c.events <- m
			} else {
				c.replies <- m
			}
		}
	}()

	if err = c.execute("qmp_capabilities", nil); err != nil {
		conn.Close() //nolint:errcheck

		return nil, err
	}

	return c, nil
}

func (c *qmpClient) Close() error {
	return c.conn.Close()
}

func (c *qmpClient) execute(command string, arguments any) error {
	req := map[string]any{"execute": command}
	if arguments != nil {
		req["arguments"] = arguments
	}

	if err := c.enc.Encode(req); err != nil {
		return fmt.Errorf("QMP %s: %w", command, err)
	}

	m, ok := <-c.replies
	if !ok {
		return fmt.Errorf("QMP %s: connection closed", command)
	}

	if m.Error != nil {
		return fmt.Errorf("QMP %s: %s: %s", command, m.Error.Class, m.Error.Desc)
	}

	return nil
}

func (c *qmpClient) waitEvent(ctx context.Context, name string) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m, ok := <-c.events:
			if !ok {
				return errors.New("QMP connection closed")
			}

			if m.Event == name {
				return nil
			}
		}
	}
}

// superviseInProcessReset keeps the QEMU process across guest reboots, so that device state which
// lives only in the QEMU process (the TPM PPI request buffer) reaches the firmware on the next boot.
//
// QEMU runs with `-action reboot=shutdown,shutdown=pause`: a guest reboot pauses the VM, the boot
// media is switched as a relaunch would do, then the VM is reset and resumed. Any other shutdown
// quits QEMU, so the launcher loop sees the same exit as with `-no-reboot`.
func superviseInProcessReset(ctx context.Context, config *LaunchConfig, prompts <-chan struct{}) {
	c, err := dialQMP(ctx, config.qmpPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "in-process reset disabled: %s\n", err)

		return
	}

	defer c.Close() //nolint:errcheck

	supervise(ctx, c, config, prompts)
}

func supervise(ctx context.Context, c *qmpClient, config *LaunchConfig, prompts <-chan struct{}) {
	var (
		keysLeft int
		keyTimer <-chan time.Time
	)

	for {
		select {
		case <-ctx.Done():
			return
		case <-prompts:
			// the prompt is printed before the firmware starts reading keys; repeat the key until
			// the firmware resets, as a press can be lost while the USB keyboard is being polled
			keysLeft = 3
			keyTimer = time.After(2 * time.Second)
		case <-keyTimer:
			sendConfirmKey(c, "f12")

			keyTimer = nil

			if keysLeft--; keysLeft > 0 {
				keyTimer = time.After(2 * time.Second)
			}
		case m, ok := <-c.events:
			if !ok {
				return
			}

			if m.Event != "SHUTDOWN" {
				continue
			}

			// the firmware resets once the prompt is answered: further keys would reach the next boot
			keysLeft, keyTimer = 0, nil

			if !handleShutdown(ctx, c, config, m) {
				return
			}
		}
	}
}

func sendConfirmKey(c *qmpClient, key string) {
	fmt.Fprintf(os.Stderr, "answering the firmware TPM PPI prompt with %q\n", key)

	if err := c.execute("send-key", map[string]any{
		"keys":      []map[string]string{{"type": "qcode", "data": key}},
		"hold-time": 500,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
	}
}

// handleShutdown resets the VM in-process on a guest reboot, and quits QEMU otherwise.
// It reports whether the VM keeps running.
func handleShutdown(ctx context.Context, c *qmpClient, config *LaunchConfig, m qmpMessage) bool {
	var data struct {
		Reason string `json:"reason"`
	}

	json.Unmarshal(m.Data, &data) //nolint:errcheck

	if data.Reason == "guest-reset" {
		fmt.Fprintf(os.Stderr, "guest reboot, resetting VM in-process\n")

		err := resetVM(ctx, c, config)
		if err == nil {
			return true
		}

		fmt.Fprintf(os.Stderr, "in-process reset failed: %s\n", err)
	}

	c.execute("quit", nil) //nolint:errcheck

	return false
}

func resetVM(ctx context.Context, c *qmpClient, config *LaunchConfig) error {
	if config.ISOPath != "" {
		diskBootable, err := checkPartitions(config)
		if err != nil {
			return err
		}

		if diskBootable {
			if err = c.execute("eject", map[string]any{"device": "cdrom0", "force": true}); err != nil {
				fmt.Fprintf(os.Stderr, "%s\n", err)
			}
		} else if err = c.execute("blockdev-change-medium", map[string]any{
			"device": "cdrom0", "filename": config.ISOPath, "format": "raw",
		}); err != nil {
			return err
		}
	}

	// with `reboot=shutdown` QEMU turns every reset request into a shutdown, including `system_reset`
	if err := c.execute("set-action", map[string]any{"reboot": "reset"}); err != nil {
		return err
	}

	if err := c.execute("system_reset", nil); err != nil {
		return err
	}

	// `cont` is refused until the reset requested above has been processed
	if err := c.waitEvent(ctx, "RESET"); err != nil {
		return err
	}

	if err := c.execute("set-action", map[string]any{"reboot": "shutdown"}); err != nil {
		return err
	}

	return c.execute("cont", nil)
}
