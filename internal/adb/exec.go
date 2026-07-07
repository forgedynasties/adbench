// Package adb wraps the `adb` command-line tool with timeouts, bounded
// retries, and device discovery. We shell out rather than reimplement the adb
// wire protocol: it is far more robust and matches real adb behavior exactly.
package adb

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Client invokes the adb binary. The zero value is not usable; use New.
type Client struct {
	Path    string        // path to adb binary
	Timeout time.Duration // per-invocation deadline
	Retries int           // extra attempts on failure (0 = single attempt)
	Backoff time.Duration // base delay between retries (grows linearly)
	Log     *slog.Logger
}

// New returns a Client with sensible defaults, discovering adb on PATH.
func New() (*Client, error) {
	path, err := exec.LookPath("adb")
	if err != nil {
		return nil, fmt.Errorf("adb not found on PATH: %w", err)
	}
	return &Client{
		Path:    path,
		Timeout: 30 * time.Second,
		Retries: 2,
		Backoff: 500 * time.Millisecond,
		Log:     slog.Default(),
	}, nil
}

// Run executes `adb <args...>` against the whole daemon (no device target).
func (c *Client) Run(ctx context.Context, args ...string) (string, error) {
	return c.run(ctx, args)
}

// RunTransport executes `adb -t <transportID> <args...>` against one device.
// The transport id must be resolved from a fresh discovery poll — it is not
// stable across reconnects.
func (c *Client) RunTransport(ctx context.Context, transportID int, args ...string) (string, error) {
	full := append([]string{"-t", strconv.Itoa(transportID)}, args...)
	return c.run(ctx, full)
}

// Getprop reads a single system property from a device by transport id.
func (c *Client) Getprop(ctx context.Context, transportID int, prop string) (string, error) {
	out, err := c.RunTransport(ctx, transportID, "shell", "getprop", prop)
	return strings.TrimSpace(out), err
}

// run performs the invocation with per-attempt timeout and bounded retry.
func (c *Client) run(ctx context.Context, args []string) (string, error) {
	var lastErr error
	attempts := c.Retries + 1
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			delay := time.Duration(attempt) * c.Backoff
			c.Log.Debug("adb retry", "attempt", attempt, "args", args, "delay", delay, "err", lastErr)
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(delay):
			}
		}

		attemptCtx, cancel := context.WithTimeout(ctx, c.Timeout)
		cmd := exec.CommandContext(attemptCtx, c.Path, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		cancel()

		if err == nil {
			return stdout.String(), nil
		}
		lastErr = fmt.Errorf("adb %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))

		// A cancelled parent context is terminal — do not keep retrying.
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
	return "", lastErr
}
