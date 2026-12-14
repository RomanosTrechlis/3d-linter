// Package e2e tests the built 3dl binary from the outside, the way a user runs
// it: exit codes, stdout, stderr, flags, working directory and real git.
package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var (
	bin      string // the binary under test, built once in TestMain
	coverDir string // GOCOVERDIR for every run; kept when E2E_COVER_DIR is set
)

func TestMain(m *testing.M) {
	// shortcut: kept out of GitHub Actions for now (as requested); delete this check to run it in CI.
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		fmt.Println("e2e: skipped on GitHub Actions")
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "3dl-e2e")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	bin = filepath.Join(dir, "3dl")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	// A -cover binary run without GOCOVERDIR warns on stderr, so run always sets one.
	coverDir = filepath.Join(dir, "cover")
	if d := os.Getenv("E2E_COVER_DIR"); d != "" {
		if coverDir, err = filepath.Abs(d); err != nil { // abs: run changes the working directory
			fmt.Println(err)
			os.Exit(1)
		}
	}
	if err := os.MkdirAll(coverDir, 0o755); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if out, err := exec.Command("go", "build", "-cover", "-o", bin, "../cmd/3dl").CombinedOutput(); err != nil {
		fmt.Printf("building 3dl: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// writeTree writes files (slash paths → content) under root.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t",
		"-c", "core.autocrlf=false", "-c", "commit.gpgsign=false"}, args...)
	if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// run executes the binary in dir and returns stdout, stderr and the exit code.
func run(t *testing.T, dir string, env []string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GOCOVERDIR="+coverDir), env...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return out.String(), errb.String(), exit.ExitCode()
	case err != nil:
		t.Fatal(err)
	}
	return out.String(), errb.String(), 0
}

const glossary = "terms:\n  - use: practitioner\n    avoid: [user]\n    reason: too generic\n"

// The user's git config must not change what diff-only mode sees.
var hostileGitConfig = []string{
	"GIT_CONFIG_COUNT=3",
	"GIT_CONFIG_KEY_0=diff.external", "GIT_CONFIG_VALUE_0=true",
	"GIT_CONFIG_KEY_1=diff.mnemonicPrefix", "GIT_CONFIG_VALUE_1=true",
	"GIT_CONFIG_KEY_2=diff.noprefix", "GIT_CONFIG_VALUE_2=true",
}

// cliCase is one run of the binary against a fresh tree.
type cliCase struct {
	name   string
	files  map[string]string // the tree; with change or remove set, the committed git base
	change map[string]string // written after the base commit (needs git)
	remove []string          // deleted after the base commit (needs git)
	posix  bool              // file names Windows rejects
	dir    string            // working directory inside the tree
	env    []string
	args   []string
	code   int
	out    []string // stdout must contain each
	notOut []string // stdout must not contain any
	errOut []string // stderr must contain each
}

var hasGit = exec.Command("git", "--version").Run() == nil

func runCase(t *testing.T, c cliCase) {
	t.Helper()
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
	out, errOut, code := run(t, filepath.Join(root, c.dir), c.env, c.args...)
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
}

func TestCLI(t *testing.T) {
	dirty := map[string]string{".glossary.yml": glossary, "a.go": "// the user\n"}
	sub := map[string]string{"svc/.glossary.yml": glossary, "svc/a.go": "// ok\n"}
	cases := []cliCase{
		{name: "version", args: []string{"--version"}, out: []string{"3dl version"}},
		{name: "clean tree passes", files: map[string]string{".glossary.yml": glossary, "a.go": "// the practitioner\n"},
			args: []string{"check"}, out: []string{"No findings."}},
		{name: "finding fails the gate", files: dirty, args: []string{"check"}, code: 1,
			out: []string{`a.go:1:8: "user" is on the avoid list — use "practitioner": too generic [vocab]`, "1 finding(s)"}},
		{name: "path argument", files: map[string]string{"proj/.glossary.yml": glossary, "proj/a.go": "// user\n"},
			args: []string{"check", "proj"}, code: 1, out: []string{"a.go:1:4:"}},
		{name: "audit is advisory", files: dirty, args: []string{"audit"}, out: []string{"1 finding(s)"}},
		{name: "audit --gate enforces", files: dirty, args: []string{"audit", "--gate"}, code: 1},
		{name: "json", files: dirty, args: []string{"check", "--format", "json"}, code: 1,
			out: []string{`"match": "user"`, `"findings": 1,`}},
		{name: "sarif", files: dirty, args: []string{"check", "--format", "sarif"}, code: 1,
			out: []string{`"version": "2.1.0"`, `"ruleId": "vocab"`}},
		{name: "github annotations", files: dirty, args: []string{"check", "--format", "github"}, code: 1,
			out: []string{"::error file=a.go,line=1,col=8,title=3D-Linter (vocab)::"}},
		{name: "explicit --glossary", files: map[string]string{"terms.yml": glossary, "a.go": "// user\n"},
			args: []string{"check", "--glossary", "terms.yml"}, code: 1, out: []string{"a.go:1:4:"}},
		{name: "nearest glossary wins", files: map[string]string{
			".glossary.yml":     glossary,
			"sub/.glossary.yml": "terms:\n  - use: practitioner\n    avoid: [client]\n",
			"sub/a.go":          "// user client\n"},
			args: []string{"check"}, code: 1, out: []string{`"client"`}, notOut: []string{`"user"`}},
		{name: "suppression with a reason", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\n"},
			args: []string{"check"}, out: []string{"No findings. (1 suppressed)"}},
		{name: "a repeated word is one finding", files: map[string]string{".glossary.yml": glossary,
			"a.go": "// user\nvar users, userID int\n"},
			args: []string{"check"}, code: 1, out: []string{"a.go:1:4:", "1 finding(s)"}},
		{name: "a partly suppressed word counts once on each side", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\ntype user int // 3dl:allow user -- legacy API field\ntype user int\ntype user int\n"},
			args: []string{"check"}, code: 1, out: []string{"a.go:3:6:", "1 finding(s), 1 suppressed"}},
		{name: "a fully suppressed word passes", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\ntype user int // 3dl:allow user -- legacy API field\n"},
			args: []string{"check"}, out: []string{"No findings. (1 suppressed)"}},
		{name: "suppression without a reason is ignored", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user\n"},
			args: []string{"check"}, code: 1, out: []string{"suppression ignored"}},
		{name: "string literals are skipped by default", files: map[string]string{".glossary.yml": glossary,
			"a.go": "x := \"user\"\n"}, args: []string{"check"}},
		{name: "--strings scans string literals", files: map[string]string{".glossary.yml": glossary,
			"a.go": "x := \"user\"\n"}, args: []string{"check", "--strings"}, code: 1},
		{name: "virtualenvs are skipped", files: map[string]string{".glossary.yml": glossary,
			".venv/lib/m.py": "user = 1\n", "venv/m.py": "user = 1\n", ".tox/m.py": "user = 1\n"},
			args: []string{"check"}, out: []string{"No findings."}},
		{name: "plural avoid word warns on stderr", files: map[string]string{
			".glossary.yml": "terms:\n  - use: bulletin\n    avoid: [news]\n", "a.go": "// new\n"},
			args: []string{"check"}, out: []string{"No findings."}, errOut: []string{`avoid "news" ends in "s"`}},
		{name: "multi-word avoid matches identifiers and warns", files: map[string]string{
			".glossary.yml": "terms:\n  - use: practitioner\n    avoid: [end user]\n", "a.go": "var endUser = 1\n"},
			args: []string{"check"}, code: 1, out: []string{`"endUser"`}, errOut: []string{"not the separate words in prose"}},

		// Errors exit 2 with a message on stderr.
		{name: "no glossary", files: map[string]string{"a.go": "// user\n"}, args: []string{"check"},
			code: 2, errOut: []string{"no .glossary.yml found"}},
		{name: "unknown format", files: dirty, args: []string{"check", "--format", "xml"},
			code: 2, errOut: []string{`unknown format "xml"`}},
		{name: "unknown glossary field", files: map[string]string{".glossary.yml": "terms:\n  - use: x\n    avod: [y]\n"},
			args: []string{"check"}, code: 2, errOut: []string{"field avod not found"}},
		{name: "empty avoid word", files: map[string]string{".glossary.yml": "terms:\n  - use: x\n    avoid: [user, \"\"]\n"},
			args: []string{"check"}, code: 2, errOut: []string{"empty avoid word"}},
		{name: "bad flag", files: dirty, args: []string{"check", "--nope"}, code: 2, errOut: []string{"unknown flag"}},

		// Diff-only mode against real git.
		{name: "diff gates only new lines", files: map[string]string{".glossary.yml": glossary, "old.go": "// user\n"},
			change: map[string]string{"old.go": "// user\n// user again\n", "new file.go": "// user\n"},
			args:   []string{"check", "--diff", "HEAD"}, code: 1,
			out: []string{"old.go:2:", "new file.go:1:", "2 finding(s)"}, notOut: []string{"old.go:1:"}},
		{name: "diff with nothing new passes", files: map[string]string{".glossary.yml": glossary, "old.go": "// user\n"},
			change: map[string]string{}, args: []string{"check", "--diff", "HEAD"}, out: []string{"No findings."}},
		{name: "diff on a subfolder path", files: sub, change: map[string]string{"svc/a.go": "// ok\n// user\n"},
			args: []string{"check", "--diff", "HEAD", "svc"}, code: 1, out: []string{"a.go:2:"}},
		{name: "diff run inside a subfolder", files: sub, change: map[string]string{"svc/a.go": "// ok\n// user\n"},
			dir: "svc", args: []string{"check", "--diff", "HEAD"}, code: 1, out: []string{"a.go:2:"}},
		{name: "diff ignores the user's git diff config", files: sub, change: map[string]string{"svc/a.go": "// ok\n// user\n"},
			env: hostileGitConfig, args: []string{"check", "--diff", "HEAD"}, code: 1, out: []string{"svc/a.go:2:"}},
		{name: `diff with an added "++ " line`, files: map[string]string{".glossary.yml": glossary, "n.txt": "a\nb\nc\nd\ne\n"},
			change: map[string]string{"n.txt": "a\n++ b/x\nc\nd\ne\nthe user\n"},
			args:   []string{"check", "--diff", "HEAD"}, code: 1, out: []string{"n.txt:6:"}},
		{name: "diff against an unknown base", files: dirty, change: map[string]string{},
			args: []string{"check", "--diff", "nope"}, code: 2, errOut: []string{`git diff against "nope" failed`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { runCase(t, c) })
	}
}

// init scaffolds a glossary and workflow, never overwrites, and the result
// passes the gate straight away.
func TestInit(t *testing.T) {
	dir := t.TempDir()
	out, _, code := run(t, dir, nil, "init")
	if code != 0 || !strings.Contains(out, "created") {
		t.Fatalf("first init: exit %d\n%s", code, out)
	}
	for _, p := range []string{".glossary.yml", ".github/workflows/3dl.yml"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Errorf("init did not create %s", p)
		}
	}
	if out, _, _ := run(t, dir, nil, "init"); strings.Contains(out, "created") || !strings.Contains(out, "exists, skipped") {
		t.Errorf("second init must skip existing files:\n%s", out)
	}
	if out, errOut, code := run(t, dir, nil, "check"); code != 0 {
		t.Errorf("fresh scaffold should pass the gate: exit %d\n%s%s", code, out, errOut)
	}
}
