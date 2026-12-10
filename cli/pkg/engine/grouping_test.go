package engine

import (
	"reflect"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/diff"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// A Pack hands over grouped Findings; diff-only mode narrows their locations.

func loc(line, col int, match string) Location {
	return Location{Line: line, Col: col, Match: match}
}

// group builds a grouped Finding: its anchor is the first location.
func group(file string, locs ...Location) Finding {
	return Finding{File: file, Line: locs[0].Line, Col: locs[0].Col, Match: locs[0].Match,
		Use: "store", Rule: "fake", Locations: locs}
}

func equalFindings(t *testing.T, name string, got, want []Finding) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
	}
}

// Only changed lines stay, the anchor moves to the first of them, and the
// order follows the new anchor. Findings and suppressed Findings alike.
func TestRunDiffNarrowsLocationsAndMovesTheAnchor(t *testing.T) {
	early := group("a.go",
		loc(1, 4, "container"), // unchanged
		loc(9, 2, "containers"),
		loc(9, 20, "container"), // same changed line: both stay
		loc(12, 1, "containerRef"),
	)
	other := group("a.go", loc(5, 3, "repository"))
	sup := group("a.go", loc(2, 1, "container"), loc(5, 30, "Container"))
	res := Run(&scan.Model{}, diff.LineSet{"a.go": {5: true, 9: true, 12: true}}, []Pack{fakePack{
		findings:   []Finding{early, other},
		suppressed: []Finding{sup},
	}})
	equalFindings(t, "findings", res.Findings, []Finding{
		other,
		group("a.go", loc(9, 2, "containers"), loc(9, 20, "container"), loc(12, 1, "containerRef")),
	})
	equalFindings(t, "suppressed", res.Suppressed, []Finding{group("a.go", loc(5, 30, "Container"))})
}

// A group with no changed line disappears; changed lines are per file.
func TestRunDiffDropsGroupWithoutChangedLines(t *testing.T) {
	gone := group("a.go", loc(1, 1, "container"), loc(2, 1, "container"))
	kept := group("b.go", loc(1, 1, "container"), loc(2, 1, "container"))
	res := Run(&scan.Model{}, diff.LineSet{"b.go": {2: true}}, []Pack{fakePack{
		findings:   []Finding{gone, kept},
		suppressed: []Finding{gone},
	}})
	equalFindings(t, "findings", res.Findings, []Finding{group("b.go", loc(2, 1, "container"))})
	if len(res.Suppressed) != 0 {
		t.Errorf("suppressed = %+v, want none", res.Suppressed)
	}
}

// Note and Justification follow the kept locations, like the anchor: an
// unchanged line's reason or note must not show.
func TestRunDiffTakesNoteAndJustificationFromKeptLocations(t *testing.T) {
	old := Location{Line: 1, Col: 1, Match: "container", Note: "old note", Justification: "old reason"}
	bare := Location{Line: 2, Col: 1, Match: "container"}
	added := Location{Line: 3, Col: 1, Match: "container", Note: "new note", Justification: "new reason"}
	pack := fakePack{findings: []Finding{{File: "a.go", Locations: []Location{old, bare, added}}}}
	for _, c := range []struct {
		changed             map[int]bool
		note, justification string
	}{
		{map[int]bool{2: true}, "", ""},
		{map[int]bool{3: true}, "new note", "new reason"},
		{map[int]bool{2: true, 3: true}, "new note", ""},
	} {
		got := Run(&scan.Model{}, diff.LineSet{"a.go": c.changed}, []Pack{pack}).Findings
		if len(got) != 1 || got[0].Note != c.note || got[0].Justification != c.justification {
			t.Errorf("changed %v: %+v, want note %q, justification %q", c.changed, got, c.note, c.justification)
		}
	}
}

// N1: narrowing is stable, and does not alter what the Pack handed over.
func TestRunDiffIsRepeatable(t *testing.T) {
	pack := fakePack{findings: []Finding{group("a.go",
		loc(1, 1, "container"), loc(2, 1, "containers"), loc(3, 1, "Container"))}}
	changed := diff.LineSet{"a.go": {2: true, 3: true}}
	first := Run(&scan.Model{}, changed, []Pack{pack})
	equalFindings(t, "second run", Run(&scan.Model{}, changed, []Pack{pack}).Findings, first.Findings)
	equalFindings(t, "full run afterwards", Run(&scan.Model{}, nil, []Pack{pack}).Findings, []Finding{group("a.go",
		loc(1, 1, "container"), loc(2, 1, "containers"), loc(3, 1, "Container"))})
	equalFindings(t, "narrowed", first.Findings, []Finding{group("a.go",
		loc(2, 1, "containers"), loc(3, 1, "Container"))})
}
