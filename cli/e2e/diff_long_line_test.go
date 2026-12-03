package e2e

import (
	"os/exec"
	"strings"
	"testing"
)

// Issue #1: a changed line over 1 MiB (a committed minified bundle) made
// diff-only mode skip every file after it and pass with "No findings".
func TestDiffAfterLongLine(t *testing.T) {
	if exec.Command("git", "--version").Run() != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{".glossary.yml": glossary, "a.min.js": "x\n", "z.go": "// ok\n"})
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "base")
	writeTree(t, root, map[string]string{"a.min.js": strings.Repeat("x", 1100*1024) + "\n", "z.go": "// ok\n// the user\n"})
	out, errOut, code := run(t, root, nil, "check", "--diff", "HEAD")
	if code != 1 || !strings.Contains(out, "z.go:2:") {
		t.Errorf("exit %d, want 1 with a z.go:2 finding\n--- stdout ---\n%s--- stderr ---\n%s", code, out, errOut)
	}
}
