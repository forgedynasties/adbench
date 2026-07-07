package testcase

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"github.com/cd4li/adbench/internal/config"
	"github.com/cd4li/adbench/internal/metrics"
)

// gfxinfoTest measures rendering performance. It resets gfxinfo stats, drives an
// optional monkey workload to generate frames, then parses aggregate jank and
// frame-time percentiles from `dumpsys gfxinfo <pkg>`.
type gfxinfoTest struct {
	spec config.TestSpec
}

func (t *gfxinfoTest) Type() string  { return "gfxinfo" }
func (t *gfxinfoTest) Label() string { return t.spec.Label() }

var (
	reTotalFrames = regexp.MustCompile(`Total frames rendered:\s*(\d+)`)
	reJankyFrames = regexp.MustCompile(`Janky frames:\s*(\d+)\s*\(([\d.]+)%\)`)
	rePercentile  = regexp.MustCompile(`(\d+)(?:th|st|nd|rd) percentile:\s*(\d+)ms`)
)

func (t *gfxinfoTest) Run(ctx context.Context, e *Exec) (metrics.Sample, error) {
	var s metrics.Sample
	pkg := t.spec.Package

	// Reset accumulated frame stats so we only measure this run's workload.
	if _, err := e.Shell(ctx, "dumpsys", "gfxinfo", pkg, "reset"); err != nil {
		return s, fmt.Errorf("gfxinfo reset: %w", err)
	}

	if err := t.driveWorkload(ctx, e, pkg); err != nil {
		return s, err
	}

	out, err := e.Shell(ctx, "dumpsys", "gfxinfo", pkg)
	if err != nil {
		return s, fmt.Errorf("gfxinfo read: %w", err)
	}
	s.SetRaw("gfxinfo", out)

	if v, ok := matchInt(reTotalFrames, out); ok {
		s.Add("gfx_total_frames", v, "")
	}
	if m := reJankyFrames.FindStringSubmatch(out); m != nil {
		if janky, err := strconv.ParseFloat(m[1], 64); err == nil {
			s.Add("gfx_janky_frames", janky, "")
		}
		if pct, err := strconv.ParseFloat(m[2], 64); err == nil {
			s.Add("gfx_jank_pct", pct, "%")
		}
	}
	for _, m := range rePercentile.FindAllStringSubmatch(out, -1) {
		p, _ := strconv.Atoi(m[1])
		ms, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			continue
		}
		s.Add(fmt.Sprintf("gfx_frame_p%d_ms", p), ms, "ms")
	}
	return s, nil
}

// driveWorkload runs the configured workload (currently monkey) to generate
// frames. If no workload is set, it does nothing and relies on whatever is
// already on screen.
func (t *gfxinfoTest) driveWorkload(ctx context.Context, e *Exec, pkg string) error {
	w := t.spec.Workload
	if w == nil {
		return nil
	}
	switch w.Type {
	case "", "monkey":
		events := w.Events
		if events == 0 {
			events = 500
		}
		args := []string{"monkey", "-p", pkg}
		if w.Seed != 0 {
			args = append(args, "-s", strconv.Itoa(w.Seed))
		}
		if thr := w.Throttle.D(); thr > 0 {
			args = append(args, "--throttle", strconv.Itoa(int(thr.Milliseconds())))
		}
		args = append(args, strconv.Itoa(events))
		if _, err := e.Shell(ctx, args...); err != nil {
			return fmt.Errorf("gfxinfo workload monkey: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("unsupported workload type %q", w.Type)
	}
}
