package config

import (
	"errors"
	"fmt"
	"time"
)

// KnownTypes is the set of test types the runner can build. Kept here so
// validation and the collector registry stay in sync.
var KnownTypes = map[string]bool{
	"shell":     true,
	"applaunch": true,
	"resource":  true,
	"gfxinfo":   true,
	"monkey":    true,
}

// applyDefaults fills unset per-test fields from the suite defaults and applies
// baseline defaults for the suite itself.
func (s *Suite) applyDefaults() {
	if s.Defaults.Iterations == 0 {
		s.Defaults.Iterations = 1
	}
	if s.Defaults.Timeout == 0 {
		s.Defaults.Timeout = Duration(2 * time.Minute)
	}
	if s.Devices.Filter == "" {
		s.Devices.Filter = "all"
	}
	for i := range s.Tests {
		t := &s.Tests[i]
		if t.Iterations == 0 {
			t.Iterations = s.Defaults.Iterations
		}
		if t.Timeout == 0 {
			t.Timeout = s.Defaults.Timeout
		}
		if t.Retries == 0 {
			t.Retries = s.Defaults.Retries
		}
		// A duration-bounded test (resource sampling, monkey soak) must be given
		// a timeout longer than the work itself, or the runner would cancel it
		// mid-run. Auto-extend to duration + a 1-minute grace so a long soak does
		// not silently fail on a forgotten timeout.
		if t.Duration > 0 && t.Timeout <= t.Duration {
			t.Timeout = Duration(t.Duration.D() + time.Minute)
		}
	}
}

// Validate checks the suite for structural errors.
func (s *Suite) Validate() error {
	if s.Name == "" {
		return errors.New("suite name is required")
	}
	if len(s.Tests) == 0 {
		return errors.New("suite has no tests")
	}
	var errs []error
	for i, t := range s.Tests {
		if err := t.validate(); err != nil {
			errs = append(errs, fmt.Errorf("tests[%d] (%s): %w", i, t.Label(), err))
		}
	}
	return errors.Join(errs...)
}

func (t TestSpec) validate() error {
	if t.Type == "" {
		return errors.New("type is required")
	}
	if !KnownTypes[t.Type] {
		return fmt.Errorf("unknown test type %q", t.Type)
	}
	switch t.Type {
	case "shell":
		if t.Command == "" {
			return errors.New("shell test requires 'command'")
		}
	case "applaunch", "monkey":
		if len(t.Packages) == 0 && t.Package == "" {
			return errors.New("requires 'package' or 'packages'")
		}
	case "resource", "gfxinfo":
		if t.Package == "" {
			return errors.New("requires 'package'")
		}
	}
	if t.Iterations < 1 {
		return fmt.Errorf("iterations must be >= 1, got %d", t.Iterations)
	}
	return nil
}

// TargetPackages returns the packages a test targets, normalizing the
// Package/Packages fields into one slice.
func (t TestSpec) TargetPackages() []string {
	if len(t.Packages) > 0 {
		return t.Packages
	}
	if t.Package != "" {
		return []string{t.Package}
	}
	return nil
}
