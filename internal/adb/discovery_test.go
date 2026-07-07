package adb

import (
	"testing"

	"github.com/cd4li/adbench/internal/device"
)

func TestParseDevices(t *testing.T) {
	const out = `List of devices attached
10.32.1.168:5555       device product:TSAI model:T7 device:T7 transport_id:3
10.32.2.199:5555       device product:TSAI model:T7 device:T7 transport_id:2
emulator-5554          offline transport_id:5
0123456789ABCDEF       unauthorized transport_id:7
badpermdev             no permissions (user in plugdev group); see [http://...] transport_id:9
`

	got := parseDevices(out)
	if len(got) != 5 {
		t.Fatalf("expected 5 devices, got %d: %+v", len(got), got)
	}

	want := []device.Device{
		{Serial: "10.32.1.168:5555", State: device.StateDevice, Product: "TSAI", Model: "T7", Device: "T7", TransportID: 3},
		{Serial: "10.32.2.199:5555", State: device.StateDevice, Product: "TSAI", Model: "T7", Device: "T7", TransportID: 2},
		{Serial: "emulator-5554", State: device.StateOffline, TransportID: 5},
		{Serial: "0123456789ABCDEF", State: device.StateUnauthorized, TransportID: 7},
		{Serial: "badpermdev", State: device.StateNoPerm, TransportID: 9},
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("device[%d]:\n got %+v\nwant %+v", i, got[i], w)
		}
	}
}

func TestParseDevicesEmpty(t *testing.T) {
	if got := parseDevices("List of devices attached\n"); len(got) != 0 {
		t.Fatalf("expected 0 devices, got %d", len(got))
	}
}
