package adb

import (
	"context"
	"sync"

	"github.com/cd4li/adbench/internal/device"
)

// Enrich populates BuildID and AndroidVersion for every ready device,
// concurrently. Devices that are not ready, or that fail a getprop, are left
// with their fields empty rather than failing the whole batch.
func (c *Client) Enrich(ctx context.Context, devs []device.Device) []device.Device {
	var wg sync.WaitGroup
	for i := range devs {
		if !devs[i].State.Ready() {
			continue
		}
		wg.Add(1)
		go func(d *device.Device) {
			defer wg.Done()
			if v, err := c.Getprop(ctx, d.TransportID, "ro.build.id"); err == nil {
				d.BuildID = v
			}
			if v, err := c.Getprop(ctx, d.TransportID, "ro.build.version.release"); err == nil {
				d.AndroidVersion = v
			}
		}(&devs[i])
	}
	wg.Wait()
	return devs
}
