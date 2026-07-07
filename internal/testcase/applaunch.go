package testcase

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/cd4li/adbench/internal/config"
	"github.com/cd4li/adbench/internal/metrics"
)

// appLaunchTest measures activity start latency via `am start -W`. For each
// package it resolves the launchable component, then repeatedly cold-starts it
// (force-stop via `-S`) and records TotalTime / WaitTime reported by ActivityManager.
type appLaunchTest struct {
	spec config.TestSpec
}

func (t *appLaunchTest) Type() string  { return "applaunch" }
func (t *appLaunchTest) Label() string { return t.spec.Label() }

var (
	reTotalTime = regexp.MustCompile(`(?m)^TotalTime:\s*(\d+)`)
	reWaitTime  = regexp.MustCompile(`(?m)^WaitTime:\s*(\d+)`)
	reStatusOK  = regexp.MustCompile(`(?m)^Status:\s*ok`)
	// Printed when the target activity was already at the front of its task, in
	// which case no TotalTime/WaitTime is reported.
	reBroughtToFront = regexp.MustCompile(`brought to the front`)
)

func (t *appLaunchTest) Run(ctx context.Context, e *Exec) (metrics.Sample, error) {
	var s metrics.Sample
	for _, pkg := range t.spec.TargetPackages() {
		component, err := t.resolveComponent(ctx, e, pkg)
		if err != nil {
			return s, fmt.Errorf("resolve %s: %w", pkg, err)
		}
		// Ensure a cold first iteration regardless of prior foreground state.
		_, _ = e.Shell(ctx, "am", "force-stop", pkg)
		var totals, waits []float64
		for i := 0; i < t.spec.Iterations; i++ {
			out, err := e.Shell(ctx, "am", "start", "-W", "-S", "-n", component)
			if err != nil {
				return s, fmt.Errorf("am start %s: %w", component, err)
			}
			if !reStatusOK.MatchString(out) {
				return s, fmt.Errorf("am start %s did not report Status: ok:\n%s", component, out)
			}
			if reBroughtToFront.MatchString(out) {
				// Activity was already foregrounded, so ActivityManager reports no
				// launch timing. Force-stop and retry this iteration once.
				_, _ = e.Shell(ctx, "am", "force-stop", pkg)
				out, err = e.Shell(ctx, "am", "start", "-W", "-S", "-n", component)
				if err != nil {
					return s, fmt.Errorf("am start %s (retry): %w", component, err)
				}
			}
			if v, ok := matchInt(reTotalTime, out); ok {
				totals = append(totals, v)
			}
			if v, ok := matchInt(reWaitTime, out); ok {
				waits = append(waits, v)
			}
			// Force-stop so the next iteration is a genuine cold start.
			_, _ = e.Shell(ctx, "am", "force-stop", pkg)
		}
		prefix := metricKey(pkg)
		if len(totals) > 0 || len(waits) > 0 {
			e.Log.Debug("applaunch", "pkg", pkg, "totals", len(totals), "waits", len(waits))
			t.summarize(&s, prefix, totals, waits)
		}
		s.SetRaw("component_"+pkg, component)
	}
	return s, nil
}

// summarize records aggregate stats for whichever timings ActivityManager
// reported. Some builds emit only WaitTime (LaunchState UNKNOWN) — record that
// rather than nothing.
func (t *appLaunchTest) summarize(s *metrics.Sample, prefix string, totals, waits []float64) {
	if len(totals) > 0 {
		s.AddStats(prefix+"_total_ms", "ms", totals)
	}
	if len(waits) > 0 {
		s.AddStats(prefix+"_wait_ms", "ms", waits)
	}
}

// resolveComponent finds the launchable component ("pkg/.Activity") for a
// package via `cmd package resolve-activity`.
func (t *appLaunchTest) resolveComponent(ctx context.Context, e *Exec, pkg string) (string, error) {
	out, err := e.Shell(ctx, "cmd", "package", "resolve-activity", "--brief", pkg)
	if err != nil {
		return "", err
	}
	// Output's last non-empty line is the component "pkg/.Activity".
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.Contains(line, "/") && strings.HasPrefix(line, pkg) {
			return line, nil
		}
	}
	return "", fmt.Errorf("no launchable activity found (output: %q)", strings.TrimSpace(out))
}

func matchInt(re *regexp.Regexp, s string) (float64, bool) {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// metricKey turns a package name into a metric-name-safe key.
func metricKey(pkg string) string {
	return strings.ReplaceAll(pkg, ".", "_")
}
