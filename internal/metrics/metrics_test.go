package metrics

import "testing"

func TestSummarize(t *testing.T) {
	got := Summarize([]float64{10, 20, 30, 40, 50})
	if got.Count != 5 {
		t.Errorf("Count = %d, want 5", got.Count)
	}
	if got.Min != 10 || got.Max != 50 {
		t.Errorf("Min/Max = %v/%v, want 10/50", got.Min, got.Max)
	}
	if got.Mean != 30 {
		t.Errorf("Mean = %v, want 30", got.Mean)
	}
	if got.P50 != 30 {
		t.Errorf("P50 = %v, want 30", got.P50)
	}
	if got.P90 != 50 {
		t.Errorf("P90 = %v, want 50", got.P90)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	if got := Summarize(nil); got.Count != 0 {
		t.Errorf("empty Count = %d, want 0", got.Count)
	}
}

func TestAddStats(t *testing.T) {
	var s Sample
	s.AddStats("launch_ms", "ms", []float64{100, 200, 300})
	if v, ok := s.Get("launch_ms_mean"); !ok || v != 200 {
		t.Errorf("launch_ms_mean = %v (ok=%v), want 200", v, ok)
	}
	if _, ok := s.Get("launch_ms_p99"); !ok {
		t.Error("expected launch_ms_p99 to be present")
	}
}
