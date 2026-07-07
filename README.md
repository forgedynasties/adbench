<div align="center">

# adbench

**Automated ADB regression &amp; performance testing across many devices at once.**

Point it at a fleet of `adb`-attached Android devices, hand it a YAML suite, and get
per-device performance numbers, crash captures, and build-over-build regression diffs —
from a single static Go binary.

[![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![Build](https://img.shields.io/badge/build-passing-3fb950)]()
[![License](https://img.shields.io/badge/license-MIT-blue)](#license)

</div>

---

## Why

Testing AOSP builds by hand across a rack of devices is slow and inconsistent. `adbench`
runs a declarative suite concurrently on every attached device, stores results in SQLite,
and tells you what got faster or slower between two builds — and whether anything started
crashing.

It works with **any device that shows a transport id** in `adb devices -l` — USB or
wireless, physical or emulator. Devices are indexed by transport id and keyed on their
stable serial, so mixed fleets and reconnects are handled uniformly: every command is
wrapped with timeouts and bounded retries, a watchdog re-resolves devices between tests,
and a device that disconnects is **quarantined** with a partial result instead of taking
down the run.

## Features

- **Fleet-parallel** — one goroutine per device, bounded worker pool, per-device isolation.
- **Declarative suites** — tests-as-YAML, versionable, no recompile to change what runs.
- **Performance collectors** out of the box:
  - `applaunch` — cold-start latency via `am start -W` (TotalTime / WaitTime, min→p99).
  - `resource` — CPU %, PSS memory, SoC/battery temperature, battery level over a workload.
  - `gfxinfo` — jank %, frame-time percentiles (p50/p90/p95/p99) via `dumpsys gfxinfo`.
  - `monkey` — deterministic (seeded) stress runs that capture **crashes + logcat** as first-class results.
- **Historical store** — pure-Go SQLite (no CGO), so the binary stays a single file.
- **Regression diffs** — `adbench diff <baseline> <candidate>` flags any metric past a threshold and lists new crashes.
- **Outputs** — terminal table, JSON (for CI), and a self-contained HTML report.
- **Robust by design** — context timeouts, bounded retries, disconnect quarantine.

## Install

```sh
go install github.com/cd4li/adbench/cmd/adbench@latest
```

or build from source:

```sh
git clone https://github.com/cd4li/adbench
cd adbench
go build -o bin/adbench ./cmd/adbench
```

Requires the `adb` binary on `PATH`.

## Quick start

```sh
# 1. See what's attached (parsed from `adb devices -l`, enriched with build id)
adbench devices

# 2. Run a suite across every attached device
adbench run --suite examples/nightly.yaml --db results.db --html report.html

# 3. Compare two builds
adbench diff v2.0.1 v2.0.2 --db results.db --threshold 15
```

```console
$ adbench devices
SERIAL            STATE   PRODUCT  MODEL  TID  BUILD_ID  ANDROID
10.32.1.168:5555  device  TSAI     T7     3    v2.0.2    15
10.32.2.199:5555  device  TSAI     T7     2    v2.0.2    15
```

## Suite format

A suite is a list of typed tests plus defaults. Any test can override the defaults.

```yaml
suite: nightly-regression
defaults:
  iterations: 5
  timeout: 120s
  retries: 2
tests:
  - type: applaunch                 # cold-start latency
    name: settings-cold-launch
    package: com.android.settings
    cold: true
    iterations: 5

  - type: resource                  # CPU / mem / thermal / battery sampling
    package: com.android.settings
    duration: 15s
    interval: 1s

  - type: gfxinfo                   # jank & frame-time percentiles
    package: com.android.settings
    workload:
      type: monkey
      events: 300
      seed: 42

  - type: monkey                    # seeded stress → crash capture
    packages: [com.android.settings]
    events: 800
    throttle: 20ms
    seed: 42
    capture_logcat: true
    timeout: 180s

devices:
  filter: all                       # or: only: ["10.32.1.168:5555"]
```

Unknown keys and unknown test types are rejected at load time, so typos fail fast.

### Long-running crash soak

To find crashes over a sustained period, give `monkey` a `duration` instead of a fixed
`events` count. It runs monkey in batches until the wall-clock target elapses, accumulating
every crash across the whole window; `ignore_crashes` keeps each batch going past a crash
instead of aborting at the first one. The per-test `timeout` is auto-extended past the
`duration`, so a 10-minute soak won't be cancelled by a forgotten timeout. See
[`examples/soak.yaml`](examples/soak.yaml).

```yaml
- type: monkey
  name: 10min-soak
  packages: [com.example.app]
  duration: 10m            # run for ten minutes, not a fixed event count
  throttle: 50ms
  seed: 42
  ignore_crashes: true     # collect every crash, don't stop at the first
  capture_logcat: true
```

### Safety on wireless devices

`monkey` is a UI fuzzer — it taps randomly. If it reaches the connectivity settings it can
toggle **Wi-Fi or airplane mode**, and on a device attached over **wireless adb** that
instantly severs the debug link. adbench defends against this:

- **Guard (default):** monkey-driven tests (`monkey`, or `gfxinfo` with a monkey workload)
  targeting connectivity packages (`com.android.settings`, `com.android.systemui`,
  `com.android.phone`, …) are **skipped on wireless devices** with a clear reason. Point
  monkey at *your* app, or pass `--allow-connectivity-risk` / `allow_connectivity_risk: true`
  to override.
- **Radio hardening (default, wireless):** before a run, Wi-Fi is removed from
  `airplane_mode_radios` and restored afterward, so an airplane-mode toggle (e.g. via the
  quick-settings shade) cannot drop Wi-Fi.
- **USB is safest.** A USB-attached device is immune to Wi-Fi/airplane toggles — prefer it
  for stress/soak runs. There is a small residual risk on wireless from a *direct* Wi-Fi
  toggle that no software guard can fully eliminate.

If a wireless device does drop mid-run, the watchdog quarantines it (partial run preserved)
and the other devices continue. Recover a dropped device by turning airplane mode off / Wi-Fi
on at the device, then `adb disconnect <serial> && adb connect <serial>`.

### Test types &amp; the numbers they produce

| Type        | Mechanism                                        | Metrics |
|-------------|--------------------------------------------------|---------|
| `applaunch` | `am start -W -S` per package, N cold iterations  | `*_total_ms`, `*_wait_ms` (min/mean/p50/p90/p95/p99/max) |
| `resource`  | interval sampling while the app runs             | `cpu_pct`, `mem_pss_mb`, `soc_temp_c`, `batt_temp_c`, `batt_level_pct` (mean/max/p90) + raw time series |
| `gfxinfo`   | `dumpsys gfxinfo` reset → workload → framestats  | `gfx_total_frames`, `gfx_janky_frames`, `gfx_jank_pct`, `gfx_frame_p{50,90,95,99}_ms` |
| `monkey`    | seeded `monkey` stress (fixed `events` or a `duration` soak), parse crashes + logcat | `monkey_events_injected`, `monkey_crashes`, `monkey_duration_s`, plus stored `crashes` (package, kind, seed, stacktrace, logcat) |
| `shell`     | timed raw `adb shell` command (smoke test)       | `shell_ms` |

## Commands

| Command | Purpose |
|---------|---------|
| `adbench devices [--json] [--enrich=false]` | List attached devices, indexed by transport id. |
| `adbench run --suite S [--db D] [--build ID] [--concurrency N] [--json] [--html F] [--allow-connectivity-risk]` | Run a suite across matching devices. |
| `adbench report [--build ID] [--json] [--html F]` | Render stored results for a build (defaults to latest). |
| `adbench diff <baseline> <candidate> [--threshold PCT] [--json]` | Flag regressions and new crashes between two builds. |

Build identity defaults to each device's `ro.build.id`; override with `--build`.

## How it works

```
cmd/adbench/          cobra CLI: devices · run · report · diff · version
internal/adb/         exec wrapper (timeout+retry), `adb devices -l` parser, enrichment
internal/device/      device model (identity keyed on serial, not transport id)
internal/config/      YAML suite loader + validation
internal/testcase/    TestCase interface + applaunch/resource/gfxinfo/monkey/shell
internal/metrics/     sample/metric/crash model, percentile summaries
internal/runner/      concurrent fan-out, worker pool, watchdog, quarantine, retry
internal/store/       pure-Go SQLite schema, writers, and report/diff queries
internal/report/      table · json · html renderers + regression diff engine
```

**Identity.** A device's `transport_id` can change on reconnect, so persistent records are
keyed on the device **serial** (stable for both USB and wireless devices); the transport id
is re-resolved fresh before every test.

**Robustness.** The runner re-polls `adb devices` between tests (the watchdog). A device
that is gone or not `device`-ready is quarantined — its run is marked partial and the other
devices carry on. Every `adb` invocation has a context deadline and bounded retry/backoff;
the long-running `monkey`/`resource` tests set their own per-test timeout from the suite.

## Development

```sh
go build ./...
go test ./...
go vet ./...
```

## License

MIT
