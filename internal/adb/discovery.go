package adb

import (
	"context"
	"strconv"
	"strings"

	"github.com/cd4li/adbench/internal/device"
)

// knownKeys are the metadata keys adb emits in `adb devices -l` after the
// connection state. Used to distinguish key:value tokens from a multi-word
// state such as "no permissions".
var knownKeys = map[string]bool{
	"product":      true,
	"model":        true,
	"device":       true,
	"transport_id": true,
	"usb":          true,
}

// Devices runs `adb devices -l` and parses the result. Devices are returned in
// the order adb reports them.
func (c *Client) Devices(ctx context.Context) ([]device.Device, error) {
	out, err := c.Run(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	return parseDevices(out), nil
}

// parseDevices parses `adb devices -l` output.
//
// Example line:
//
//	10.32.1.168:5555  device product:TSAI model:T7 device:T7 transport_id:3
//
// The serial (field 0) may itself contain a colon (host:port), so we consume it
// positionally and only treat later "key:value" tokens whose key is known as
// metadata; anything else before them is part of the state string.
func parseDevices(out string) []device.Device {
	var devs []device.Device
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		d := device.Device{Serial: fields[0]}
		var stateParts []string
		for _, tok := range fields[1:] {
			if k, v, ok := splitKV(tok); ok && knownKeys[k] {
				switch k {
				case "product":
					d.Product = v
				case "model":
					d.Model = v
				case "device":
					d.Device = v
				case "transport_id":
					d.TransportID, _ = strconv.Atoi(v)
				}
				continue
			}
			stateParts = append(stateParts, tok)
		}
		d.State = normalizeState(strings.Join(stateParts, " "))
		devs = append(devs, d)
	}
	return devs
}

func splitKV(tok string) (key, value string, ok bool) {
	i := strings.IndexByte(tok, ':')
	if i <= 0 || i == len(tok)-1 {
		return "", "", false
	}
	return tok[:i], tok[i+1:], true
}

func normalizeState(s string) device.State {
	switch st := device.State(s); st {
	case device.StateDevice, device.StateOffline, device.StateUnauthorized,
		device.StateNoPerm, device.StateBootloader, device.StateRecovery:
		return st
	default:
		if strings.HasPrefix(s, "no permissions") {
			return device.StateNoPerm
		}
		if s == "" {
			return device.StateUnknown
		}
		return device.State(s)
	}
}
