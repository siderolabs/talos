// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package main runs the compiled unit test binaries which need a real kernel (loop, MD, device-mapper,
// partition devices, kernel modules) and so are skipped under buildkit.
//
// It is the entrypoint of the kernel-unit-tests image, which is run on a Talos node via `talosctl debug`
// (privileged profile: all capabilities, host /sys, and the host root under /host).
//
// Each test binary sits in the directory of its package (/src/<package>/pkg.test), next to the testdata,
// and is run from there, as `go test` would. Each binary has a 10-minute timeout, overridden by
// -test.timeout. A leading -require-kernel-tests enables CI's required-test checks. Remaining
// arguments can narrow the manifest with -test.run in local runs.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	mountv3 "github.com/siderolabs/talos/internal/pkg/mount/v3"
	"github.com/siderolabs/talos/pkg/logging"
)

const (
	srcDir   = "/src"
	testName = "pkg.test"
)

func main() {
	logger := logging.ZapLogger(
		logging.NewLogDestination(os.Stderr, zapcore.DebugLevel),
	).With(logging.Component("kernelunit"))

	if err := run(logger); err != nil {
		logger.Error("kernel unit tests failed", zap.Error(err))

		os.Exit(1)
	}
}

func run(logger *zap.Logger) error {
	if _, err := (mountv3.Managers{
		mountv3.NewManager(
			mountv3.WithOpentreeFromPath("/host/dev"),
			mountv3.WithTarget("/dev"),
		),
		mountv3.NewManager(
			mountv3.WithFsopen("proc"),
			mountv3.WithTarget("/proc"),
		),
		mountv3.NewManager(
			mountv3.WithOpentreeFromPath("/host/usr/lib/modules"),
			mountv3.WithTarget("/usr/lib/modules"),
		),
		mountv3.NewManager(
			mountv3.WithOpentreeFromPath("/host/run/mdadm"),
			mountv3.WithTarget("/run/mdadm"),
			mountv3.WithExtraDirs("/host/run/mdadm"),
		),
		mountv3.NewManager(
			mountv3.WithFsopen("tmpfs"),
			mountv3.WithTarget(os.TempDir()),
		),
	}).Mount(); err != nil {
		return err
	}

	return runPackages(logger, srcDir, os.Args[1:])
}

func runPackages(logger *zap.Logger, root string, args []string) error {
	strict := len(args) > 0 && args[0] == "-require-kernel-tests"
	if strict {
		args = args[1:]
	}

	return runManifest(logger, root, testManifest, args, strict)
}

func runManifest(logger *zap.Logger, root, manifest string, args []string, strict bool) error {
	opts, err := parseOptions(args, strict)
	if err != nil {
		return err
	}

	var (
		ran    int
		failed []string
	)

	for line := range strings.Lines(manifest) {
		pkg, name, _ := strings.Cut(strings.TrimSpace(line), " ")

		children := opts.filter.descendants(name)
		if len(children) == 0 {
			continue
		}

		test := filepath.Join(root, pkg, testName)
		if _, err := os.Stat(test); err != nil {
			return fmt.Errorf("missing required test binary for %s: %w", pkg, err)
		}

		logger.Info("running", zap.String("package", pkg), zap.String("test", name))

		ran++

		if err := runPackage(test, append(opts.flags, "-test.run="+children.pattern(name)), opts.timeout, name, children, strict); err != nil {
			logger.Error("failed", zap.String("package", pkg), zap.String("test", name), zap.Error(err))
			failed = append(failed, pkg+"/"+name+": "+err.Error())
		}
	}

	if ran == 0 {
		return fmt.Errorf("no selected kernel tests matched")
	}

	if len(failed) != 0 {
		return fmt.Errorf("kernel tests failed: %s", strings.Join(failed, ", "))
	}

	return nil
}

type options struct {
	timeout time.Duration
	filter  filter
	flags   []string
}

type testPath []*regexp.Regexp

func (path testPath) matchesPrefix(parts []string) bool {
	for i := range min(len(parts), len(path)) {
		if !path[i].MatchString(parts[i]) {
			return false
		}
	}

	return true
}

type filter []testPath

// Trim the manifest prefix from each compatible alternative.
func (f filter) descendants(name string) filter {
	parts := strings.Split(name, "/")

	var children filter

	for _, path := range f {
		if !path.matchesPrefix(parts) {
			continue
		}

		if len(path) <= len(parts) {
			return filter{nil}
		}

		children = append(children, path[len(parts):])
	}

	return children
}

func (f filter) pattern(name string) string {
	exact := strings.Split(name, "/")
	for i, part := range exact {
		exact[i] = "^" + regexp.QuoteMeta(part) + "$"
	}

	patterns := make([]string, len(f))

	for i, path := range f {
		parts := []string{strings.Join(exact, "/")}
		for _, child := range path {
			parts = append(parts, child.String())
		}

		patterns[i] = strings.Join(parts, "/")
	}

	return strings.Join(patterns, "|")
}

func (f filter) selected(name, test string) bool {
	if test == name {
		return len(f[0]) == 0
	}

	child, ok := strings.CutPrefix(test, name+"/")
	if !ok {
		return false
	}

	parts := strings.Split(child, "/")

	for _, path := range f {
		if len(parts) == len(path) && path.matchesPrefix(parts) {
			return true
		}
	}

	return false
}

// Find the next separator using the same grouping rules as testing's -run.
func nextSeparator(run string) int {
	groups, classes := 0, 0

	for i := 0; i < len(run); i++ {
		switch run[i] {
		case '\\':
			i++
		case '[':
			classes++
		case ']':
			classes = max(0, classes-1)
		default:
			if classes != 0 {
				continue
			}

			switch run[i] {
			case '(':
				groups++
			case ')':
				groups--
			default:
				if groups == 0 && strings.ContainsRune("/|", rune(run[i])) {
					return i
				}
			}
		}
	}

	return len(run)
}

func parseFilter(run string) (filter, error) {
	run = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return '_'
		}

		return r
	}, run)

	var paths filter

	var path testPath

	for {
		i := nextSeparator(run)

		part, err := regexp.Compile(run[:i])
		if err != nil {
			return nil, err
		}

		path = append(path, part)
		if i == len(run) {
			return append(paths, path), nil
		}

		if run[i] == '|' {
			paths = append(paths, path)
			path = nil
		}

		run = run[i+1:]
	}
}

// Interpret -test.run against the manifest. Only forward flags that cannot start other tests.
func parseOptions(args []string, strict bool) (options, error) {
	var opts options

	set := flag.NewFlagSet("kernelunit", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.DurationVar(&opts.timeout, "test.timeout", 10*time.Minute, "")
	run := set.String("test.run", "", "")
	set.Bool("test.v", false, "")
	set.Bool("test.short", false, "")
	set.Int("test.count", 1, "")
	set.Int("test.parallel", 1, "")

	if err := set.Parse(args); err != nil {
		return opts, err
	}

	if set.NArg() != 0 {
		return opts, fmt.Errorf("unexpected kernel test argument %q", set.Arg(0))
	}

	if opts.timeout <= 0 {
		return opts, fmt.Errorf("expected a positive test timeout")
	}

	if strict && *run != "" {
		return opts, fmt.Errorf("strict mode requires the full kernel test selection")
	}

	var err error

	opts.filter, err = parseFilter(*run)
	if err != nil {
		return opts, err
	}

	set.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "test.count", "test.parallel", "test.short":
			opts.flags = append(opts.flags, "-"+f.Name+"="+f.Value.String())
		}
	})

	return opts, nil
}
