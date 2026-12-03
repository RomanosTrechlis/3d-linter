package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Paths the coverage report (E2E_COVER_DIR) showed TestCLI never reached.
func TestCLIPaths(t *testing.T) {
	hasGit := exec.Command("git", "--version").Run() == nil
	dirty := map[string]string{".glossary.yml": glossary, "a.go": "// the user\n"}
	cases := []struct {
		name   string
		files  map[string]string // the tree; with change or remove set, the committed git base
		change map[string]string // written after the base commit (needs git)
		remove []string          // deleted after the base commit (needs git)
		posix  bool              // file names Windows rejects
		args   []string
		code   int
		out    []string // stdout must contain each
		notOut []string // stdout must not contain any
		errOut []string // stderr must contain each
	}{
		// Glossary features.
		{name: "glossary scope excludes a folder", files: map[string]string{
			".glossary.yml": "scope:\n  exclude: [\"gen/**\"]\n" + glossary,
			"gen/a.go":      "// user\n", "b.go": "// user\n"},
			args: []string{"check"}, code: 1, out: []string{"b.go:1:4:", "1 finding(s)"}, notOut: []string{"gen/a.go"}},
		{name: "glossary scope include limits the scan", files: map[string]string{
			".glossary.yml": "scope:\n  include: [\"src/**\"]\n" + glossary,
			"src/a.go":      "// user\n", "b.go": "// user\n"},
			args: []string{"check"}, code: 1, out: []string{"src/a.go:1:4:", "1 finding(s)"}, notOut: []string{"b.go"}},
		{name: "term scope excludes a folder", files: map[string]string{
			".glossary.yml": glossary + "    scope:\n      exclude: [\"auth/**\"]\n",
			"auth/a.go":     "// user\n", "b.go": "// user\n"},
			args: []string{"check"}, code: 1, out: []string{"b.go:1:4:", "1 finding(s)"}, notOut: []string{"auth/a.go"}},
		{name: "canonical use term is not flagged", files: map[string]string{
			".glossary.yml": "terms:\n  - use: vice mark\n    avoid: [mark]\n",
			"a.go":          "var viceMark = 1 // the vice mark\n// a mark\n"},
			args: []string{"check"}, code: 1, out: []string{"a.go:2:6:", "1 finding(s)"}},
		{name: "plural -ies form matches", files: map[string]string{
			".glossary.yml": "terms:\n  - use: record\n    avoid: [entry]\n", "a.go": "// entries\n"},
			args: []string{"check"}, code: 1, out: []string{`"entries"`}},
		{name: "suppression naming the plural covers the singular", files: map[string]string{".glossary.yml": glossary,
			"a.go": "x := user // 3dl:allow users -- legacy API field\n"},
			args: []string{"check"}, out: []string{"No findings. (1 suppressed)"}},
		{name: "summary counts suppressed", files: map[string]string{".glossary.yml": glossary,
			"a.go": "x := user // 3dl:allow user -- legacy API field\n// user\n"},
			args: []string{"check"}, code: 1, out: []string{"1 finding(s), 1 suppressed"}},
		{name: "sarif carries suppressions", files: map[string]string{".glossary.yml": glossary,
			"a.go": "x := user // 3dl:allow user -- legacy API field\n"},
			args: []string{"check", "--format", "sarif"}, out: []string{`"kind": "inSource"`, `"justification": "legacy API field"`}},
		{name: "json on a clean tree has empty arrays", files: map[string]string{".glossary.yml": glossary, "a.go": "// ok\n"},
			args: []string{"check", "--format", "json"}, out: []string{`"findings": [],`, `"suppressed": []`}},

		// Scanner heuristics.
		{name: "apostrophe does not open a string", files: map[string]string{".glossary.yml": glossary,
			"a.go": "// don't call the user\n"}, args: []string{"check"}, code: 1, out: []string{"a.go:1:19:"}},
		{name: "escaped quote stays inside the string", files: map[string]string{".glossary.yml": glossary,
			"a.go": "x := \"a\\\" user\"\n"}, args: []string{"check"}, out: []string{"No findings."}},
		{name: "binary files are skipped", files: map[string]string{".glossary.yml": glossary,
			"a.dat": "user\x00\n"}, args: []string{"check"}, out: []string{"No findings."}},

		// Errors exit 2 with a message on stderr.
		{name: "missing path", files: dirty, args: []string{"check", "nope"}, code: 2, errOut: []string{"nope"}},
		{name: "missing --glossary file", files: dirty, args: []string{"check", "--glossary", "nope.yml"},
			code: 2, errOut: []string{"nope.yml"}},
		{name: "term without use", files: map[string]string{".glossary.yml": "terms:\n  - avoid: [user]\n"},
			args: []string{"check"}, code: 2, errOut: []string{"terms[0] is missing `use`"}},
		{name: "audit with an unknown format", files: dirty, args: []string{"audit", "--format", "xml"},
			code: 2, errOut: []string{`unknown format "xml"`}},
		{name: "init over a file", files: map[string]string{"x": ""}, args: []string{"init", "x"},
			code: 2, errOut: []string{"x"}},

		// Diff-only mode against real git.
		{name: "diff ignores deleted lines", files: map[string]string{".glossary.yml": glossary, "a.go": "// user\n// gone\n"},
			change: map[string]string{"a.go": "// user\n"}, args: []string{"check", "--diff", "HEAD"}, out: []string{"No findings."}},
		{name: "diff with a deleted file", files: map[string]string{".glossary.yml": glossary, "gone.go": "// user\n", "a.go": "// ok\n"},
			change: map[string]string{"a.go": "// ok\n// user\n"}, remove: []string{"gone.go"},
			args: []string{"check", "--diff", "HEAD"}, code: 1, out: []string{"a.go:2:", "1 finding(s)"}},
		{name: "diff on a quoted path", posix: true, files: map[string]string{".glossary.yml": glossary, `q"a.go`: "// ok\n"},
			change: map[string]string{`q"a.go`: "// ok\n// user\n"}, args: []string{"check", "--diff", "HEAD"},
			code: 1, out: []string{`q"a.go:2:`}},
		{name: "diff counts the last line of an untracked file without a newline", files: map[string]string{".glossary.yml": glossary},
			change: map[string]string{"new.go": "// ok\n// user"}, args: []string{"check", "--diff", "HEAD"},
			code: 1, out: []string{"new.go:2:"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.posix && runtime.GOOS == "windows" {
				t.Skip("file name not allowed on Windows")
			}
			root := t.TempDir()
			writeTree(t, root, c.files)
			if c.change != nil || c.remove != nil {
				if !hasGit {
					t.Skip("git not installed")
				}
				git(t, root, "init", "-q")
				git(t, root, "add", "-A")
				git(t, root, "commit", "-qm", "base")
				writeTree(t, root, c.change)
				for _, p := range c.remove {
					if err := os.Remove(filepath.Join(root, p)); err != nil {
						t.Fatal(err)
					}
				}
			}
			out, errOut, code := run(t, root, nil, c.args...)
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
			for _, s := range c.errOut {
				if !strings.Contains(errOut, s) {
					t.Errorf("stderr lacks %q", s)
				}
			}
			if t.Failed() {
				t.Logf("3dl %s\n--- stdout ---\n%s--- stderr ---\n%s", strings.Join(c.args, " "), out, errOut)
			}
		})
	}
}
