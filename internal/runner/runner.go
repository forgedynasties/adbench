// Package runner orchestrates a suite across many devices concurrently, with
// per-device isolation, quarantine on disconnect, per-test retry/timeout, and
// persistence to the store.
package runner

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/cd4li/adbench/internal/adb"
	"github.com/cd4li/adbench/internal/config"
	"github.com/cd4li/adbench/internal/device"
	"github.com/cd4li/adbench/internal/store"
	"github.com/cd4li/adbench/internal/testcase"
)

// Runner executes suites. Construct with New.
type Runner struct {
	client      *adb.Client
	store       *store.Store
	log         *slog.Logger
	concurrency int
	now         func() time.Time
}

// New builds a Runner. concurrency <= 0 means unbounded (one goroutine/device).
func New(client *adb.Client, st *store.Store, concurrency int) *Runner {
	// Tests manage their own deadlines; disable the client's per-call ceiling so
	// long monkey/resource runs are not truncated.
	client.Timeout = 0
	return &Runner{
		client:      client,
		store:       st,
		log:         slog.Default(),
		concurrency: concurrency,
		now:         time.Now,
	}
}

// Summary is the aggregate outcome of running a suite.
type Summary struct {
	Suite   string
	Started time.Time
	Devices []DeviceRun
}

// DeviceRun is the outcome for a single device.
type DeviceRun struct {
	Device  device.Device
	BuildID string
	RunID   int64
	Status  string // completed | quarantined | failed
	Results []TestResult
	Err     error
}

// TestResult is the outcome of one test on one device.
type TestResult struct {
	Type     string
	Label    string
	Status   string // pass | fail
	Err      string
	Duration time.Duration
}

// Run executes suite against all matching devices concurrently and returns a
// summary. Persistence happens as it goes, so a partial run still yields data.
func (r *Runner) Run(ctx context.Context, suite *config.Suite, buildOverride string) (*Summary, error) {
	discoverCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	devs, err := r.client.Devices(discoverCtx)
	cancel()
	if err != nil {
		return nil, err
	}
	devs = selectDevices(devs, suite.Devices)

	summary := &Summary{Suite: suite.Name, Started: r.now()}
	if len(devs) == 0 {
		return summary, nil
	}

	// Build test cases once; they are safe to share across device goroutines.
	cases := make([]testcase.TestCase, 0, len(suite.Tests))
	for _, spec := range suite.Tests {
		tc, err := testcase.Build(spec)
		if err != nil {
			return nil, err
		}
		cases = append(cases, tc)
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		sem  = newSemaphore(r.concurrency)
	)
	results := make([]DeviceRun, len(devs))
	for i := range devs {
		wg.Add(1)
		go func(idx int, d device.Device) {
			defer wg.Done()
			sem.acquire()
			defer sem.release()
			dr := r.runDevice(ctx, suite, cases, d, buildOverride)
			mu.Lock()
			results[idx] = dr
			mu.Unlock()
		}(i, devs[i])
	}
	wg.Wait()
	summary.Devices = results
	return summary, nil
}

// runDevice runs the whole suite against one device, persisting as it goes.
func (r *Runner) runDevice(ctx context.Context, suite *config.Suite, cases []testcase.TestCase, d device.Device, buildOverride string) DeviceRun {
	log := r.log.With("serial", d.Serial)
	dr := DeviceRun{Device: d, Status: "completed"}

	now := r.now()
	propCtx, propCancel := context.WithTimeout(ctx, 10*time.Second)
	buildID := buildOverride
	if buildID == "" {
		buildID = d.BuildID
	}
	if buildID == "" {
		// ro.build.id was not pre-enriched; read it now.
		buildID, _ = r.client.Getprop(propCtx, d.TransportID, "ro.build.id")
	}
	if buildID == "" {
		buildID = "unknown"
	}
	fingerprint, _ := r.client.Getprop(propCtx, d.TransportID, "ro.build.fingerprint")
	propCancel()
	dr.BuildID = buildID
	if err := r.store.UpsertBuild(buildID, fingerprint, now); err != nil {
		dr.Status, dr.Err = "failed", err
		return dr
	}
	if err := r.store.UpsertDevice(d.Serial, d.Product, d.Model, now); err != nil {
		dr.Status, dr.Err = "failed", err
		return dr
	}
	runID, err := r.store.StartRun(buildID, d.Serial, suite.Name, now)
	if err != nil {
		dr.Status, dr.Err = "failed", err
		return dr
	}
	dr.RunID = runID

	// Wireless safety: keep the debug link from being severed by a radio toggle
	// during any test on this device. Restored when the device run ends.
	restore := r.hardenWireless(ctx, d)
	defer restore()
	if d.Wireless() && suiteHasMonkey(suite) {
		log.Warn("wireless device + monkey: a direct Wi-Fi toggle can still drop the link; USB is safest for stress/soak runs")
	}

	for i, tc := range cases {
		spec := suite.Tests[i]

		// Safety guard: never fuzz connectivity settings on a wireless device —
		// that is what severs the adb-over-TCP link. Skip with a clear reason
		// instead of running it.
		if reason, blocked := connectivityGuard(d, spec, suite.AllowConnectivityRisk); blocked {
			log.Warn("skipping connectivity-risky test on wireless device", "test", spec.Label(), "reason", reason)
			rec := store.ResultRecord{TestType: tc.Type(), Label: tc.Label(), Status: "skipped", Err: reason}
			if serr := r.store.SaveResult(runID, rec); serr != nil {
				log.Error("save skipped result", "err", serr)
			}
			dr.Results = append(dr.Results, TestResult{Type: tc.Type(), Label: tc.Label(), Status: "skipped", Err: reason})
			continue
		}

		// Watchdog: re-resolve the device (fresh transport id) before each test.
		// A disconnected device is quarantined with a partial run, never
		// crashing the process or blocking other devices.
		resolved, ok := r.resolve(ctx, d.Serial)
		if !ok {
			log.Warn("device unavailable, quarantining", "after_test", i)
			dr.Status = "quarantined"
			break
		}
		exec := testcase.NewExec(r.client, resolved)

		tr := r.runTest(ctx, runID, exec, tc, spec)
		dr.Results = append(dr.Results, tr)
	}

	status := dr.Status
	if err := r.store.FinishRun(runID, r.now(), status); err != nil {
		log.Error("finish run", "err", err)
	}
	return dr
}

// runTest runs one test with bounded retry and a per-test timeout, then
// persists the result.
func (r *Runner) runTest(ctx context.Context, runID int64, exec *testcase.Exec, tc testcase.TestCase, spec config.TestSpec) TestResult {
	tr := TestResult{Type: tc.Type(), Label: tc.Label(), Status: "pass"}
	attempts := spec.Retries + 1
	start := r.now()

	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		testCtx, cancel := context.WithTimeout(ctx, spec.Timeout.D())
		sample, err := tc.Run(testCtx, exec)
		cancel()
		if err == nil {
			tr.Duration = r.now().Sub(start)
			// Stamp crash timestamps that the collector left zero.
			for i := range sample.Crashes {
				if sample.Crashes[i].TS.IsZero() {
					sample.Crashes[i].TS = r.now()
				}
			}
			rec := store.ResultRecord{TestType: tc.Type(), Label: tc.Label(), Status: "pass", Sample: sample}
			if serr := r.store.SaveResult(runID, rec); serr != nil {
				r.log.Error("save result", "err", serr, "serial", exec.Device.Serial)
			}
			return tr
		}
		lastErr = err
		r.log.Warn("test attempt failed", "test", tc.Label(), "attempt", attempt, "err", err, "serial", exec.Device.Serial)
	}

	tr.Status = "fail"
	tr.Err = lastErr.Error()
	tr.Duration = r.now().Sub(start)
	rec := store.ResultRecord{TestType: tc.Type(), Label: tc.Label(), Status: "fail", Err: tr.Err}
	if serr := r.store.SaveResult(runID, rec); serr != nil {
		r.log.Error("save result", "err", serr, "serial", exec.Device.Serial)
	}
	return tr
}

// resolve re-polls adb and returns the device by serial with a fresh transport
// id, plus whether it is currently ready.
func (r *Runner) resolve(ctx context.Context, serial string) (device.Device, bool) {
	pollCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	devs, err := r.client.Devices(pollCtx)
	if err != nil {
		return device.Device{}, false
	}
	for _, d := range devs {
		if d.Serial == serial {
			return d, d.State.Ready()
		}
	}
	return device.Device{}, false
}

// selectDevices applies the suite's device filter.
func selectDevices(devs []device.Device, f config.DeviceFilter) []device.Device {
	if len(f.Only) == 0 {
		// Default: all ready devices.
		var out []device.Device
		for _, d := range devs {
			if d.State.Ready() {
				out = append(out, d)
			}
		}
		return out
	}
	want := map[string]bool{}
	for _, id := range f.Only {
		want[strings.TrimSpace(id)] = true
	}
	var out []device.Device
	for _, d := range devs {
		if !d.State.Ready() {
			continue
		}
		if want[d.Serial] {
			out = append(out, d)
		}
	}
	return out
}
