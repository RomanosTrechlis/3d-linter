package diff

import (
	"strings"
	"testing"
)

// Added to kill mutants that survived `gremlins unleash` (issue #8). The
// git-backed cases for Changed live in cli/e2e (mutation_test.go there).

// bufio.Scanner's default 64 KiB token limit would end the scan at a long
// added line (minified JS, generated data) and drop every hunk after it.
func TestParseUnifiedLongLine(t *testing.T) {
	long := "+" + strings.Repeat("x", 200*1024)
	in := "diff --git a/a.js b/a.js\n--- a/a.js\n+++ b/a.js\n@@ -0,0 +1 @@\n" + long + "\n" +
		"diff --git a/b.go b/b.go\n--- a/b.go\n+++ b/b.go\n@@ -1,0 +2,2 @@\n+x\n+y\n"
	set := parseUnified(strings.NewReader(in))
	if !set["a.js"][1] || !set["b.go"][2] || !set["b.go"][3] {
		t.Errorf("hunks after a 200 KiB line were lost: %v", set)
	}
}
