package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/diff"
)

// These call pkg/diff directly against real git repos. They kill mutants
// (issue #8) that pkg/diff's own tests cannot reach without git.

func requireGit(t *testing.T) {
	t.Helper()
	if exec.Command("git", "--version").Run() != nil {
		t.Skip("git not installed")
	}
}

// The base must be compared from merge-base(base, HEAD): what the base branch
// changed after the fork is not this change. A line main deletes would show
// up as "added" in a plain diff against main.
func TestChangedDiffsFromMergeBase(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	git(t, dir, "symbolic-ref", "HEAD", "refs/heads/main") // init -b needs git 2.28+
	writeTree(t, dir, map[string]string{"a.go": "a\n", "b.go": "b\nold\n"})
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "base")
	git(t, dir, "checkout", "-qb", "feature")
	writeTree(t, dir, map[string]string{"a.go": "a\nfeature\n"})
	git(t, dir, "commit", "-qam", "feature")
	git(t, dir, "checkout", "-q", "main")
	writeTree(t, dir, map[string]string{"b.go": "b\n"})
	git(t, dir, "commit", "-qam", "main moves on")
	git(t, dir, "checkout", "-q", "feature")

	got, err := diff.Changed(dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got["a.go"][2] {
		t.Errorf("want only a.go:2 (the feature's line), got %v", got)
	}
}

func TestChangedUntrackedLineCounts(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	writeTree(t, dir, map[string]string{"keep.go": "k\n"})
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "base")
	writeTree(t, dir, map[string]string{
		"nonl.go":  "x\ny", // last line has no trailing newline
		"empty.go": "",
	})

	got, err := diff.Changed(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !got["nonl.go"][1] || !got["nonl.go"][2] || got["nonl.go"][3] {
		t.Errorf("nonl.go: want lines 1-2, got %v", got["nonl.go"])
	}
	if lines, ok := got["empty.go"]; !ok || len(lines) != 0 {
		t.Errorf("empty untracked file: want present with no lines, got %v (present=%v)", lines, ok)
	}
}

// git's own stderr is what explains a bad base; the bare exit status does not.
func TestChangedErrorCarriesGitMessage(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "base")
	_, err := diff.Changed(dir, "no-such-ref")
	if err == nil || !strings.Contains(err.Error(), "fatal:") {
		t.Errorf("want git's stderr in the error, got %v", err)
	}
}

// The "Next:" hint is for a fresh scaffold only; a re-run that created
// nothing must not repeat it.
func TestInitNextHintOnlyWhenCreated(t *testing.T) {
	dir := t.TempDir()
	if out, _, _ := run(t, dir, nil, "init"); !strings.Contains(out, "Next:") {
		t.Errorf("first init must print the next step:\n%s", out)
	}
	if out, _, _ := run(t, dir, nil, "init"); strings.Contains(out, "Next:") {
		t.Errorf("an init that created nothing must not print the next step:\n%s", out)
	}
}
