package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func put(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "core.autocrlf=false"}, args...)
	if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// runCmd executes a subcommand the way main does and returns its error, so the
// exit-code contract (errFindings → 1, anything else → 2) is testable.
func runCmd(c *cobra.Command, args ...string) error {
	c.SilenceUsage, c.SilenceErrors = true, true
	c.SetArgs(args)
	return c.Execute()
}

const avoidUser = "terms:\n  - use: practitioner\n    avoid: [user]\n"

// The whole product promise in one test: only what the change introduces is
// gated, including a modified tracked file and an untracked file, both with
// spaces in their names (the case that used to be silently skipped).
func TestDiffOnlyEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	put(t, dir, ".glossary.yml", avoidUser)
	put(t, dir, "old.go", "// the user (pre-existing)\n")
	put(t, dir, "has space.go", "// ok\n")
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-qm", "base")

	put(t, dir, "has space.go", "// ok\n// the user is new\n")
	put(t, dir, "new file.go", "// user too\n")

	res, err := run(dir, runOpts{base: "HEAD"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range res.Findings {
		got = append(got, f.File)
	}
	if len(got) != 2 || got[0] != "has space.go" || got[1] != "new file.go" {
		t.Errorf("diff-only findings = %v, want [has space.go, new file.go] and NOT old.go", got)
	}

	full, err := run(dir, runOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Findings) != 3 {
		t.Errorf("a full scan should also flag the pre-existing old.go: %d findings", len(full.Findings))
	}
}

func TestExitSemantics(t *testing.T) {
	dirty, clean := t.TempDir(), t.TempDir()
	for _, d := range []string{dirty, clean} {
		put(t, d, ".glossary.yml", avoidUser)
	}
	put(t, dirty, "a.go", "// the user\n")
	put(t, clean, "a.go", "// the practitioner\n")

	cases := []struct {
		name string
		run  func() error
		want bool // want errFindings
	}{
		{"check dirty", func() error { return runCmd(checkCmd(), dirty) }, true},
		{"check clean", func() error { return runCmd(checkCmd(), clean) }, false},
		{"audit dirty is advisory", func() error { return runCmd(auditCmd(), dirty) }, false},
		{"audit --gate dirty", func() error { return runCmd(auditCmd(), dirty, "--gate") }, true},
	}
	for _, c := range cases {
		err := c.run()
		if got := errors.Is(err, errFindings); got != c.want || (err != nil && !got) {
			t.Errorf("%s: err=%v, want errFindings=%v", c.name, err, c.want)
		}
	}
}

func TestInitScaffoldsLoadableGlossary(t *testing.T) {
	dir := t.TempDir()
	if err := runCmd(initCmd(), dir); err != nil {
		t.Fatal(err)
	}
	gl := filepath.Join(dir, ".glossary.yml")
	wf := filepath.Join(dir, ".github", "workflows", "3dl.yml")
	for _, p := range []string{gl, wf} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("init did not create %s", p)
		}
	}
	// the starter template must itself be valid under the strict loader
	if _, err := run(dir, runOpts{}); err != nil {
		t.Errorf("scaffolded glossary does not load: %v", err)
	}
	// re-running must never clobber the user's edits
	put(t, dir, ".glossary.yml", "# mine\nterms: []\n")
	if err := runCmd(initCmd(), dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(gl); string(b) != "# mine\nterms: []\n" {
		t.Errorf("init overwrote an existing glossary: %q", b)
	}
}

// runStderr runs the check and returns what it printed on stderr: the channel
// glossary warnings use.
func runStderr(t *testing.T, dir string, o runOpts) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = f
	_, runErr := run(dir, o)
	os.Stderr = old
	if runErr != nil {
		t.Fatal(runErr)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	return string(data)
}

const reservedWarning = `avoid "lambda" is a Python reserved word — it is not flagged in .py files`

// The reserved-word warning (#31) is for languages the repo contains: a .py
// file makes it appear, a Go-only repo stays silent.
func TestReservedWordWarningOnlyForPresentLanguages(t *testing.T) {
	const glossary = "terms:\n  - use: closure\n    avoid: [lambda]\n"
	py, goOnly := t.TempDir(), t.TempDir()
	for _, d := range []string{py, goOnly} {
		put(t, d, ".glossary.yml", glossary)
		put(t, d, "main.go", "package main\n")
	}
	put(t, py, "tool.py", "x = 1\n")

	if got := runStderr(t, py, runOpts{}); !strings.Contains(got, reservedWarning) {
		t.Errorf("repo with a .py file: stderr %q lacks %q", got, reservedWarning)
	}
	if got := runStderr(t, goOnly, runOpts{}); strings.Contains(got, "reserved word") {
		t.Errorf("Go-only repo: unexpected warning on stderr: %q", got)
	}
}

// Two glossaries avoiding the same reserved word warn once.
func TestReservedWordWarningOnceAcrossGlossaries(t *testing.T) {
	const glossary = "terms:\n  - use: closure\n    avoid: [lambda]\n"
	dir := t.TempDir()
	put(t, dir, ".glossary.yml", glossary)
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "sub/.glossary.yml", glossary)
	put(t, dir, "tool.py", "x = 1\n")

	if got := runStderr(t, dir, runOpts{}); strings.Count(got, reservedWarning) != 1 {
		t.Errorf("want the warning once, got stderr %q", got)
	}
}

// Diff-only mode never reads unchanged files, yet their language still counts.
func TestReservedWordWarningInDiffOnlyMode(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	put(t, dir, ".glossary.yml", "terms:\n  - use: closure\n    avoid: [lambda]\n")
	put(t, dir, "tool.py", "x = 1\n")
	put(t, dir, "main.go", "package main\n")
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-qm", "base")
	put(t, dir, "main.go", "package main\n// changed\n")

	if got := runStderr(t, dir, runOpts{base: "HEAD"}); !strings.Contains(got, reservedWarning) {
		t.Errorf("diff-only with an unchanged .py file: stderr %q lacks %q", got, reservedWarning)
	}
}

// Init examples must read the same on Windows and Linux (#61).
func TestInitPrintsSlashPaths(t *testing.T) {
	dir := t.TempDir()
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := os.Stdout
	os.Stdout = f
	first := runCmd(initCmd(), dir)  // creates both files
	second := runCmd(initCmd(), dir) // skips both files
	os.Stdout = old
	if first != nil || second != nil {
		t.Fatal(first, second)
	}
	out, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	slash := filepath.ToSlash(dir)
	for _, line := range []string{
		"created " + slash + "/.glossary.yml\n",
		"created " + slash + "/.github/workflows/3dl.yml\n",
		"exists, skipped " + slash + "/.glossary.yml\n",
		"exists, skipped " + slash + "/.github/workflows/3dl.yml\n",
	} {
		if !strings.Contains(string(out), line) {
			t.Errorf("init output lacks %q:\n%s", line, out)
		}
	}
}
