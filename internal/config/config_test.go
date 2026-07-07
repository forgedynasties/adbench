package config

import (
	"path/filepath"
	"testing"
)

func TestLoadValidSuite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.yaml")
	writeFile(t, path, `
suite: unit
defaults:
  iterations: 5
  timeout: 90s
tests:
  - type: applaunch
    package: com.example.app
  - type: monkey
    packages: [com.example.app]
    events: 1000
    seed: 42
`)
	s, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Name != "unit" || len(s.Tests) != 2 {
		t.Fatalf("unexpected suite: %+v", s)
	}
	// Defaults propagate to tests that don't override them.
	if s.Tests[0].Iterations != 5 {
		t.Errorf("iterations = %d, want 5 (from defaults)", s.Tests[0].Iterations)
	}
	if s.Tests[0].Timeout.D().Seconds() != 90 {
		t.Errorf("timeout = %v, want 90s", s.Tests[0].Timeout.D())
	}
}

func TestValidateRejectsUnknownType(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.yaml")
	writeFile(t, path, "suite: x\ntests:\n  - type: bogus\n")
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for unknown test type")
	}
}

func TestValidateRejectsMissingPackage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.yaml")
	writeFile(t, path, "suite: x\ntests:\n  - type: applaunch\n")
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for applaunch without a package")
	}
}

func TestTargetPackages(t *testing.T) {
	ts := TestSpec{Packages: []string{"a", "b"}}
	if got := ts.TargetPackages(); len(got) != 2 {
		t.Errorf("TargetPackages = %v, want [a b]", got)
	}
	ts = TestSpec{Package: "solo"}
	if got := ts.TargetPackages(); len(got) != 1 || got[0] != "solo" {
		t.Errorf("TargetPackages = %v, want [solo]", got)
	}
}
