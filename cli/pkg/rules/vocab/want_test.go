package vocab

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// wantRe matches an expected-Findings annotation: want "match" ["match" ...];
// quoteRe pulls the matches out of it.
var (
	wantRe  = regexp.MustCompile(`\bwant((?:\s+"[^"]*")+)`)
	quoteRe = regexp.MustCompile(`"([^"]*)"`)
)

// TestWantFixtures scans testdata/want with its own glossary and checks, line
// by line, that the Findings are exactly the ones the `want` annotations
// list. Adding a case is adding a fixture line.
func TestWantFixtures(t *testing.T) {
	src := filepath.Join("testdata", "want")
	root := t.TempDir()
	want := map[string][]string{} // "file:line" → expected matches, sorted
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		rel = filepath.ToSlash(rel)
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			for _, m := range wantRe.FindAllStringSubmatchIndex(line, -1) {
				key := fmt.Sprintf("%s:%d", rel, i+1)
				for _, q := range quoteRe.FindAllStringSubmatch(line[m[2]:m[3]], -1) {
					want[key] = append(want[key], q[1])
				}
				// Blank, not delete: the annotation must not produce Findings
				// itself, and columns must not shift.
				line = line[:m[0]] + strings.Repeat(" ", m[1]-m[0]) + line[m[1]:]
			}
			lines[i] = line
		}
		dst := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, []byte(strings.Join(lines, "\n")), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(want) == 0 {
		t.Fatal("no want annotations found — fixture tree missing?")
	}

	gs, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	m, err := scan.Walk(root, scan.Options{})
	if err != nil {
		t.Fatal(err)
	}
	findings, _ := New(gs).Check(m)
	got := map[string][]string{}
	for _, f := range findings {
		if len(f.Locations) == 0 || (engine.Location{Line: f.Line, Col: f.Col, Match: f.Match}) != f.Locations[0] {
			t.Errorf("%s:%d: anchor %q is not the first of its locations %+v", f.File, f.Line, f.Match, f.Locations)
		}
		for _, l := range f.Locations {
			key := fmt.Sprintf("%s:%d", f.File, l.Line)
			got[key] = append(got[key], l.Match)
		}
	}

	keys := map[string]bool{}
	for k, v := range want {
		slices.Sort(v)
		keys[k] = true
	}
	for k, v := range got {
		slices.Sort(v)
		keys[k] = true
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if !slices.Equal(want[k], got[k]) {
			t.Errorf("%s: want %q, got %q", k, want[k], got[k])
		}
	}
}
