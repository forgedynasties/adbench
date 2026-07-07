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
type monkeyTest struct {
	spec config.TestSpec
}

func (t *monkeyTest) Type() string  { return "monkey" }
func (t *monkeyTest) Label() string { return t.spec.Label() }

var (
	reMonkeyCrash = regexp.MustCompile(`^\s*//\s*(CRASH|NOT RESPONDING):\s*(\S+)`)
	reMonkeyDone  = regexp.MustCompile(`Events injected:\s*(\d+)`)
)

func (t *monkeyTest) Run(ctx context.Context, e *Exec) (metrics.Sample, error) {
	var s metrics.Sample
	pkgs := t.spec.TargetPackages()

	events := t.spec.Events
	if events == 0 {
		events = 10000
	}
	seed := t.spec.Seed

	// Clear the crash buffer so we only capture crashes from this run.
	if t.spec.CaptureLogcat {
		_, _, _ = e.ShellRaw(ctx, "logcat", "-c", "-b", "crash")
	}

	args := []string{"monkey"}
	for _, p := range pkgs {
		args = append(args, "-p", p)
	}
	if seed != 0 {
		args = append(args, "-s", strconv.Itoa(seed))
	}
	if thr := t.spec.Throttle.D(); thr > 0 {
		args = append(args, "--throttle", strconv.Itoa(int(thr.Milliseconds())))
	}
	// --pct-syskeys 0 avoids the monkey leaving the app via system keys.
	args = append(args, "--pct-syskeys", "0", "-v", "-v", strconv.Itoa(events))

	// Monkey exits non-zero when it aborts on a crash — that is a finding, not a
	// failure, so use the raw runner (no retry, tolerate non-zero exit).
	out, exit, err := e.ShellRaw(ctx, args...)
	if err != nil {
		return s, err // genuine adb/transport failure
	}
	s.SetRaw("monkey", out)

	injected := events
	if v, ok := matchInt(reMonkeyDone, out); ok {
		injected = int(v)
	}
	s.Add("monkey_events_injected", float64(injected), "")

	crashes := t.parseCrashes(out, seed)
	if t.spec.CaptureLogcat && len(crashes) > 0 {
		if logs, _, lerr := e.ShellRaw(ctx, "logcat", "-d", "-b", "crash", "-t", "500"); lerr == nil {
			// Attach the crash buffer to every crash from this run; monkey stops
			// on the first crash so this is the relevant window.
			for i := range crashes {
				crashes[i].Logcat = logs
			}
		}
	}
	s.Crashes = crashes
	s.Add("monkey_crashes", float64(len(crashes)), "")
	// A non-zero exit with no parsed crash still signals an abnormal stop.
	if exit != 0 && len(crashes) == 0 {
		e.Log.Warn("monkey exited non-zero without a parsed crash", "exit", exit)
		s.Add("monkey_aborted", 1, "")
	}
	return s, nil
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
