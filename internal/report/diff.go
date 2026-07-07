package report

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/cd4li/adbench/internal/metrics"
	"github.com/cd4li/adbench/internal/store"
)

// Diff is the result of comparing a baseline build against a candidate build.
type Diff struct {
	Baseline   string        `json:"baseline"`
	Candidate  string        `json:"candidate"`
	Threshold  float64       `json:"threshold_pct"`
	Metrics    []MetricDelta `json:"metrics"`
	NewCrashes []metrics.Crash `json:"new_crashes"`
	Regressions int          `json:"regressions"`
}

// MetricDelta is the mean change of one metric across the devices common to
// both builds.
type MetricDelta struct {
	Name         string  `json:"name"`
	Unit         string  `json:"unit"`
	BaselineMean float64 `json:"baseline_mean"`
	CandidateMean float64 `json:"candidate_mean"`
	DeltaPct     float64 `json:"delta_pct"`
	Regression   bool    `json:"regression"`
	HigherIsBad  bool    `json:"higher_is_bad"`
}

// higherIsBetter reports whether a larger value is an improvement for a metric.
// Throughput-like metrics (frame counts, injected events) improve when larger;
// everything else here (latency, jank, memory, temperature, cpu, crashes) is a
// cost that regresses when it grows.
func higherIsBetter(name string) bool {
	for _, k := range []string{"total_frames", "events_injected"} {
		if strings.Contains(name, k) {
			return true
		}
	}
	return false
}

// ComputeDiff builds a regression diff. threshold is the percent change beyond
// which a cost metric counts as a regression (e.g. 15 == 15%).
func ComputeDiff(baseline, candidate string, base, cand map[string][]store.MetricPoint, baseRuns, candRuns []store.RunView, threshold float64) Diff {
	d := Diff{Baseline: baseline, Candidate: candidate, Threshold: threshold}

	names := map[string]bool{}
	for n := range base {
		names[n] = true
	}
	for n := range cand {
		names[n] = true
	}
	var sorted []string
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)

	for _, name := range sorted {
		bMean, bOK := meanOf(base[name])
		cMean, cOK := meanOf(cand[name])
		if !bOK || !cOK {
			continue // metric not present in both builds
		}
		md := MetricDelta{
			Name:          name,
			Unit:          unitOf(cand[name]),
			BaselineMean:  bMean,
			CandidateMean: cMean,
			HigherIsBad:   !higherIsBetter(name),
		}
		if bMean != 0 {
			md.DeltaPct = (cMean - bMean) / bMean * 100
		}
		// Regression when a cost metric grows past threshold, or a throughput
		// metric shrinks past threshold.
		if md.HigherIsBad {
			md.Regression = md.DeltaPct > threshold
		} else {
			md.Regression = md.DeltaPct < -threshold
		}
		if md.Regression {
			d.Regressions++
		}
		d.Metrics = append(d.Metrics, md)
	}

	d.NewCrashes = newCrashes(baseRuns, candRuns)
	return d
}

// newCrashes returns crashes in the candidate not present (by package+kind) in
// the baseline.
func newCrashes(baseRuns, candRuns []store.RunView) []metrics.Crash {
	seen := map[string]bool{}
	for _, r := range baseRuns {
		for _, c := range r.Crashes {
			seen[c.Package+"|"+c.Kind] = true
		}
	}
	var out []metrics.Crash
	for _, r := range candRuns {
		for _, c := range r.Crashes {
			if !seen[c.Package+"|"+c.Kind] {
				out = append(out, c)
			}
		}
	}
	return out
}

func meanOf(pts []store.MetricPoint) (float64, bool) {
	if len(pts) == 0 {
		return 0, false
	}
	var sum float64
	for _, p := range pts {
		sum += p.Value
	}
	return sum / float64(len(pts)), true
}

func unitOf(pts []store.MetricPoint) string {
	if len(pts) == 0 {
		return ""
	}
	return pts[0].Unit
}

// RenderDiff writes a human-readable diff table. Regressions are flagged.
func RenderDiff(w io.Writer, d Diff) {
	fmt.Fprintf(w, "Regression diff: %s (baseline) → %s (candidate), threshold ±%.0f%%\n\n",
		d.Baseline, d.Candidate, d.Threshold)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "METRIC\tBASELINE\tCANDIDATE\tΔ%\tFLAG")
	for _, m := range d.Metrics {
		flag := ""
		if m.Regression {
			flag = "⚠ REGRESSION"
		} else if (m.HigherIsBad && m.DeltaPct < -d.Threshold) || (!m.HigherIsBad && m.DeltaPct > d.Threshold) {
			flag = "✓ improved"
		}
		fmt.Fprintf(tw, "%s\t%s %s\t%s %s\t%+.1f%%\t%s\n",
			m.Name, fmtVal(m.BaselineMean), m.Unit, fmtVal(m.CandidateMean), m.Unit, m.DeltaPct, flag)
	}
	tw.Flush()

	fmt.Fprintf(w, "\n%d regression(s), %d new crash(es)\n", d.Regressions, len(d.NewCrashes))
	for _, c := range d.NewCrashes {
		fmt.Fprintf(w, "  ⚠ NEW %s [%s] seed=%d\n", c.Package, c.Kind, c.Seed)
	}
}
