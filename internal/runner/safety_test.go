package runner

import (
	"testing"

	"github.com/cd4li/adbench/internal/config"
	"github.com/cd4li/adbench/internal/device"
)

func TestWirelessDetection(t *testing.T) {
	cases := map[string]bool{
		"10.32.1.168:5555":  true,  // wireless host:port
		"192.168.0.5:5555":  true,  // wireless
		"0123456789ABCDEF":  false, // USB hardware serial
		"emulator-5554":     false, // emulator
	}
	for serial, want := range cases {
		if got := (device.Device{Serial: serial}).Wireless(); got != want {
			t.Errorf("Wireless(%q) = %v, want %v", serial, got, want)
		}
	}
}

func wireless(pkg string, tp string) (device.Device, config.TestSpec) {
	d := device.Device{Serial: "10.32.1.168:5555", State: device.StateDevice, TransportID: 3}
	return d, config.TestSpec{Type: tp, Package: pkg}
}

func TestConnectivityGuardBlocksMonkeyOnSettingsWireless(t *testing.T) {
	d, spec := wireless("com.android.settings", "monkey")
	reason, blocked := connectivityGuard(d, spec, false)
	if !blocked {
		t.Fatal("expected monkey on com.android.settings over wireless to be blocked")
	}
	if reason == "" {
		t.Error("expected a non-empty reason")
	}
}

func TestConnectivityGuardAllowsSafePackage(t *testing.T) {
	d, spec := wireless("com.tsai.launcher", "monkey")
	if _, blocked := connectivityGuard(d, spec, false); blocked {
		t.Error("monkey on a non-connectivity package should be allowed")
	}
}

func TestConnectivityGuardAllowsUSB(t *testing.T) {
	d := device.Device{Serial: "0123456789ABCDEF", State: device.StateDevice}
	spec := config.TestSpec{Type: "monkey", Package: "com.android.settings"}
	if _, blocked := connectivityGuard(d, spec, false); blocked {
		t.Error("USB devices must never be blocked (wifi/airplane can't sever USB adb)")
	}
}

func TestConnectivityGuardOptOut(t *testing.T) {
	d, spec := wireless("com.android.settings", "monkey")
	if _, blocked := connectivityGuard(d, spec, true); blocked {
		t.Error("explicit allow should bypass the guard")
	}
}

func TestConnectivityGuardNonMonkeyAllowed(t *testing.T) {
	d, spec := wireless("com.android.settings", "applaunch")
	if _, blocked := connectivityGuard(d, spec, false); blocked {
		t.Error("non-monkey tests do not fuzz UI and must not be blocked")
	}
}

func TestConnectivityGuardGfxinfoMonkeyWorkload(t *testing.T) {
	d := device.Device{Serial: "10.32.1.168:5555", State: device.StateDevice}
	spec := config.TestSpec{
		Type:     "gfxinfo",
		Package:  "com.android.settings",
		Workload: &config.Workload{Type: "monkey"},
	}
	if _, blocked := connectivityGuard(d, spec, false); !blocked {
		t.Error("gfxinfo with a monkey workload on settings/wireless should be blocked")
	}
}

func TestStripToken(t *testing.T) {
	got := stripToken("cell,bluetooth,wifi,nfc,wimax", "wifi")
	want := "cell,bluetooth,nfc,wimax"
	if got != want {
		t.Errorf("stripToken = %q, want %q", got, want)
	}
}
