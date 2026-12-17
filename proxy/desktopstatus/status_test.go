package desktopstatus

import "testing"

func TestDesktopApps(t *testing.T) {
	for _, tc := range []struct {
		output     string
		codex, dsh int
	}{
		{"", -1, -1},
		{"unavailable", -1, -1},
		{`    bundleID="com.openai.codex.helper"
      bundleID="com.deepseek.dsh.helper"`, 0, 0},
		{`   bundleID="com.openai.codex"`, 1, 0},
		{`   bundleID="com.deepseek.dsh"`, 0, 1},
		{`   bundleID="com.openai.codex"
         bundleID="com.deepseek.dsh"`, 1, 1},
	} {
		if c, d := Apps(tc.output); c != tc.codex || d != tc.dsh {
			t.Fatalf("got %d,%d for %q", c, d, tc.output)
		}
	}
}
