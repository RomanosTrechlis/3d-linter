package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/diff"
)

// Edge-case file inputs through the binary (issue #2).
func TestEdgeCaseInputs(t *testing.T) {
	cases := []struct {
		name   string
		files  map[string]string
		out    []string
		notOut []string
		code   int
	}{
		{name: ".glossary.yaml is discovered and not scanned",
			files: map[string]string{".glossary.yaml": glossary, "a.go": "// user\n"},
			code:  1, out: []string{"a.go:1:4:", "1 finding(s)"}, notOut: []string{".glossary.yaml:"}},
		{name: "CRLF line and column",
			files: map[string]string{".glossary.yml": glossary, "a.go": "// ok\r\n  // user\r\n"},
			code:  1, out: []string{"a.go:2:6:"}},
		{name: "two allows on one line suppress both",
			files: map[string]string{".glossary.yml": "terms:\n  - use: practitioner\n    avoid: [user, client]\n",
				"a.go": "var user, client int // 3dl:allow user -- field a 3dl:allow client -- field b\n"},
			out: []string{"No findings. (2 suppressed)"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, c.files)
			out, errOut, code := run(t, root, nil, "check")
			if code != c.code {
				t.Errorf("exit code %d, want %d", code, c.code)
			}
			for _, s := range c.out {
				if !strings.Contains(out, s) {
					t.Errorf("stdout lacks %q", s)
				}
			}
			for _, s := range c.notOut {
				if strings.Contains(out, s) {
					t.Errorf("stdout must not contain %q", s)
				}
			}
			if t.Failed() {
				t.Logf("--- stdout ---\n%s--- stderr ---\n%s", out, errOut)
			}
		})
	}
}

// A symlink out of the repo is not followed: 3dl reports only what the repo holds.
func TestSymlinkOutOfRoot(t *testing.T) {
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"secret.go": "// user\n"})
	root := t.TempDir()
	writeTree(t, root, map[string]string{".glossary.yml": glossary, "a.go": "// ok\n"})
	if err := os.Symlink(filepath.Join(outside, "secret.go"), filepath.Join(root, "link.go")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	if out, errOut, code := run(t, root, nil, "check"); code != 0 {
		t.Errorf("exit %d, want 0\n%s%s", code, out, errOut)
	}
}

// Diff-only mode counts the lines of untracked files; it must read only what
// the scanner reads, never through a symlink (a link to /dev/zero ran 3dl out
// of memory) or a file past the size limit.
func TestDiffSkipsUnreadableUntracked(t *testing.T) {
	if exec.Command("git", "--version").Run() != nil {
		t.Skip("git not installed")
	}
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"o.go": "// user\n"})
	root := t.TempDir()
	git(t, root, "init", "-q")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "base")
	writeTree(t, root, map[string]string{
		"new.go": "// user\n",
		"big.go": "// user\n" + strings.Repeat(" ", 1<<20),
	})
	if err := os.Symlink(filepath.Join(outside, "o.go"), filepath.Join(root, "link.go")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	set, err := diff.Changed(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(set) != 1 || !set["new.go"][1] {
		t.Errorf("changed = %v, want only new.go", set)
	}
}
