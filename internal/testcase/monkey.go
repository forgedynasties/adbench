package testcase

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cd4li/adbench/internal/config"
	"github.com/cd4li/adbench/internal/metrics"
)

// monkeyTest runs the Android UI/Application Exerciser Monkey as a stress test
// to surface crashes and ANRs. It uses a fixed seed for reproducibility, parses
// the monkey verbose output for crash markers, and captures the device crash
// logcat buffer so each crash is stored with a stacktrace and log window.
//
// Two modes:
//   - fixed count: run `events` injections once (default 10000).
//   - soak: when `duration` is set, run monkey in batches until the wall-clock
//     target elapses, accumulating every crash across the whole window. Combine
//     with ignore_crashes so a batch keeps going past a crash rather than
//     aborting at the first one.
type monkeyTest struct {
	spec config.TestSpec
}

func (t *monkeyTest) Type() string  { return "monkey" }
func (t *monkeyTest) Label() string { return t.spec.Label() }

// soakBatchEvents is the per-batch injection count in duration (soak) mode. It
// checkpoints crashes periodically and lets the loop honor the deadline and
// context cancellation between batches.
const soakBatchEvents = 2000

var (
	reMonkeyCrash = regexp.MustCompile(`^\s*//\s*(CRASH|NOT RESPONDING):\s*(\S+)`)
	reMonkeyDone  = regexp.MustCompile(`Events injected:\s*(\d+)`)
)

func (t *monkeyTest) Run(ctx context.Context, e *Exec) (metrics.Sample, error) {
	var s metrics.Sample
	seed := t.spec.Seed
	duration := t.spec.Duration.D()

	// Clear the crash buffer so we only capture crashes from this run.
	if t.spec.CaptureLogcat {
		_, _, _ = e.ShellRaw(ctx, "logcat", "-c", "-b", "crash")
	}

	baseArgs := t.baseArgs()

	var (
		allCrashes    []metrics.Crash
		totalInjected int
		batches       int
		aborted       int
	)

	runBatch := func(events int) (bool, error) {
		args := append(append([]string{}, baseArgs...), strconv.Itoa(events))
		// Monkey exits non-zero when it aborts on a crash — that is a finding,
		// not a failure, so use the raw runner (no retry, tolerate non-zero exit).
		out, exit, err := e.ShellRaw(ctx, args...)
		if err != nil {
			return false, err // genuine adb/transport failure
		}
		batches++
		if batches == 1 {
			s.SetRaw("monkey", out) // keep the first batch's raw log for debugging
		}
		injected := events
		if v, ok := matchInt(reMonkeyDone, out); ok {
			injected = int(v)
		}
		totalInjected += injected
		crashes := t.parseCrashes(out, seed)
		allCrashes = append(allCrashes, crashes...)
		if exit != 0 && len(crashes) == 0 {
			aborted++
		}
		// In soak mode, a batch that injects nothing means monkey could not
		// start (e.g. app not installed); signal the caller to stop looping
		// rather than spin.
		progressed := injected > 0 || len(crashes) > 0
		return progressed, nil
	}

	if duration > 0 {
		deadline := time.Now().Add(duration)
		for time.Now().Before(deadline) {
			if ctx.Err() != nil {
				break
			}
			progressed, err := runBatch(soakBatchEvents)
			if err != nil {
				return s, err
			}
			if !progressed {
				e.Log.Warn("monkey soak: batch made no progress, stopping early")
				break
			}
		}
		s.Add("monkey_duration_s", duration.Seconds(), "s")
	} else {
		events := t.spec.Events
		if events == 0 {
			events = 10000
		}
		if _, err := runBatch(events); err != nil {
			return s, err
		}
	}

	if t.spec.CaptureLogcat && len(allCrashes) > 0 {
		// Pull the accumulated crash buffer once at the end; a longer window
		// covers a soak run's multiple crashes.
		if logs, _, lerr := e.ShellRaw(ctx, "logcat", "-d", "-b", "crash", "-t", "2000"); lerr == nil {
			s.SetRaw("crash_logcat", logs)
			for i := range allCrashes {
				allCrashes[i].Logcat = logs
			}
		}
	}

	s.Crashes = allCrashes
	s.Add("monkey_events_injected", float64(totalInjected), "")
	s.Add("monkey_crashes", float64(len(allCrashes)), "")
	if aborted > 0 {
		e.Log.Warn("monkey batches aborted without a parsed crash", "count", aborted)
		s.Add("monkey_aborted", float64(aborted), "")
	}
	return s, nil
}

// baseArgs builds the monkey argument list up to (but not including) the event
// count.
func (t *monkeyTest) baseArgs() []string {
	args := []string{"monkey"}
	for _, p := range t.spec.TargetPackages() {
		args = append(args, "-p", p)
	}
	if t.spec.Seed != 0 {
		args = append(args, "-s", strconv.Itoa(t.spec.Seed))
	}
	throttle := t.spec.Throttle.D()
	if throttle <= 0 && t.spec.Duration > 0 {
		throttle = 50 * time.Millisecond // pace soak runs so duration is meaningful
	}
	if throttle > 0 {
		args = append(args, "--throttle", strconv.Itoa(int(throttle.Milliseconds())))
	}
	if t.spec.IgnoreCrashes {
		// Keep going past crashes/ANRs/native crashes so a soak collects them all.
		args = append(args, "--ignore-crashes", "--ignore-timeouts",
			"--ignore-security-exceptions", "--monitor-native-crashes")
	}
	// --pct-syskeys 0 avoids the monkey leaving the app via system keys.
	args = append(args, "--pct-syskeys", "0", "-v", "-v")
	return args
}

// parseCrashes scans monkey verbose output for CRASH / NOT RESPONDING markers
// and gathers the "// "-prefixed block that follows each as the stacktrace.
func (t *monkeyTest) parseCrashes(out string, seed int) []metrics.Crash {
	var crashes []metrics.Crash
	lines := strings.Split(out, "\n")
	for i := 0; i < len(lines); i++ {
		m := reMonkeyCrash.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		kind := "FATAL"
		if m[1] == "NOT RESPONDING" {
			kind = "ANR"
		}
		var b strings.Builder
		b.WriteString(strings.TrimSpace(lines[i]))
		b.WriteByte('\n')
		// Collect subsequent "// " comment lines as the crash detail block.
		for j := i + 1; j < len(lines) && j < i+80; j++ {
			line := strings.TrimSpace(lines[j])
			if !strings.HasPrefix(line, "//") {
				break
			}
			b.WriteString(line)
			b.WriteByte('\n')
		}
		crashes = append(crashes, metrics.Crash{
			Package:    m[2],
			Seed:       seed,
			Kind:       kind,
			TS:         time.Time{}, // stamped by the runner
			Stacktrace: b.String(),
		})
	}
	return crashes
}
