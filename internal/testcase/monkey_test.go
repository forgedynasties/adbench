package testcase

import "testing"

const monkeyCrashOutput = `:Monkey: seed=42 count=500
    // Sending event #0
:Sending Trackball ...
// CRASH: com.tsai.launcher (pid 4242)
// Short Msg: java.lang.NullPointerException
// Long Msg: java.lang.NullPointerException: attempt to invoke virtual method
// Build Label: TSAI/T7
//   at com.tsai.launcher.Grid.onBind(Grid.java:88)
//   at android.view.View.draw(View.java:1234)
** Monkey aborted due to error.
Events injected: 137
`

func TestParseCrashes(t *testing.T) {
	mt := &monkeyTest{}
	crashes := mt.parseCrashes(monkeyCrashOutput, 42)
	if len(crashes) != 1 {
		t.Fatalf("expected 1 crash, got %d", len(crashes))
	}
	c := crashes[0]
	if c.Package != "com.tsai.launcher" {
		t.Errorf("package = %q, want com.tsai.launcher", c.Package)
	}
	if c.Kind != "FATAL" {
		t.Errorf("kind = %q, want FATAL", c.Kind)
	}
	if c.Seed != 42 {
		t.Errorf("seed = %d, want 42", c.Seed)
	}
	if !contains(c.Stacktrace, "NullPointerException") || !contains(c.Stacktrace, "Grid.onBind") {
		t.Errorf("stacktrace missing expected content:\n%s", c.Stacktrace)
	}
}

func TestParseANR(t *testing.T) {
	out := "// NOT RESPONDING: com.tsai.player (pid 99)\n// ANR in com.tsai.player\n"
	crashes := (&monkeyTest{}).parseCrashes(out, 7)
	if len(crashes) != 1 || crashes[0].Kind != "ANR" {
		t.Fatalf("expected 1 ANR, got %+v", crashes)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
