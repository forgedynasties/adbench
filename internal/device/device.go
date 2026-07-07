// Package device defines the model for an ADB-attached device and its state.
package device

import (
	"fmt"
	"strings"
)

// State is the adb connection state reported by `adb devices`.
type State string

const (
	StateDevice       State = "device"       // ready
	StateOffline      State = "offline"      // connected but not responding
	StateUnauthorized State = "unauthorized" // awaiting RSA auth on device
	StateNoPerm       State = "no permissions"
	StateBootloader   State = "bootloader"
	StateRecovery     State = "recovery"
	StateUnknown      State = "unknown"
)

// Ready reports whether the device can accept shell/test commands.
func (s State) Ready() bool { return s == StateDevice }

// Device is a discovered adb endpoint. It applies to any device adb reports
// with a transport id — USB, wireless, or emulator.
//
// Serial is the stable identity we key persistent records on: a hardware serial
// for USB devices ("0123456789ABCDEF"), "host:port" for wireless devices
// ("10.32.1.168:5555"), or "emulator-NNNN". TransportID is volatile across
// reconnects and is resolved fresh on every discovery poll — never persist it.
type Device struct {
	Serial      string `json:"serial"`
	State       State  `json:"state"`
	Product     string `json:"product,omitempty"`
	Model       string `json:"model,omitempty"`
	Device      string `json:"device,omitempty"`
	TransportID int    `json:"transport_id"`

	// Enriched lazily via getprop; empty until populated.
	BuildID        string `json:"build_id,omitempty"`         // ro.build.id
	AndroidVersion string `json:"android_version,omitempty"` // ro.build.version.release
}

// String renders a compact one-line identity.
func (d Device) String() string {
	return fmt.Sprintf("%s (%s/%s t%d)", d.Serial, d.Product, d.Model, d.TransportID)
}

// Wireless reports whether the device is attached over TCP/IP (`adb connect`),
// as opposed to USB or an emulator. This matters for safety: on a wireless
// device, anything that toggles Wi-Fi or airplane mode (e.g. a monkey run that
// reaches the connectivity settings) instantly severs the debug link.
//
// Wireless serials are "host:port" (contain a colon); USB serials are bare
// hardware serials and emulator serials look like "emulator-NNNN".
func (d Device) Wireless() bool {
	return strings.Contains(d.Serial, ":") && !strings.HasPrefix(d.Serial, "emulator-")
}
