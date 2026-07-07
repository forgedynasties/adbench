// Package testcase defines the TestCase interface, the per-device execution
// context handed to tests, and the built-in test implementations.
package testcase

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/cd4li/adbench/internal/adb"
	"github.com/cd4li/adbench/internal/config"
	"github.com/cd4li/adbench/internal/device"
	"github.com/cd4li/adbench/internal/metrics"
)

// TestCase is one measurement runnable against a single device. Implementations
// must be safe to run concurrently across different devices (one instance may
// be shared by many device goroutines), so they must not mutate their own
// fields during Run.
type TestCase interface {
	// Type is the config test type (e.g. "applaunch").
	Type() string
	// Label is the display name for this test.
	Label() string
	// Run executes the test against one device and returns its sample.
	Run(ctx context.Context, e *Exec) (metrics.Sample, error)
}

// Exec is the per-device execution context handed to a TestCase.Run. It is
// created fresh per (device, test) so its logger carries device fields.
type Exec struct {
	Client *adb.Client
	Device device.Device
	Log    *slog.Logger
}

// NewExec builds an execution context for a device.
func NewExec(client *adb.Client, d device.Device) *Exec {
	return &Exec{
		Client: client,
		Device: d,
		Log:    slog.Default().With("serial", d.Serial),
	}
}

// Shell runs `adb -t <tid> shell <args...>` against this device.
func (e *Exec) Shell(ctx context.Context, args ...string) (string, error) {
	full := append([]string{"shell"}, args...)
	return e.Client.RunTransport(ctx, e.Device.TransportID, full...)
}

// ShellLine runs a shell command string and returns its trimmed output.
func (e *Exec) ShellLine(ctx context.Context, cmd string) (string, error) {
	out, err := e.Shell(ctx, cmd)
	return strings.TrimSpace(out), err
}

// ShellRaw runs a shell command once (no retry) and returns output plus the
// process exit code even when non-zero. Used by tests where a non-zero exit is
// a result, not a failure (e.g. monkey aborting on a crash).
func (e *Exec) ShellRaw(ctx context.Context, args ...string) (string, int, error) {
	full := append([]string{"shell"}, args...)
	return e.Client.RunTransportRaw(ctx, e.Device.TransportID, full...)
}

// Build constructs a TestCase from a spec, applying suite defaults. Returns an
// error for unknown or misconfigured types.
func Build(spec config.TestSpec) (TestCase, error) {
	switch spec.Type {
	case "shell":
		return &shellTest{spec: spec}, nil
	case "applaunch":
		return &appLaunchTest{spec: spec}, nil
	case "resource":
		return &resourceTest{spec: spec}, nil
	case "gfxinfo":
		return &gfxinfoTest{spec: spec}, nil
	case "monkey":
		return &monkeyTest{spec: spec}, nil
	default:
		return nil, fmt.Errorf("unknown test type %q", spec.Type)
	}
}

// sleep waits for d, or returns ctx.Err() if the context is cancelled first.
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
