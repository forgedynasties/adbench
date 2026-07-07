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

// resourceTest samples CPU, memory, thermal, and battery on an interval while a
// package is running. Each captured signal becomes a time-series and a set of
// mean/max aggregate metrics. Signals that cannot be parsed on a given device
// are skipped rather than failing the test.
type resourceTest struct {
	spec config.TestSpec
}

func (t *resourceTest) Type() string  { return "resource" }
func (t *resourceTest) Label() string { return t.spec.Label() }

func (t *resourceTest) Run(ctx context.Context, e *Exec) (metrics.Sample, error) {
	var s metrics.Sample
	pkg := t.spec.Package

	duration := t.spec.Duration.D()
	if duration <= 0 {
		duration = 30 * time.Second
	}
	interval := t.spec.Interval.D()
	if interval <= 0 {
		interval = time.Second
	}

	// Ensure the target app is running so meminfo/cpu have a live process to
	// read — a prior test may have force-stopped it.
	if _, err := e.Shell(ctx, "monkey", "-p", pkg, "-c", "android.intent.category.LAUNCHER", "1"); err != nil {
		e.Log.Debug("resource: launch failed, sampling anyway", "pkg", pkg, "err", err)
	}
	_ = sleep(ctx, 2*time.Second) // let it come to the foreground

	series := map[string][]float64{}
	deadline := time.Now().Add(duration)
	for time.Now().Before(deadline) {
		ts := time.Now()
		for name, val := range t.sampleOnce(ctx, e, pkg) {
			s.AddPoint(ts, name, val)
			series[name] = append(series[name], val)
		}
		if err := sleep(ctx, interval); err != nil {
			break // context cancelled/timeout: stop sampling, keep what we have
		}
	}

	for name, vals := range series {
		st := metrics.Summarize(vals)
		unit := unitFor(name)
		s.Add(name+"_mean", st.Mean, unit)
		s.Add(name+"_max", st.Max, unit)
		s.Add(name+"_p90", st.P90, unit)
	}
	return s, nil
}

// sampleOnce collects one reading of each signal. Missing signals are omitted.
func (t *resourceTest) sampleOnce(ctx context.Context, e *Exec, pkg string) map[string]float64 {
	out := map[string]float64{}

	if v, ok := t.pss(ctx, e, pkg); ok {
		out["mem_pss_mb"] = v / 1024
	}
	if v, ok := t.cpuPct(ctx, e, pkg); ok {
		out["cpu_pct"] = v
	}
	if v, ok := t.socTemp(ctx, e); ok {
		out["soc_temp_c"] = v
	}
	bl, bt := t.battery(ctx, e)
	if bl >= 0 {
		out["batt_level_pct"] = bl
	}
	if bt >= 0 {
		out["batt_temp_c"] = bt
	}
	return out
}

var reMeminfoTotal = regexp.MustCompile(`(?m)^\s*TOTAL(?:\s+PSS)?:?\s+(\d+)`)

// pss reads TOTAL PSS (in KB) from `dumpsys meminfo <pkg>`.
func (t *resourceTest) pss(ctx context.Context, e *Exec, pkg string) (float64, bool) {
	out, err := e.Shell(ctx, "dumpsys", "meminfo", pkg)
	if err != nil {
		return 0, false
	}
	return matchInt(reMeminfoTotal, out)
}

// cpuPct reads the process CPU percentage via `top` (best effort; toybox top
// column layout varies, so we locate the pid row and take its numeric %CPU).
func (t *resourceTest) cpuPct(ctx context.Context, e *Exec, pkg string) (float64, bool) {
	pid, err := e.ShellLine(ctx, "pidof "+pkg)
	if err != nil || pid == "" {
		return 0, false
	}
	pid = strings.Fields(pid)[0]
	out, err := e.Shell(ctx, "top", "-b", "-n", "1", "-p", pid)
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || f[0] != pid {
			continue
		}
		// toybox top columns: PID USER PR NI VIRT RES SHR S %CPU %MEM TIME+ ARGS
		// %CPU is the field after the single-char state (index 8).
		if v, err := strconv.ParseFloat(strings.TrimSuffix(f[8], "%"), 64); err == nil {
			return v, true
		}
	}
	return 0, false
}

var reThermalZone = regexp.MustCompile(`^\d+$`)

// socTemp reads thermal_zone0 (millidegrees C) if present.
func (t *resourceTest) socTemp(ctx context.Context, e *Exec) (float64, bool) {
	out, err := e.ShellLine(ctx, "cat /sys/class/thermal/thermal_zone0/temp 2>/dev/null")
	if err != nil || !reThermalZone.MatchString(out) {
		return 0, false
	}
	milli, err := strconv.ParseFloat(out, 64)
	if err != nil {
		return 0, false
	}
	return milli / 1000, true
}

var (
	reBattLevel = regexp.MustCompile(`(?m)^\s*level:\s*(\d+)`)
	reBattTemp  = regexp.MustCompile(`(?m)^\s*temperature:\s*(\d+)`)
)

// battery returns (level %, temperature C); either is -1 if unavailable.
func (t *resourceTest) battery(ctx context.Context, e *Exec) (level, temp float64) {
	level, temp = -1, -1
	out, err := e.Shell(ctx, "dumpsys", "battery")
	if err != nil {
		return
	}
	if v, ok := matchInt(reBattLevel, out); ok {
		level = v
	}
	if v, ok := matchInt(reBattTemp, out); ok {
		temp = v / 10 // dumpsys battery reports tenths of a degree
	}
	return
}

func unitFor(name string) string {
	switch {
	case strings.HasSuffix(name, "_mb"):
		return "MB"
	case strings.HasSuffix(name, "_pct"):
		return "%"
	case strings.HasSuffix(name, "_c"):
		return "C"
	default:
		return ""
	}
}
