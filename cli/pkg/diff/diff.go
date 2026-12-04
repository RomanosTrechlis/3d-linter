// Package diff maps a git base ref to the set of added/modified lines in the
// working tree (F6 — findings ∩ changed lines).
package diff

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// LineSet is file (slash-relative to repo root) → changed line numbers.
type LineSet map[string]map[int]bool

// Changed returns the lines added or modified between base and the working
// tree. It diffs from merge-base(base, HEAD) when one exists — PR semantics —
// and falls back to base itself. On GitHub's premerged checkout that fallback
// is right only while base is still the merge commit's first parent, so the
// action deepens a shallow checkout until a merge base exists (issue #20).
func Changed(root, base string) (LineSet, error) {
	target := base
	if out, err := git(root, "merge-base", base, "HEAD"); err == nil {
		target = strings.TrimSpace(out)
	}
	set, err := diffTo(root, target)
	if err != nil {
		return nil, fmt.Errorf("git diff against %q failed: %v", base, err)
	}
	// Untracked files never show up in `git diff`, but locally they are the
	// most "introduced by this change" a line can get — count every line.
	// -z: unquoted paths, else a non-ASCII name arrives quoted and is skipped.
	if out, err := git(root, "ls-files", "-z", "--others", "--exclude-standard"); err == nil {
		for f := range strings.SplitSeq(out, "\x00") {
			if f == "" {
				continue
			}
			// Only files the scanner would read: a symlink to /dev/zero or a
			// huge untracked log must not be read just to count its lines.
			path := filepath.Join(root, f)
			if info, err := os.Lstat(path); err != nil || !scan.Readable(info) {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			n := bytes.Count(data, []byte("\n"))
			if len(data) > 0 && data[len(data)-1] != '\n' {
				n++ // last line has no trailing newline
			}
			lines := map[int]bool{}
			for i := 1; i <= n; i++ {
				lines[i] = true
			}
			set[f] = lines
		}
	}
	return set, nil
}

// Staged returns the lines the next commit adds or modifies, for pre-commit
// hooks: the working tree against HEAD, kept to files with staged changes, so
// untracked files and unstaged-only edits never block a commit. Line numbers
// are the working tree's, which the scanner reads; pre-commit stashes unstaged
// edits before hooks run, so there they are exactly the staged content.
func Staged(root string) (LineSet, error) {
	// git sets GIT_INDEX_FILE for hooks (e.g. `git commit -a`); inherited here.
	names, err := git(root, "diff", "--cached", "--name-only", "-z", "--relative")
	if err != nil {
		return nil, fmt.Errorf("git diff --cached failed: %v", err)
	}
	target := "HEAD"
	if _, err := git(root, "rev-parse", "-q", "--verify", "HEAD"); err != nil {
		// The first commit: diff against the empty tree, whose hash depends
		// on the repository's hash algorithm (stdin is empty).
		out, err := git(root, "hash-object", "-t", "tree", "--stdin")
		if err != nil {
			return nil, fmt.Errorf("no HEAD and no empty tree: %v", err)
		}
		target = strings.TrimSpace(out)
	}
	all, err := diffTo(root, target)
	if err != nil {
		return nil, fmt.Errorf("git diff against HEAD failed: %v", err)
	}
	set := LineSet{}
	for f := range strings.SplitSeq(names, "\x00") {
		if lines, ok := all[f]; ok {
			set[f] = lines
		}
	}
	return set, nil
}

// diffTo maps the lines added or modified in the working tree since target.
func diffTo(root, target string) (LineSet, error) {
	// --relative: paths from root, like the scanner's (root may be a subfolder).
	// The rest pins the output format against the user's git config
	// (diff.external, diff.mnemonicPrefix, diff.noprefix).
	out, err := git(root, "-c", "core.quotepath=false", "diff", "-U0", "--no-color",
		"--no-ext-diff", "--relative", "--src-prefix=a/", "--dst-prefix=b/", target)
	if err != nil {
		return nil, err
	}
	return parseUnified(strings.NewReader(out)), nil
}

func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return string(out), nil
}

var hunkRe = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func parseUnified(r io.Reader) LineSet {
	set := LineSet{}
	cur := ""
	header := false    // inside a file header: an added line "++ x" also starts with "+++ "
	next, left := 0, 0 // the current hunk's next added line, and how many remain
	// No line-length cap (unlike bufio.Scanner): a long added line, e.g. a
	// minified bundle, must not end parsing and drop every later file.
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadString('\n')
		if line == "" && err != nil {
			break
		}
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if strings.HasPrefix(line, "diff --git ") {
			header, left = true, 0
			continue
		}
		// Lines are marked from the "+" body lines actually present, not the
		// header's count alone, so a bogus "+1,2000000000" costs nothing.
		if left > 0 && strings.HasPrefix(line, "+") {
			set[cur][next] = true
			next++
			left--
			continue
		}
		if header && strings.HasPrefix(line, "+++ ") {
			cur = newFilePath(line[4:])
			continue
		}
		m := hunkRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		header, left = false, 0
		if cur == "" {
			continue
		}
		start, err := strconv.Atoi(m[1])
		count := 1
		if m[2] != "" && err == nil {
			count, err = strconv.Atoi(m[2])
		}
		// count 0 is a pure deletion; start 0 with lines, or an overflowing
		// number, is not something git prints.
		if err != nil || count == 0 || start < 1 || count > math.MaxInt-start {
			continue
		}
		if set[cur] == nil {
			set[cur] = map[int]bool{}
		}
		next, left = start, count
	}
	return set
}

func newFilePath(p string) string {
	p = strings.TrimRight(p, "\t") // git tab-terminates (not quotes) paths containing spaces
	if strings.HasPrefix(p, `"`) {
		if uq, err := strconv.Unquote(p); err == nil {
			p = uq
		}
	}
	if p == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(p, "b/")
}
