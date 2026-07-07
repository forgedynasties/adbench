// Package metrics defines the data a test case produces: scalar aggregates,
// time series samples, and captured crashes.
package metrics

import (
	"sort"
	"time"
)

// Sample is the full output of a single test case run on a single device.
type Sample struct {
	Metrics []Metric          `json:"metrics,omitempty"` // scalar aggregates
	Series  []Point           `json:"series,omitempty"`  // time-series samples
	Crashes []Crash           `json:"crashes,omitempty"`
	Raw     map[string]string `json:"raw,omitempty"` // captured text for debugging
}

// Metric is a single scalar result, e.g. {launch_total_ms_p90, 412, ms}.
type Metric struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit,omitempty"`
}

// Point is one time-series sample taken during a test.
type Point struct {
	TS    time.Time `json:"ts"`
	Name  string    `json:"name"`
	Value float64   `json:"value"`
}

// Crash is a fatal exception or ANR captured during a test.
type Crash struct {
	Package    string    `json:"package"`
	Seed       int       `json:"seed"`
	Kind       string    `json:"kind"` // FATAL | ANR | NATIVE
	TS         time.Time `json:"ts"`
	Stacktrace string    `json:"stacktrace"`
	Logcat     string    `json:"logcat,omitempty"` // captured window around the crash
}

// Add appends a scalar metric.
func (s *Sample) Add(name string, value float64, unit string) {
	s.Metrics = append(s.Metrics, Metric{Name: name, Value: value, Unit: unit})
}

// AddPoint appends a time-series sample.
func (s *Sample) AddPoint(ts time.Time, name string, value float64) {
	s.Series = append(s.Series, Point{TS: ts, Name: name, Value: value})
}

// SetRaw stores a raw captured blob under a key.
func (s *Sample) SetRaw(key, value string) {
	if s.Raw == nil {
		s.Raw = map[string]string{}
	}
	s.Raw[key] = value
}

// Get returns the value of the first metric with the given name, and whether
// it was found.
func (s *Sample) Get(name string) (float64, bool) {
	for _, m := range s.Metrics {
		if m.Name == name {
			return m.Value, true
		}
	}
	return 0, false
}

// Stats computes common aggregate statistics over a slice of values.
type Stats struct {
	Count       int
	Min, Max    float64
	Mean        float64
	P50, P90    float64
	P95, P99    float64
}

// Summarize computes Stats over values (which it copies before sorting).
func Summarize(values []float64) Stats {
	n := len(values)
	if n == 0 {
		return Stats{}
	}
	sorted := make([]float64, n)
	copy(sorted, values)
	sort.Float64s(sorted)

	var sum float64
	for _, v := range sorted {
		sum += v
	}
	return Stats{
		Count: n,
		Min:   sorted[0],
		Max:   sorted[n-1],
		Mean:  sum / float64(n),
		P50:   percentile(sorted, 50),
		P90:   percentile(sorted, 90),
		P95:   percentile(sorted, 95),
		P99:   percentile(sorted, 99),
	}
}

// percentile returns the p-th percentile (0-100) of a pre-sorted slice using
// nearest-rank.
func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	rank := int((p/100)*float64(n-1) + 0.5)
	if rank < 0 {
		rank = 0
	}
	if rank >= n {
		rank = n - 1
	}
	return sorted[rank]
}

// AddStats appends a standard set of aggregate metrics for a named measurement
// (e.g. prefix "launch_total_ms" yields _min/_mean/_p50/_p90/_p95/_p99/_max).
func (s *Sample) AddStats(prefix, unit string, values []float64) Stats {
	st := Summarize(values)
	s.Add(prefix+"_min", st.Min, unit)
	s.Add(prefix+"_mean", st.Mean, unit)
	s.Add(prefix+"_p50", st.P50, unit)
	s.Add(prefix+"_p90", st.P90, unit)
	s.Add(prefix+"_p95", st.P95, unit)
	s.Add(prefix+"_p99", st.P99, unit)
	s.Add(prefix+"_max", st.Max, unit)
	return st
}
