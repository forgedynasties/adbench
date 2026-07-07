package testcase

import (
	"context"
	"time"

	"github.com/cd4li/adbench/internal/config"
	"github.com/cd4li/adbench/internal/metrics"
)

// shellTest runs a raw shell command and records its wall-clock duration. It is
// the smoke test that exercises the full run→store→report pipeline without
// depending on any device instrumentation.
type shellTest struct {
	spec config.TestSpec
}

func (t *shellTest) Type() string  { return "shell" }
func (t *shellTest) Label() string { return t.spec.Label() }

func (t *shellTest) Run(ctx context.Context, e *Exec) (metrics.Sample, error) {
	var s metrics.Sample
	var durations []float64
	for i := 0; i < t.spec.Iterations; i++ {
		start := time.Now()
		out, err := e.ShellLine(ctx, t.spec.Command)
		elapsed := time.Since(start)
		if err != nil {
			return s, err
		}
		durations = append(durations, float64(elapsed.Milliseconds()))
		if i == 0 {
			s.SetRaw("output", out)
		}
	}
	s.AddStats("shell_ms", "ms", durations)
	return s, nil
}
