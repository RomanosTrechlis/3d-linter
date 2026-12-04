package diff

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// Added to kill mutants that survived `gremlins unleash` (issue #8). The
// git-backed cases for Changed live in cli/e2e (mutation_test.go there).

// The hunk header's count bounds how many "+" lines are marked, even when the
// body carries more of them than git would print.
func TestParseUnifiedCountBoundsBody(t *testing.T) {
	in := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -0,0 +1 @@\n+a\n+b\n"
	set := parseUnified(strings.NewReader(in))
	if !set["a.go"][1] || set["a.go"][2] {
		t.Errorf("want only a.go:1 marked, got %v", set["a.go"])
	}
}

// The overflow guard rejects start+count past MaxInt, not the largest count
// that still fits.
func TestParseUnifiedLargestCountAccepted(t *testing.T) {
	count := strconv.Itoa(math.MaxInt - 1)
	in := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -0,0 +1," + count + " @@\n+a\n"
	if set := parseUnified(strings.NewReader(in)); !set["a.go"][1] {
		t.Errorf("count %s from line 1 does not overflow and must be accepted: %v", count, set)
	}
}
