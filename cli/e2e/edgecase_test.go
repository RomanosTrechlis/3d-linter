package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
				"a.go": "x := user + client // 3dl:allow user -- field a 3dl:allow client -- field b\n"},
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
