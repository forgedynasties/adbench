// Package device defines the model for an ADB-attached device and its state.
package device

import "fmt"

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

// Device is a discovered adb endpoint.
//
// Serial is the stable identity we key persistent records on (for wireless
// devices it is "host:port", e.g. "10.32.1.168:5555"). TransportID is volatile
// across reconnects and is resolved fresh on every discovery poll — never
// persist it.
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
