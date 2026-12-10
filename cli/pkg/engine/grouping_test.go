package engine

import (
	"reflect"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/diff"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// A Pack hands over grouped Findings; diff-only mode narrows their locations.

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
		Location{1, 4, "container"}, // unchanged
		Location{9, 2, "containers"},
		Location{9, 20, "container"}, // same changed line: both stay
		Location{12, 1, "containerRef"},
	)
	other := group("a.go", Location{5, 3, "repository"})
	sup := group("a.go", Location{2, 1, "container"}, Location{5, 30, "Container"})
	res := Run(&scan.Model{}, diff.LineSet{"a.go": {5: true, 9: true, 12: true}}, []Pack{fakePack{
		findings:   []Finding{early, other},
		suppressed: []Finding{sup},
	}})
	equalFindings(t, "findings", res.Findings, []Finding{
		other,
		group("a.go", Location{9, 2, "containers"}, Location{9, 20, "container"}, Location{12, 1, "containerRef"}),
	})
	equalFindings(t, "suppressed", res.Suppressed, []Finding{group("a.go", Location{5, 30, "Container"})})
}

// A group with no changed line disappears; changed lines are per file.
func TestRunDiffDropsGroupWithoutChangedLines(t *testing.T) {
	gone := group("a.go", Location{1, 1, "container"}, Location{2, 1, "container"})
	kept := group("b.go", Location{1, 1, "container"}, Location{2, 1, "container"})
	res := Run(&scan.Model{}, diff.LineSet{"b.go": {2: true}}, []Pack{fakePack{
		findings:   []Finding{gone, kept},
		suppressed: []Finding{gone},
	}})
	equalFindings(t, "findings", res.Findings, []Finding{group("b.go", Location{2, 1, "container"})})
	if len(res.Suppressed) != 0 {
		t.Errorf("suppressed = %+v, want none", res.Suppressed)
	}
}

// N1: narrowing is stable, and does not alter what the Pack handed over.
func TestRunDiffIsRepeatable(t *testing.T) {
	pack := fakePack{findings: []Finding{group("a.go",
		Location{1, 1, "container"}, Location{2, 1, "containers"}, Location{3, 1, "Container"})}}
	changed := diff.LineSet{"a.go": {2: true, 3: true}}
	first := Run(&scan.Model{}, changed, []Pack{pack})
	equalFindings(t, "second run", Run(&scan.Model{}, changed, []Pack{pack}).Findings, first.Findings)
	equalFindings(t, "full run afterwards", Run(&scan.Model{}, nil, []Pack{pack}).Findings, []Finding{group("a.go",
		Location{1, 1, "container"}, Location{2, 1, "containers"}, Location{3, 1, "Container"})})
	equalFindings(t, "narrowed", first.Findings, []Finding{group("a.go",
		Location{2, 1, "containers"}, Location{3, 1, "Container"})})
}
