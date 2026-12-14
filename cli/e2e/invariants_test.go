package e2e

// Invariant (metamorphic) tests: properties that must hold for any tree,
// checked on seeded random trees. Tree n of a run uses seed E2E_SEED+n, so a
// failing subtest replays alone: E2E_SEED=<seed> go test ./e2e -run 'Invariant.*/<n>'.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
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
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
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
	nfiles := 1 + r.Intn(6)
	for i := 0; i < nfiles; i++ {
		name := dirs[r.Intn(len(dirs))] + fmt.Sprintf("f%d", i) + exts[r.Intn(len(exts))]
		if r.Intn(4) == 0 {
			name = dirs[r.Intn(len(dirs))] + fmt.Sprintf("with space %d", i) + exts[r.Intn(len(exts))]
		}
		var b strings.Builder
		nlines := r.Intn(15)
		for j := 0; j < nlines; j++ {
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

// treeRand gives tree n its own stream, so one subtest can be rerun alone.
func treeRand(t *testing.T, s int64, n int) *rand.Rand {
	t.Helper()
	t.Logf("tree seed %d", s+int64(n))
	return rand.New(rand.NewSource(s + int64(n)))
}

type report struct {
	Findings   []engine.Finding `json:"findings"`
	Suppressed []engine.Finding `json:"suppressed"`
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

var dirs = []string{"", "pkg/", "docs/", "a b/", "ünï/"}

// mutate edits a committed tree the ways a change does: inserted (often
// suppressed), replaced and deleted lines, new files.
func mutate(r *rand.Rand, files map[string]string) map[string]string {
	change := map[string]string{}
	// Sorted: map order is random, and the draws from r must not depend on it.
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if name == ".glossary.yml" || r.Intn(2) == 0 {
			continue
		}
		lines := strings.SplitAfter(files[name], "\n")
		edits := 1 + r.Intn(4)
		for k := 0; k < edits; k++ {
			i := r.Intn(len(lines) + 1)
			switch r.Intn(4) {
			case 0:
				lines = slices.Insert(lines, i, randLine(r)+"\n")
			case 1:
				lines = slices.Insert(lines, i, "type user int // 3dl:allow user -- legacy\n")
			case 2:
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
		change[fmt.Sprintf("%snew %d.go", dirs[r.Intn(len(dirs))], r.Intn(100))] = randLine(r) + "\n" + randLine(r) + "\n"
	}
	return change
}

// within reports whether a full scan has a Finding for the same file and Term
// that covers every location of f, Note and Justification included, and whether
// f's own Note and Justification come from the locations it kept.
func within(full []engine.Finding, f engine.Finding) bool {
	if len(f.Locations) == 0 || f.Justification != f.Locations[0].Justification {
		return false
	}
	note := ""
	for _, l := range f.Locations {
		note = cmp.Or(note, l.Note)
	}
	return f.Note == note && slices.ContainsFunc(full, func(g engine.Finding) bool {
		return g.File == f.File && g.Use == f.Use && g.Rule == f.Rule && g.Reason == f.Reason &&
			!slices.ContainsFunc(f.Locations, func(l engine.Location) bool { return !slices.Contains(g.Locations, l) })
	})
}

// 1. Diff-only mode only narrows: every diff-mode Finding (and suppression)
// is covered by one from a full scan of the same tree.
func TestInvariantDiffSubsetOfFull(t *testing.T) {
	needGit(t)
	s := seed(t)
	total := 0
	for n := 0; n < invariantTrees; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			r := treeRand(t, s, n)
			root := t.TempDir()
			files := randTree(r)
			commitTree(t, root, files)
			writeTree(t, root, mutate(r, files))
			full := runJSON(t, root, "check")
			part := runJSON(t, root, "check", "--diff", "HEAD")
			total += len(part.Findings)
			for _, f := range part.Findings {
				if !within(full.Findings, f) {
					t.Errorf("diff-mode finding missing from full scan: %+v", f)
				}
			}
			for _, f := range part.Suppressed {
				if !within(full.Suppressed, f) {
					t.Errorf("diff-mode suppression missing from full scan: %+v", f)
				}
			}
		})
	}
	if total == 0 {
		t.Error("diff mode reported no findings; the property was never exercised")
	}
}

// 2. Output depends on the tree, not where it lives (N1): the same tree at two
// absolute paths gives byte-identical stdout in every format, full and diff.
func TestInvariantLocationIndependent(t *testing.T) {
	needGit(t)
	s := seed(t)
	for n := 0; n < invariantTrees; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			r := treeRand(t, s, n)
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

// 3. Every location's 1-based byte column points at its match in the source
// line, and the anchor is the first location.
func TestInvariantColumnPointsAtMatch(t *testing.T) {
	s := seed(t)
	total := 0
	for n := 0; n < invariantTrees; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			r := treeRand(t, s, n)
			root := t.TempDir()
			files := randTree(r)
			writeTree(t, root, files)
			rep := runJSON(t, root, "check", "--strings")
			for _, f := range append(rep.Findings, rep.Suppressed...) {
				if len(f.Locations) == 0 || f.Line != f.Locations[0].Line || f.Col != f.Locations[0].Col || f.Match != f.Locations[0].Match {
					t.Errorf("anchor is not the first location: %+v", f)
				}
				lines := strings.Split(files[f.File], "\n")
				for _, l := range f.Locations {
					total++
					if l.Line < 1 || l.Line > len(lines) {
						t.Errorf("%s %+v: line out of range", f.File, l)
						continue
					}
					line := lines[l.Line-1]
					if l.Col < 1 || l.Col-1+len(l.Match) > len(line) || line[l.Col-1:l.Col-1+len(l.Match)] != l.Match {
						t.Errorf("%s:%d:%d: column does not point at %q in %q", f.File, l.Line, l.Col, l.Match, line)
					}
				}
			}
		})
	}
	if total == 0 {
		t.Error("generator produced no findings; the property was never exercised")
	}
}

// 4. At most one Finding (and one suppressed Finding) per avoid word per file,
// with its locations strictly ordered by line then column.
func TestInvariantOneFindingPerAvoidWordAndFile(t *testing.T) {
	s := seed(t)
	total := 0
	for n := 0; n < invariantTrees; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			r := treeRand(t, s, n)
			root := t.TempDir()
			writeTree(t, root, randTree(r))
			rep := runJSON(t, root, "check", "--strings")
			for _, fs := range [][]engine.Finding{rep.Findings, rep.Suppressed} {
				seen := map[string]bool{}
				for _, f := range fs {
					total++
					// the invariant glossary: user, client → practitioner; χρήστης → πελάτης
					word := strings.TrimSuffix(strings.ToLower(f.Match), "s")
					if f.Use == "πελάτης" {
						word = "χρήστης"
					}
					if k := f.File + " " + word; seen[k] {
						t.Errorf("%s: a second Finding for %q", f.File, word)
					} else {
						seen[k] = true
					}
					if !slices.IsSortedFunc(f.Locations, func(a, b engine.Location) int {
						return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Col, b.Col))
					}) || len(slices.Compact(slices.Clone(f.Locations))) != len(f.Locations) {
						t.Errorf("%s: locations out of order or repeated: %+v", f.File, f.Locations)
					}
				}
			}
		})
	}
	if total == 0 {
		t.Error("generator produced no findings; the property was never exercised")
	}
}

// 5. Inserting unique lines into committed files makes diff.Changed report
// exactly those line numbers. Deleted lines add nothing, untouched files are
// absent, and an untracked file counts in full, last line included.
func TestInvariantChangedIsExactlyInserted(t *testing.T) {
	needGit(t)
	s := seed(t)
	for n := 0; n < invariantTrees; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			r := treeRand(t, s, n)
			uniq := 0
			next := func() string { uniq++; return fmt.Sprintf("line %d %s", uniq, randLine(r)) }
			root := t.TempDir()
			base := map[string][]string{}
			files := map[string]string{}
			nfiles := 1 + r.Intn(5)
			for i := 0; i < nfiles; i++ {
				name := fmt.Sprintf("%sf %d.txt", dirs[r.Intn(len(dirs))], i)
				nlines := r.Intn(20)
				for j := 0; j < nlines; j++ {
					base[name] = append(base[name], next())
				}
				files[name] = joinLines(base[name])
			}
			commitTree(t, root, files)

			want := diff.LineSet{}
			change := map[string]string{}
			for _, name := range slices.Sorted(maps.Keys(base)) {
				if r.Intn(3) == 0 {
					continue // untouched
				}
				lines := slices.Clone(base[name])
				for dels := r.Intn(3); dels > 0 && len(lines) > 0; dels-- {
					i := r.Intn(len(lines))
					lines = slices.Delete(lines, i, i+1)
				}
				inserted := make([]bool, len(lines))
				ins := 1 + r.Intn(5)
				for k := 0; k < ins; k++ {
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
			if r.Intn(2) == 0 {
				name := dirs[r.Intn(len(dirs))] + "untracked é.txt"
				nlines := 1 + r.Intn(5)
				var lines []string
				want[name] = map[int]bool{}
				for i := 1; i <= nlines; i++ {
					lines = append(lines, next())
					want[name][i] = true
				}
				change[name] = joinLines(lines)
				if r.Intn(2) == 0 {
					change[name] = strings.TrimSuffix(change[name], "\n")
				}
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

func joinLines(lines []string) string { return strings.Join(lines, "\n") + "\n" }
