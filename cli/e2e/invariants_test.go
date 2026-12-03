package e2e

// Invariant (metamorphic) tests: properties that must hold for any tree,
// checked on seeded random trees. A failure logs the seed; rerun it with
// E2E_SEED=<seed> go test ./e2e -run Invariant.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/diff"
)

const invariantTrees = 8 // random trees per property

// seed is fixed so runs are reproducible; E2E_SEED explores other trees.
func seed(t *testing.T) int64 {
	t.Helper()
	s := int64(4)
	if v := os.Getenv("E2E_SEED"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			t.Fatalf("E2E_SEED: %v", err)
		}
		s = n
	}
	t.Logf("seed %d (rerun with E2E_SEED=%d)", s, s)
	return s
}

func needGit(t *testing.T) {
	t.Helper()
	if exec.Command("git", "--version").Run() != nil {
		t.Skip("git not installed")
	}
}

const invariantGlossary = "terms:\n" +
	"  - use: practitioner\n    avoid: [user, client]\n    reason: too generic\n" +
	"  - use: πελάτης\n    avoid: [χρήστης]\n"

// Fragments mix flagged words in every shape the scanner splits (camelCase,
// snake, kebab, plurals, Greek), multi-byte text that shifts byte columns,
// string literals, comments and suppressions with and without a reason.
var fragments = []string{
	"user", "users", "User", "USERS", "client", "clients", "endUser", "user_id", "get-user-name",
	"getClientID", "practitioner", "practitioners", "χρήστης", "ΧΡΉΣΤΗΣ", "café", "naïve", "日本語",
	"the", "and", "x", "=", "{", "}", "(user)", "//", "#", "\"user\"", "'client'", "`users`", "don't",
	"user's", "// 3dl:allow user -- legacy field", "// 3dl:allow client", "\t", "  ",
}

var exts = []string{".go", ".py", ".md", ".txt", ".ts"}

// randLine joins random fragments; it never contains a newline.
func randLine(r *rand.Rand) string {
	n := r.Intn(8)
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fragments[r.Intn(len(fragments))]
	}
	return strings.Join(parts, " ")
}

// randTree returns a random tree (slash path → content) with a root glossary.
func randTree(r *rand.Rand) map[string]string {
	files := map[string]string{".glossary.yml": invariantGlossary}
	dirs := []string{"", "pkg/", "docs/", "a b/", "ünï/"}
	for i := 0; i < 1+r.Intn(6); i++ {
		name := dirs[r.Intn(len(dirs))] + fmt.Sprintf("f%d", i) + exts[r.Intn(len(exts))]
		if r.Intn(4) == 0 {
			name = dirs[r.Intn(len(dirs))] + fmt.Sprintf("with space %d", i) + exts[r.Intn(len(exts))]
		}
		var b strings.Builder
		for j := 0; j < r.Intn(15); j++ {
			b.WriteString(randLine(r))
			if r.Intn(10) == 0 {
				b.WriteString("\r") // CRLF line
			}
			b.WriteString("\n")
		}
		files[name] = b.String()
	}
	return files
}

type report struct {
	Findings   []finding `json:"findings"`
	Suppressed []finding `json:"suppressed"`
}

type finding struct {
	File  string `json:"file"`
	Line  int    `json:"line"`
	Col   int    `json:"col"`
	Match string `json:"match"`
	Use   string `json:"use"`
	Note  string `json:"note"`
}

func runJSON(t *testing.T, dir string, args ...string) report {
	t.Helper()
	out, errOut, code := run(t, dir, nil, append(args, "--format", "json")...)
	if code > 1 {
		t.Fatalf("3dl %v: exit %d\n%s", args, code, errOut)
	}
	var rep report
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("3dl %v: bad json: %v\n%s", args, err, out)
	}
	return rep
}

func commitTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	writeTree(t, root, files)
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "base")
}

// mutate edits a committed tree the ways a change does: inserted, replaced
// and deleted lines, new files.
func mutate(r *rand.Rand, files map[string]string) map[string]string {
	change := map[string]string{}
	for name, body := range files {
		if name == ".glossary.yml" || r.Intn(2) == 0 {
			continue
		}
		lines := strings.SplitAfter(body, "\n")
		for k := 0; k < 1+r.Intn(4); k++ {
			i := r.Intn(len(lines) + 1)
			switch r.Intn(3) {
			case 0:
				lines = slices.Insert(lines, i, randLine(r)+"\n")
			case 1:
				if i < len(lines) {
					lines[i] = randLine(r) + "\n"
				}
			default:
				if i < len(lines) {
					lines = slices.Delete(lines, i, i+1)
				}
			}
		}
		change[name] = strings.Join(lines, "")
	}
	if r.Intn(2) == 0 {
		change[fmt.Sprintf("new %d.go", r.Intn(100))] = randLine(r) + "\n" + randLine(r) + "\n"
	}
	return change
}

// 1. Diff-only mode only narrows: every diff-mode Finding (and suppression)
// is also reported, identically, by a full scan of the same tree.
func TestInvariantDiffSubsetOfFull(t *testing.T) {
	needGit(t)
	r := rand.New(rand.NewSource(seed(t)))
	for n := 0; n < invariantTrees; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			root := t.TempDir()
			files := randTree(r)
			commitTree(t, root, files)
			writeTree(t, root, mutate(r, files))
			full := runJSON(t, root, "check")
			part := runJSON(t, root, "check", "--diff", "HEAD")
			for _, f := range part.Findings {
				if !slices.Contains(full.Findings, f) {
					t.Errorf("diff-mode finding missing from full scan: %+v", f)
				}
			}
			for _, f := range part.Suppressed {
				if !slices.Contains(full.Suppressed, f) {
					t.Errorf("diff-mode suppression missing from full scan: %+v", f)
				}
			}
		})
	}
}

// 2. Output depends on the tree, not where it lives (N1): the same tree at two
// absolute paths gives byte-identical stdout in every format, full and diff.
func TestInvariantLocationIndependent(t *testing.T) {
	needGit(t)
	r := rand.New(rand.NewSource(seed(t)))
	for n := 0; n < invariantTrees; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			files := randTree(r)
			a := filepath.Join(t.TempDir(), "one")
			commitTree(t, a, files)
			writeTree(t, a, mutate(r, files))
			b := filepath.Join(t.TempDir(), "elsewhere", "deeper", "two")
			copyDir(t, a, b)
			for _, format := range []string{"text", "json", "sarif", "github"} {
				for _, mode := range [][]string{{"check"}, {"check", "--diff", "HEAD"}} {
					args := append(slices.Clone(mode), "--format", format)
					outA, errA, codeA := run(t, a, nil, args...)
					outB, errB, codeB := run(t, b, nil, args...)
					if outA != outB || errA != errB || codeA != codeB {
						t.Errorf("3dl %s differs by location:\n--- %s (exit %d) ---\n%s%s--- %s (exit %d) ---\n%s%s",
							strings.Join(args, " "), a, codeA, outA, errA, b, codeB, outB, errB)
					}
				}
			}
		})
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// 3. Every Finding's 1-based byte column points at its match in the source line.
func TestInvariantColumnPointsAtMatch(t *testing.T) {
	r := rand.New(rand.NewSource(seed(t)))
	total := 0
	for n := 0; n < invariantTrees; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			root := t.TempDir()
			files := randTree(r)
			writeTree(t, root, files)
			rep := runJSON(t, root, "check", "--strings")
			for _, f := range append(rep.Findings, rep.Suppressed...) {
				total++
				lines := strings.Split(files[f.File], "\n")
				if f.Line < 1 || f.Line > len(lines) {
					t.Errorf("%+v: line out of range", f)
					continue
				}
				line := lines[f.Line-1]
				if f.Col < 1 || f.Col-1+len(f.Match) > len(line) || line[f.Col-1:f.Col-1+len(f.Match)] != f.Match {
					t.Errorf("%s:%d:%d: column does not point at %q in %q", f.File, f.Line, f.Col, f.Match, line)
				}
			}
		})
	}
	if total == 0 {
		t.Error("generator produced no findings; the property was never exercised")
	}
}

// 4. Inserting unique lines into committed files makes diff.Changed report
// exactly those line numbers, and nothing for untouched files.
func TestInvariantChangedIsExactlyInserted(t *testing.T) {
	needGit(t)
	r := rand.New(rand.NewSource(seed(t)))
	uniq := 0
	next := func() string { uniq++; return fmt.Sprintf("line %d %s", uniq, randLine(r)) }
	for n := 0; n < invariantTrees; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			root := t.TempDir()
			base := map[string][]string{}
			files := map[string]string{}
			for i := 0; i < 1+r.Intn(5); i++ {
				name := fmt.Sprintf("d%d/f %d.txt", r.Intn(2), i)
				for j := 0; j < r.Intn(12); j++ {
					base[name] = append(base[name], next())
				}
				files[name] = joinLines(base[name])
			}
			commitTree(t, root, files)

			want := diff.LineSet{}
			change := map[string]string{}
			for name, lines := range base {
				if r.Intn(3) == 0 {
					continue // untouched
				}
				inserted := make([]bool, len(lines))
				for k := 0; k < 1+r.Intn(5); k++ {
					i := r.Intn(len(lines) + 1)
					lines = slices.Insert(lines, i, next())
					inserted = slices.Insert(inserted, i, true)
				}
				want[name] = map[int]bool{}
				for i, ins := range inserted {
					if ins {
						want[name][i+1] = true
					}
				}
				change[name] = joinLines(lines)
			}
			writeTree(t, root, change)

			got, err := diff.Changed(root, "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("diff.Changed = %v\nwant           %v", got, want)
			}
		})
	}
}

func joinLines(lines []string) string {
	var b bytes.Buffer
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	return b.String()
}
