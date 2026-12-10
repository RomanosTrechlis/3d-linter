package vocab

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// A Finding is one avoid word in one file (per Term).

const storeGlossary = "terms:\n  - use: store\n    avoid: [container, repository]\n"

type loc = engine.Location

func at(line, col int, match string) loc { return loc{Line: line, Col: col, Match: match} }

// checkTree runs the whole pipeline over files under storeGlossary.
func checkTree(t *testing.T, files map[string]string) engine.Result {
	t.Helper()
	root := t.TempDir()
	files[".glossary.yml"] = storeGlossary
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gs, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	m, err := scan.Walk(root, scan.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return engine.Run(m, nil, []engine.Pack{New(gs)})
}

// position drops the per-line Note and Justification.
func position(l loc) loc { return at(l.Line, l.Col, l.Match) }

type group struct {
	File string
	Locs []loc
}

// groups reduces Findings to what grouping decides, and checks each anchor.
func groups(t *testing.T, fs []engine.Finding) []group {
	t.Helper()
	var out []group
	for _, f := range fs {
		if len(f.Locations) == 0 || at(f.Line, f.Col, f.Match) != position(f.Locations[0]) {
			t.Errorf("anchor %s:%d:%d %q is not the first of its locations %+v", f.File, f.Line, f.Col, f.Match, f.Locations)
		}
		var locs []loc
		for _, l := range f.Locations {
			locs = append(locs, position(l))
		}
		out = append(out, group{f.File, locs})
	}
	return out
}

func equalGroups(t *testing.T, name string, got []engine.Finding, want ...group) {
	t.Helper()
	if g := groups(t, got); !reflect.DeepEqual(g, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", name, g, want)
	}
}

// Plurals, sub-words and casing fold into the avoid word that matched.
func TestPluralsSubWordsAndCasingAreOneFinding(t *testing.T) {
	res := checkTree(t, map[string]string{"a.ts": "// container\n" +
		"const Container = 1\n" +
		"const containers = 2\n" +
		"let containerRef = getContainer()\n"})
	equalGroups(t, "findings", res.Findings, group{"a.ts", []loc{
		at(1, 4, "container"),
		at(2, 7, "Container"),
		at(3, 7, "containers"),
		at(4, 5, "container"),
		at(4, 23, "Container"),
	}})
}

// Two avoid words of one Term are two Findings.
func TestEachAvoidWordIsItsOwnFinding(t *testing.T) {
	res := checkTree(t, map[string]string{"a.md": "container repository\nrepositories containers\n"})
	equalGroups(t, "findings", res.Findings,
		group{"a.md", []loc{at(1, 1, "container"), at(2, 14, "containers")}},
		group{"a.md", []loc{at(1, 11, "repository"), at(2, 1, "repositories")}},
	)
}

func TestEachFileIsItsOwnFinding(t *testing.T) {
	res := checkTree(t, map[string]string{"a.md": "container\ncontainer\n", "b.md": "container\n"})
	equalGroups(t, "findings", res.Findings,
		group{"a.md", []loc{at(1, 1, "container"), at(2, 1, "container")}},
		group{"b.md", []loc{at(1, 1, "container")}},
	)
}

// Locations are ordered by line then column whatever order the tokens come in.
func TestLocationsAreSortedByLineThenColumn(t *testing.T) {
	p := New([]*Glossary{{Terms: []Term{{Use: "store", Avoid: []string{"container"}}}}})
	token := func(text string, line, col int) scan.Token {
		return scan.Token{Text: text, Key: scan.Key(text), Line: line, Col: col}
	}
	findings, _ := p.Check(&scan.Model{Files: []scan.File{{Path: "a.md", Tokens: []scan.Token{
		token("container", 3, 1), token("Container", 1, 20), token("containers", 1, 2),
	}}}})
	equalGroups(t, "findings", findings,
		group{"a.md", []loc{at(1, 2, "containers"), at(1, 20, "Container"), at(3, 1, "container")}})
}

// Suppressions stay per line: the Finding keeps the lines with no allow, and
// the allowed ones become one suppressed Finding.
func TestPartlySuppressedGroup(t *testing.T) {
	res := checkTree(t, map[string]string{"a.go": "x := container // 3dl:allow container -- legacy API\n" +
		"y := container\n" +
		"z := containers\n" +
		"w := container + container // 3dl:allow container -- generated name\n" +
		"v := containerRef\n"})
	equalGroups(t, "findings", res.Findings,
		group{"a.go", []loc{at(2, 6, "container"), at(3, 6, "containers"), at(5, 6, "container")}})
	equalGroups(t, "suppressed", res.Suppressed,
		group{"a.go", []loc{at(1, 6, "container"), at(4, 6, "container"), at(4, 18, "container")}})
	if len(res.Suppressed) == 1 && res.Suppressed[0].Justification != "legacy API" {
		t.Errorf("justification = %q, want the anchor's", res.Suppressed[0].Justification)
	}
}

func TestFullySuppressedGroupIsNoFinding(t *testing.T) {
	res := checkTree(t, map[string]string{"a.go": "x := container // 3dl:allow container -- legacy API\n" +
		"y := containers // 3dl:allow container -- legacy API\n"})
	equalGroups(t, "findings", res.Findings)
	equalGroups(t, "suppressed", res.Suppressed,
		group{"a.go", []loc{at(1, 6, "container"), at(2, 6, "containers")}})
}

// A reasonless allow does not suppress, and grouping must not lose the note
// that says so when it sits below the anchor.
func TestReasonlessAllowBelowTheAnchorKeepsItsNote(t *testing.T) {
	res := checkTree(t, map[string]string{"a.go": "x := container\ny := container // 3dl:allow container\n"})
	equalGroups(t, "findings", res.Findings,
		group{"a.go", []loc{at(1, 6, "container"), at(2, 6, "container")}})
	if len(res.Findings) == 0 || !strings.Contains(res.Findings[0].Note, "a reason is required") {
		t.Errorf("the ignored suppression is not reported: %+v", res.Findings)
	}
}

// Suppressions stay per line: each location keeps its own reason or note.
func TestEachLocationKeepsItsReasonOrNote(t *testing.T) {
	res := checkTree(t, map[string]string{"a.go": "x := container // 3dl:allow container -- legacy API\n" +
		"y := container // 3dl:allow container -- generated name\n" +
		"z := container // 3dl:allow container\n" +
		"w := container\n"})
	var got []string
	for _, fs := range [][]engine.Finding{res.Findings, res.Suppressed} {
		for _, f := range fs {
			for _, l := range f.Locations {
				got = append(got, fmt.Sprintf("%d %q %t", l.Line, l.Justification, l.Note != ""))
			}
		}
	}
	want := []string{`3 "" true`, `4 "" false`, `1 "legacy API" false`, `2 "generated name" false`}
	if !slices.Equal(got, want) {
		t.Errorf("locations = %q, want %q", got, want)
	}
}

// A sub-word and its whole identifier are one occurrence.
func TestOneLocationPerColumn(t *testing.T) {
	res := checkTree(t, map[string]string{"a.go": "var containerS, container_s int\n"})
	equalGroups(t, "findings", res.Findings,
		group{"a.go", []loc{at(1, 5, "containerS"), at(1, 17, "container_s")}})
}

// N1: grouping must not leak map order into the output.
func TestGroupedOutputIsStable(t *testing.T) {
	files := map[string]string{
		"a.md": "container repository container\n",
		"b.md": "repository\ncontainer\nrepository\n",
		"c.go": "x := container // 3dl:allow container -- legacy API\ny := repository\n",
	}
	first := checkTree(t, files)
	var anchors []string
	for _, f := range first.Findings {
		anchors = append(anchors, f.File+" "+f.Match)
	}
	if want := []string{"a.md container", "a.md repository", "b.md repository", "b.md container", "c.go repository"}; !slices.Equal(anchors, want) {
		t.Errorf("findings = %q, want %q", anchors, want)
	}
	for range 20 {
		if again := checkTree(t, files); !reflect.DeepEqual(again, first) {
			t.Fatalf("not deterministic:\n %+v\n %+v", first, again)
		}
	}
}
