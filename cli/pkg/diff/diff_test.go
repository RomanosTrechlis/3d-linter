package diff

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sample = `diff --git a/foo.go b/foo.go
index 0000000..1111111 100644
--- a/foo.go
+++ b/foo.go
@@ -10,2 +12,3 @@ func x()
+a
+b
+c
@@ -20 +25 @@
+d
diff --git a/gone.go b/gone.go
--- a/gone.go
+++ /dev/null
@@ -1,3 +0,0 @@
-x
diff --git "a/sp ace.go" "b/sp ace.go"
--- "a/sp ace.go"
+++ "b/sp ace.go"
@@ -0,0 +1 @@
+y
`

// git does NOT quote a path that merely contains a space; it appends a TAB to
// the ---/+++ header instead. This is the shape real `git diff` emits.
const tabHeader = "diff --git a/tab space.go b/tab space.go\n--- a/tab space.go\t\n+++ b/tab space.go\t\n@@ -0,0 +1 @@\n+z\n"

// An added line whose text starts with "++ " prints as "+++ …": content, not a
// new file header. Misreading it used to hide the rest of the file's changes.
const plusPlusLine = "diff --git a/pp.txt b/pp.txt\n--- a/pp.txt\n+++ b/pp.txt\n@@ -2 +2 @@\n-b\n+++ b/x\n@@ -5,0 +6 @@\n+the user\n"

func TestParseUnified(t *testing.T) {
	set := parseUnified(strings.NewReader(sample + tabHeader + plusPlusLine))
	if !set["pp.txt"][2] || !set["pp.txt"][6] || set["x"] != nil {
		t.Errorf(`an added "++ " line was read as a file header: %v`, set)
	}
	for _, ln := range []int{12, 13, 14, 25} {
		if !set["foo.go"][ln] {
			t.Errorf("foo.go line %d missing: %v", ln, set["foo.go"])
		}
	}
	if set["foo.go"][11] || set["foo.go"][15] {
		t.Error("line range leaked outside hunks")
	}
	if len(set["gone.go"]) != 0 {
		t.Error("deleted files must contribute no lines")
	}
	if !set["sp ace.go"][1] {
		t.Errorf("quoted path not unescaped: %v", set)
	}
	if !set["tab space.go"][1] {
		t.Errorf("trailing-tab header (git's format for spaced paths) not handled: %v", set)
	}
}

// TestChangedWithRealGit runs the actual git binary — the format assumptions
// in parseUnified are only as good as what git really prints.
func TestChangedWithRealGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	g := func(args ...string) {
		t.Helper()
		full := append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "core.autocrlf=false"}, args...)
		if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g("init", "-q")
	write("has space.go", "a\n")
	write("plain.go", "a\n")
	write("sub/s.go", "a\n")
	g("add", "-A")
	g("commit", "-qm", "base")

	write("has space.go", "a\nb\n") // modified tracked file, spaced path
	write("plain.go", "a\nb\n")     // modified tracked file, plain path
	write("new file.go", "x\ny\n")  // untracked, spaced path
	write("sub/s.go", "a\nb\n")     // modified, in a subfolder

	got, err := Changed(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for file, lines := range map[string][]int{"has space.go": {2}, "plain.go": {2}, "new file.go": {1, 2}, "sub/s.go": {2}} {
		for _, ln := range lines {
			if !got[file][ln] {
				t.Errorf("%s line %d not reported changed: %v", file, ln, got)
			}
		}
	}
	if got["has space.go"][1] || got["plain.go"][1] {
		t.Errorf("unchanged line 1 leaked into the change set: %v", got)
	}
	if got["new file.go"][3] {
		t.Errorf("untracked 2-line file reports a phantom line 3: %v", got["new file.go"])
	}

	// Scanning a subfolder: paths must be relative to it, like the scanner's,
	// or diff-only mode silently matches nothing.
	sub, err := Changed(filepath.Join(dir, "sub"), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(sub) != 1 || !sub["s.go"][2] {
		t.Errorf("subfolder root: want {s.go: 2}, got %v", sub)
	}

	// The user's git config must not change what gets parsed.
	t.Setenv("GIT_CONFIG_COUNT", "3")
	t.Setenv("GIT_CONFIG_KEY_0", "diff.external")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	t.Setenv("GIT_CONFIG_KEY_1", "diff.mnemonicPrefix")
	t.Setenv("GIT_CONFIG_VALUE_1", "true")
	t.Setenv("GIT_CONFIG_KEY_2", "diff.noprefix")
	t.Setenv("GIT_CONFIG_VALUE_2", "true")
	cfg, err := Changed(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg, got) {
		t.Errorf("git config changed the result:\n got %v\nwant %v", cfg, got)
	}
}

func TestChangedBadBase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := Changed(dir, "no-such-ref"); err == nil {
		t.Error("an unresolvable base must be an error (fail closed), not an empty change set")
	}
}
