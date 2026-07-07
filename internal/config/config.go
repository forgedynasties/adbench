// Package config loads and validates YAML test suites.
package config

import (
	"bytes"
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration is a time.Duration that (un)marshals as a Go duration string
// ("120s", "1m30s") in YAML/JSON.
type Duration time.Duration

func (d Duration) D() time.Duration { return time.Duration(d) }

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	var s string
	if err := node.Decode(&s); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	*d = Duration(parsed)
	return nil
}

func (d Duration) MarshalYAML() (any, error)      { return time.Duration(d).String(), nil }
func (d Duration) MarshalJSON() ([]byte, error)   { return []byte(`"` + time.Duration(d).String() + `"`), nil }

// Suite is a full test suite definition.
type Suite struct {
	Name     string       `yaml:"suite"`
	Defaults Defaults     `yaml:"defaults"`
	Tests    []TestSpec   `yaml:"tests"`
	Devices  DeviceFilter `yaml:"devices"`

	// AllowConnectivityRisk opts out of the safety guard that blocks
	// monkey-driven tests against connectivity settings on wireless devices.
	// Only set this for USB-attached fleets or when you accept that a run may
	// sever a wireless adb link. Overridable via --allow-connectivity-risk.
	AllowConnectivityRisk bool `yaml:"allow_connectivity_risk"`
}

// Defaults apply to every test unless overridden on the test itself.
type Defaults struct {
	Iterations int      `yaml:"iterations"`
	Timeout    Duration `yaml:"timeout"`
	Retries    int      `yaml:"retries"`
}

// DeviceFilter selects which discovered devices a suite targets.
type DeviceFilter struct {
	// Filter is "all" (default) or empty. When Only is non-empty, only those
	// serials/transport-ids are targeted.
	Filter string   `yaml:"filter"`
	Only   []string `yaml:"only"` // serials or "t<transport_id>"
}

// TestSpec is a single test entry. It is a superset of fields across all test
// types; each collector reads only the fields it needs. Unknown types fail
// validation.
type TestSpec struct {
	Type string `yaml:"type"`
	Name string `yaml:"name"` // optional label; defaults to Type

	// Common package selectors (a test uses Package or Packages per its type).
	Package  string   `yaml:"package"`
	Packages []string `yaml:"packages"`

	// Overrides of Defaults.
	Iterations int      `yaml:"iterations"`
	Timeout    Duration `yaml:"timeout"`
	Retries    int      `yaml:"retries"`

	// applaunch
	Cold bool `yaml:"cold"`

	// resource sampling window; also a soak target for monkey (run until the
	// duration elapses instead of a fixed event count).
	Duration Duration `yaml:"duration"`
	Interval Duration `yaml:"interval"`

	// monkey / gfxinfo workload
	Events        int      `yaml:"events"`
	Throttle      Duration `yaml:"throttle"`
	Seed          int      `yaml:"seed"`
	CaptureLogcat bool     `yaml:"capture_logcat"`
	// IgnoreCrashes keeps monkey running after a crash/ANR (soak mode) instead
	// of aborting at the first one, so a long run collects every crash.
	IgnoreCrashes bool `yaml:"ignore_crashes"`

	// gfxinfo drives an optional workload before reading framestats.
	Workload *Workload `yaml:"workload"`

	// shell (smoke test): raw command executed in `adb shell`.
	Command string `yaml:"command"`
}

// Workload describes activity to generate before/while measuring.
type Workload struct {
	Type   string   `yaml:"type"` // "monkey"
	Events int      `yaml:"events"`
	Seed   int      `yaml:"seed"`
	Throttle Duration `yaml:"throttle"`
}

// Label returns the test's display name.
func (t TestSpec) Label() string {
	if t.Name != "" {
		return t.Name
	}
	return t.Type
}

// Load reads and validates a suite from a YAML file.
func Load(path string) (*Suite, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Suite
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // reject unknown keys — catches typos in suites
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	s.applyDefaults()
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("invalid suite %s: %w", path, err)
	}
	return &s, nil
}
