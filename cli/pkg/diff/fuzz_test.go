package diff

import (
	"strings"
	"testing"
)

// Long runs stay local: go test ./pkg/diff -run '^$' -fuzz FuzzParseUnified -fuzztime 60s
func FuzzParseUnified(f *testing.F) {
	for _, s := range []string{sample, tabHeader, plusPlusLine,
		// Not git output, but must neither record line 0 nor loop on the
		// header's count, nor overflow past it.
		"diff --git a/z b/z\n+++ b/z\n@@ -0,0 +0,1 @@\n+x\n",
		"diff --git a/z b/z\n+++ b/z\n@@ -1 +1,2000000000 @@\n+x\n",
		"diff --git a/z b/z\n+++ b/z\n@@ -1 +9223372036854775807,2 @@\n+x\n+y\n",
		"diff --git a/z b/z\n+++ b/z\n@@ -1 +99999999999999999999 @@\n+x\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		// Each marked line needs a "+" body line: the header's count alone
		// must never mark anything.
		plus, marked := strings.Count("\n"+s, "\n+"), 0
		for file, lines := range parseUnified(strings.NewReader(s)) {
			marked += len(lines)
			if marked > plus {
				t.Fatalf("%d lines marked from %d \"+\" lines", marked, plus)
			}
			for ln := range lines {
				if ln < 1 {
					t.Fatalf("%q: line %d, want >= 1", file, ln)
				}
			}
		}
	})
}

func TestHunkCountBeyondBody(t *testing.T) {
	set := parseUnified(strings.NewReader("diff --git a/z b/z\n+++ b/z\n@@ -1 +1,5 @@\n+x\n"))
	if len(set["z"]) != 1 || !set["z"][1] {
		t.Errorf("want only line 1 (one \"+\" line under a count of 5), got %v", set["z"])
	}
}
