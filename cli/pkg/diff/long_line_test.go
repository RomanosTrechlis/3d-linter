package diff

import (
	"strings"
	"testing"
)

// A changed line over 1 MiB (a committed minified bundle) used to stop the
// parse, so every file after it in the diff looked unchanged.
func TestParseUnifiedLongLine(t *testing.T) {
	long := "+" + strings.Repeat("x", 1100*1024) + "\n"
	in := "diff --git a/a.min.js b/a.min.js\n--- a/a.min.js\n+++ b/a.min.js\n@@ -1 +1 @@\n-x\n" + long +
		"diff --git a/z.go b/z.go\n--- a/z.go\n+++ b/z.go\n@@ -1,0 +2 @@\n+// the user\n"
	set := parseUnified(strings.NewReader(in))
	if !set["a.min.js"][1] {
		t.Errorf("a.min.js line 1 missing: %v", set["a.min.js"])
	}
	if !set["z.go"][2] {
		t.Errorf("z.go line 2 missing after a long line: %v", set["z.go"])
	}
}
