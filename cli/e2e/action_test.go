package e2e

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// gateScript returns the "Run the gate" step of github-action/action.yml,
// read at test time so the test cannot drift from the action.
func gateScript(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../github-action/action.yml")
	if os.IsNotExist(err) {
		// A copy of cli/ alone (gremlins' mutation runs) has no github-action/.
		t.Skip("github-action/action.yml not found next to cli/")
	}
	if err != nil {
		t.Fatal(err)
	}
	var action struct {
		Runs struct {
			Steps []struct {
				Name  string
				Shell string
				Env   map[string]string
				Run   string
			}
		}
	}
	if err := yaml.Unmarshal(data, &action); err != nil {
		t.Fatal(err)
	}
	for _, s := range action.Runs.Steps {
		if s.Name != "Run the gate" {
			continue
		}
		if s.Shell != "bash" {
			t.Fatalf("gate step shell is %q, this test runs it with bash", s.Shell)
		}
		// The test supplies these itself; a rename in the action must fail here.
		for _, k := range []string{"BASE", "FORMAT", "EXTRA"} {
			if _, ok := s.Env[k]; !ok {
				t.Fatalf("gate step no longer sets env %s", k)
			}
		}
		return s.Run
	}
	t.Fatal(`action.yml has no "Run the gate" step`)
	return ""
}

// gitOut is git() that also returns stdout.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t",
		"-c", "core.autocrlf=false", "-c", "commit.gpgsign=false"}, args...)
	out, err := exec.Command("git", full...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			t.Fatalf("git %v: %v\n%s", args, err, exit.Stderr)
		}
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// prOrigin builds a bare origin shaped like a GitHub repo with an open PR:
// base branch release/1.x (a slash on purpose: it is part of a refspec), a PR
// branch, base commits made after the PR branched, and refs/pull/1/merge —
// the premerged commit actions/checkout checks out, base tip as first parent.
// With baseMovesOn, the base gets another commit after the merge ref was made
// (a re-run job, or a push racing the checkout): old.go's avoided term is
// fixed on the base, so a diff straight against the base tip would wrongly
// count old.go as added by the PR.
func prOrigin(t *testing.T, baseMovesOn bool) string {
	work, origin := t.TempDir(), t.TempDir()
	writeTree(t, work, map[string]string{
		".glossary.yml": glossary,
		"quiet.yml":     "terms:\n  - use: x\n    avoid: [zzz]\n",
		"old.go":        "// user, already on the base\n",
	})
	git(t, work, "init", "-q", "-b", "release/1.x")
	git(t, work, "add", "-A")
	git(t, work, "commit", "-qm", "base")
	// Base history deeper than the gate's first two --deepen steps (1+10), so
	// a shallow checkout that reaches the merge base is still shallow after.
	for i := 0; i < 20; i++ {
		git(t, work, "commit", "-q", "--allow-empty", "-m", "base history")
	}

	git(t, work, "checkout", "-q", "-b", "feature/greet")
	writeTree(t, work, map[string]string{"pr.go": "// the user\nx := \"user\"\n"})
	git(t, work, "add", "-A")
	git(t, work, "commit", "-qm", "pr")
	// More PR commits, so a shallow branch checkout needs more than one
	// --deepen step to reach the merge base.
	for i := 0; i < 3; i++ {
		git(t, work, "commit", "-q", "--allow-empty", "-m", "pr follow-up")
	}

	git(t, work, "checkout", "-q", "release/1.x")
	writeTree(t, work, map[string]string{"later.go": "// user, landed on the base after the PR branched\n"})
	git(t, work, "add", "-A")
	git(t, work, "commit", "-qm", "base moves on")

	git(t, work, "checkout", "-q", "--detach")
	git(t, work, "merge", "-q", "--no-ff", "-m", "Merge pr into release/1.x", "feature/greet")
	merge := gitOut(t, work, "rev-parse", "HEAD")

	git(t, origin, "init", "-q", "--bare")
	git(t, work, "push", "-q", origin, "release/1.x", "feature/greet", merge+":refs/pull/1/merge")

	if baseMovesOn {
		git(t, work, "checkout", "-q", "release/1.x")
		writeTree(t, work, map[string]string{"old.go": "// practitioner, already on the base\n"})
		git(t, work, "commit", "-qam", "base moves on after the merge ref")
		git(t, work, "push", "-q", origin, "release/1.x")
	}
	return origin
}

const (
	mergeRef  = "refs/pull/1/merge"        // a pull_request event's checkout
	branchRef = "refs/heads/feature/greet" // a push event's checkout: no merge commit
)

// checkoutPR clones the PR the way actions/checkout does: fetch ref (depth 1
// by default, everything with fetch-depth: 0) and detach onto it.
func checkoutPR(t *testing.T, origin, ref string, shallow bool) string {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	git(t, dir, "remote", "add", "origin", "file://"+filepath.ToSlash(origin))
	fetch := []string{"fetch", "-q", "--no-tags", "origin", "+" + ref + ":refs/checkout"}
	if shallow {
		fetch = append(fetch, "--depth=1")
	} else {
		fetch = append(fetch, "+refs/heads/*:refs/remotes/origin/*")
	}
	git(t, dir, fetch...)
	git(t, dir, "checkout", "-q", "--detach", "refs/checkout")
	if got := gitOut(t, dir, "rev-parse", "--is-shallow-repository"); got != strconv.FormatBool(shallow) {
		t.Fatalf("is-shallow-repository = %s, want shallow=%v", got, shallow)
	}
	return dir
}

// needBash returns Git Bash / bash and skips when it or git is missing.
func needBash(t *testing.T) string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}
	// System32\bash.exe is the WSL launcher: it can't see the Windows paths below.
	if runtime.GOOS == "windows" && strings.HasPrefix(strings.ToLower(bash), strings.ToLower(os.Getenv("SystemRoot"))) {
		t.Skip("bash is the WSL launcher, not Git Bash")
	}
	if exec.Command("git", "--version").Run() != nil {
		t.Skip("git not installed")
	}
	return bash
}

// runIn runs name with args in dir and returns stdout, stderr and exit code.
func runIn(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), append([]string{"GOCOVERDIR=" + coverDir}, env...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	code := 0
	var exit *exec.ExitError
	if err := cmd.Run(); errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return out.String(), errb.String(), code
}

func TestActionGate(t *testing.T) {
	bash := needBash(t)
	script := gateScript(t)
	origins := map[bool]string{false: prOrigin(t, false), true: prOrigin(t, true)}

	const (
		prLine     = "::error file=pr.go,line=1,"
		prString   = "::error file=pr.go,line=2,"
		oldLine    = "::error file=old.go,"
		laterLine  = "::error file=later.go,"
		baseBranch = "release/1.x"
	)
	cases := []struct {
		name                string
		shallow             bool
		branch              bool // check out the PR branch (push event), not the merge ref
		baseMovesOn         bool // see prOrigin
		base, format, extra string
		code                int
		out, notOut         []string
	}{
		{name: "shallow clone gates only PR lines", shallow: true, base: baseBranch, format: "github", code: 1,
			out: []string{prLine}, notOut: []string{prString, oldLine, laterLine}},
		{name: "full clone gates only PR lines", base: baseBranch, format: "github", code: 1,
			out: []string{prLine}, notOut: []string{prString, oldLine, laterLine}},
		// Issue #20: without a merge base, a direct diff against the moved
		// base tip would flag old.go.
		{name: "shallow clone with base moved after the merge ref", shallow: true, baseMovesOn: true, base: baseBranch, format: "github", code: 1,
			out: []string{prLine}, notOut: []string{prString, oldLine, laterLine}},
		// A branch HEAD is not a merge commit: the merge base is several
		// commits down, past the first --deepen step.
		{name: "shallow branch checkout gates only PR lines", shallow: true, branch: true, baseMovesOn: true, base: baseBranch, format: "github", code: 1,
			out: []string{prLine}, notOut: []string{prString, oldLine, laterLine}},
		{name: "full clone with base moved after the merge ref", baseMovesOn: true, base: baseBranch, format: "github", code: 1,
			out: []string{prLine}, notOut: []string{prString, oldLine, laterLine}},
		{name: "empty base gates the whole tree", shallow: true, format: "github", code: 1,
			out: []string{prLine, oldLine, laterLine}},
		{name: "args are passed through", shallow: true, base: baseBranch, format: "github", extra: "--strings", code: 1,
			out: []string{prLine, prString}, notOut: []string{oldLine, laterLine}},
		{name: "multi-word args and format", base: baseBranch, format: "text", extra: "--glossary quiet.yml",
			out: []string{"No findings."}},
		{name: "unknown base is an error", shallow: true, base: "release/nope", format: "github", code: 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ref := mergeRef
			if c.branch {
				ref = branchRef
			}
			dir := checkoutPR(t, origins[c.baseMovesOn], ref, c.shallow)
			stdout, stderr, code := runIn(t, dir, []string{"RUNNER_TEMP=" + filepath.Dir(bin),
				"BASE=" + c.base, "FORMAT=" + c.format, "EXTRA=" + c.extra}, bash, "-c", script)
			out, errb := bytes.NewBufferString(stdout), bytes.NewBufferString(stderr)
			// Deepening is bounded: a shallow checkout must stay shallow.
			if got := gitOut(t, dir, "rev-parse", "--is-shallow-repository"); got != strconv.FormatBool(c.shallow) {
				t.Errorf("after the gate is-shallow-repository = %s, want %v", got, c.shallow)
			}
			if code != c.code {
				t.Errorf("exit code %d, want %d", code, c.code)
			}
			for _, s := range c.out {
				if !strings.Contains(out.String(), s) {
					t.Errorf("stdout lacks %q", s)
				}
			}
			for _, s := range c.notOut {
				if strings.Contains(out.String(), s) {
					t.Errorf("stdout must not contain %q", s)
				}
			}
			if c.format == "github" {
				for _, l := range strings.Split(out.String(), "\n") {
					if l != "" && !strings.HasPrefix(l, "::error ") && !strings.HasSuffix(l, " finding(s)") {
						t.Errorf("github format printed a non-annotation line: %q", l)
					}
				}
			}
			if t.Failed() {
				t.Logf("--- stdout ---\n%s--- stderr ---\n%s", out.String(), errb.String())
			}
		})
	}
}

// TestActionGateFullCloneUnchanged pins that the shallow-clone handling is
// inert on a full clone (fetch-depth: 0): the gate step prints exactly what
// `3dl check --diff origin/BASE` prints there, for a merge HEAD and a branch
// HEAD, and fetches nothing beyond the base branch.
func TestActionGateFullCloneUnchanged(t *testing.T) {
	bash := needBash(t)
	script := gateScript(t)
	for _, baseMovesOn := range []bool{false, true} {
		origin := prOrigin(t, baseMovesOn)
		for _, ref := range []string{mergeRef, branchRef} {
			t.Run(ref+"/baseMovesOn="+strconv.FormatBool(baseMovesOn), func(t *testing.T) {
				dir := checkoutPR(t, origin, ref, false)
				objects := gitOut(t, dir, "count-objects", "-v")
				out, errb, code := runIn(t, dir, []string{"RUNNER_TEMP=" + filepath.Dir(bin),
					"BASE=release/1.x", "FORMAT=github", "EXTRA="}, bash, "-c", script)
				wantOut, wantErr, wantCode := runIn(t, dir, nil, bin, "check", "--diff", "origin/release/1.x", "--format", "github")
				if out != wantOut || errb != wantErr || code != wantCode {
					t.Errorf("gate step differs from a direct 3dl run:\ngate (exit %d):\n%s%s\n3dl (exit %d):\n%s%s",
						code, out, errb, wantCode, wantOut, wantErr)
				}
				if got := gitOut(t, dir, "count-objects", "-v"); got != objects {
					t.Errorf("gate step fetched objects in a full clone:\nbefore:\n%s\nafter:\n%s", objects, got)
				}
			})
		}
	}
}
