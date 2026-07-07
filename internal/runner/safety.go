package runner

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cd4li/adbench/internal/config"
	"github.com/cd4li/adbench/internal/device"
)

// connectivityRiskPackages are system packages whose UI exposes Wi-Fi / airplane
// / mobile-data toggles. Fuzzing them with monkey on a wireless device can flip
// a radio and sever the adb-over-TCP link.
var connectivityRiskPackages = map[string]bool{
	"com.android.settings":              true,
	"com.android.settings.intelligence": true,
	"com.android.systemui":              true,
	"com.android.phone":                 true,
	"com.android.networkstack":          true,
	"com.android.connectivity":          true,
}

// drivesMonkey reports whether a test spec launches the monkey exerciser, either
// directly or as a gfxinfo workload.
func drivesMonkey(spec config.TestSpec) bool {
	switch spec.Type {
	case "monkey":
		return true
	case "gfxinfo":
		return spec.Workload != nil && (spec.Workload.Type == "" || spec.Workload.Type == "monkey")
	}
	return false
}

// riskyTargets returns the connectivity-risk packages a test targets.
func riskyTargets(spec config.TestSpec) []string {
	var out []string
	for _, p := range spec.TargetPackages() {
		if connectivityRiskPackages[p] {
			out = append(out, p)
		}
	}
	return out
}

// connectivityGuard returns a reason (and true) when running spec on d would
// risk severing a wireless adb link — a monkey-driven test that can reach the
// connectivity toggles — unless the risk is explicitly allowed. USB devices and
// non-monkey tests are never blocked.
func connectivityGuard(d device.Device, spec config.TestSpec, allow bool) (string, bool) {
	if allow || !d.Wireless() || !drivesMonkey(spec) {
		return "", false
	}
	risky := riskyTargets(spec)
	if len(risky) == 0 {
		return "", false
	}
	return fmt.Sprintf(
		"monkey on %s can toggle Wi-Fi/airplane mode and sever wireless adb; run this over USB or set allow_connectivity_risk",
		strings.Join(risky, ", "),
	), true
}

// hardenWireless is defense-in-depth for wireless devices: it removes wifi from
// airplane_mode_radios so that if airplane mode is somehow toggled (e.g. via the
// quick-settings shade during any monkey run), Wi-Fi — and thus the debug link —
// stays up. It returns a restore func that puts the original value back. On USB
// devices, or if the setting can't be read/changed, it is a no-op.
func (r *Runner) hardenWireless(ctx context.Context, d device.Device) func() {
	noop := func() {}
	if !d.Wireless() {
		return noop
	}
	orig, err := r.getSetting(ctx, d.TransportID, "airplane_mode_radios")
	if err != nil || orig == "" || orig == "null" || !strings.Contains(orig, "wifi") {
		return noop
	}
	hardened := stripToken(orig, "wifi")
	if err := r.putSetting(ctx, d.TransportID, "airplane_mode_radios", hardened); err != nil {
		return noop
	}
	r.log.Info("wireless safety: excluded wifi from airplane_mode_radios",
		"serial", d.Serial, "was", orig, "now", hardened)
	return func() {
		// Restore with a fresh background context; the run context may already
		// be cancelled by the time this deferred restore runs.
		rctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := r.putSetting(rctx, d.TransportID, "airplane_mode_radios", orig); err != nil {
			r.log.Warn("wireless safety: failed to restore airplane_mode_radios", "serial", d.Serial, "err", err)
		}
	}
}

func (r *Runner) getSetting(ctx context.Context, transportID int, key string) (string, error) {
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := r.client.RunTransport(c, transportID, "shell", "settings", "get", "global", key)
	return strings.TrimSpace(out), err
}

func (r *Runner) putSetting(ctx context.Context, transportID int, key, value string) error {
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := r.client.RunTransport(c, transportID, "shell", "settings", "put", "global", key, value)
	return err
}

// stripToken removes a comma-separated token from a list value.
func stripToken(csv, token string) string {
	parts := strings.Split(csv, ",")
	out := parts[:0]
	for _, p := range parts {
		if strings.TrimSpace(p) != token {
			out = append(out, p)
		}
	}
	return strings.Join(out, ",")
}

// suiteHasMonkey reports whether any test drives monkey, used to warn once per
// wireless device about residual risk.
func suiteHasMonkey(suite *config.Suite) bool {
	for _, t := range suite.Tests {
		if drivesMonkey(t) {
			return true
		}
	}
	return false
}
