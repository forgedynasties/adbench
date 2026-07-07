package report

import "testing"

import "github.com/cd4li/adbench/internal/store"

func TestComputeDiffRegression(t *testing.T) {
	base := map[string][]store.MetricPoint{
		"launch_total_ms_p50": {{Serial: "a", Value: 100, Unit: "ms"}},
		"gfx_total_frames":    {{Serial: "a", Value: 1000}},
	}
	cand := map[string][]store.MetricPoint{
		"launch_total_ms_p50": {{Serial: "a", Value: 130, Unit: "ms"}}, // +30% cost -> regression
		"gfx_total_frames":    {{Serial: "a", Value: 700}},             // -30% throughput -> regression
	}
	d := ComputeDiff("b1", "b2", base, cand, nil, nil, 15)
	if d.Regressions != 2 {
		t.Fatalf("expected 2 regressions, got %d (%+v)", d.Regressions, d.Metrics)
	}
	for _, m := range d.Metrics {
		if m.Name == "launch_total_ms_p50" && (m.DeltaPct < 29 || m.DeltaPct > 31) {
			t.Errorf("launch delta = %.1f, want ~30", m.DeltaPct)
		}
	}
}

func TestComputeDiffNoRegression(t *testing.T) {
	base := map[string][]store.MetricPoint{"cpu_pct": {{Serial: "a", Value: 50}}}
	cand := map[string][]store.MetricPoint{"cpu_pct": {{Serial: "a", Value: 52}}} // +4% under threshold
	d := ComputeDiff("b1", "b2", base, cand, nil, nil, 15)
	if d.Regressions != 0 {
		t.Fatalf("expected 0 regressions, got %d", d.Regressions)
	}
}
