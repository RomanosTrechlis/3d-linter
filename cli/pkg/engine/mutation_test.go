package engine

import (
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// Added to kill mutants that survived `gremlins unleash` (issue #8): the
// Match/Use tie-breaks were never exercised, so output order for two hits at
// the same position was unchecked (N1).
func TestRunSortTieBreaks(t *testing.T) {
	f := func(match, use string) Finding { return Finding{File: "a.go", Line: 1, Col: 1, Match: match, Use: use} }
	in := []Finding{f("b", "x"), f("a", "z"), f("a", "y")}
	res := Run(&scan.Model{}, nil, []Pack{fakePack{findings: in}})
	var got string
	for _, r := range res.Findings {
		got += r.Match + r.Use + " "
	}
	if want := "ay az bx "; got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}
