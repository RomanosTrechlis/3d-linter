package engine

import (
	"fmt"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/diff"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

type fakePack struct{ findings, suppressed []Finding }

func (fakePack) Name() string { return "fake" }
func (p fakePack) Check(*scan.Model) ([]Finding, []Finding) {
	return p.findings, p.suppressed
}

func at(file string, line, col int) Finding {
	return Finding{File: file, Line: line, Col: col, Match: "m", Locations: []Location{loc(line, col, "m")}}
}

func where(fs []Finding) string {
	var parts []string
	for _, f := range fs {
		parts = append(parts, fmt.Sprintf("%s:%d:%d", f.File, f.Line, f.Col))
	}
	return strings.Join(parts, " ")
}

// N1: output order must not depend on the order a pack happened to emit.
func TestRunSortsDeterministically(t *testing.T) {
	in := []Finding{at("b.go", 1, 1), at("a.go", 9, 1), at("a.go", 2, 5), at("a.go", 2, 1)}
	res := Run(&scan.Model{}, nil, []Pack{fakePack{findings: in}})
	if got, want := where(res.Findings), "a.go:2:1 a.go:2:5 a.go:9:1 b.go:1:1"; got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}

func TestRunDiffOnlyFiltersFindingsAndSuppressed(t *testing.T) {
	pack := fakePack{
		findings:   []Finding{at("a.go", 2, 1), at("a.go", 3, 1), at("b.go", 2, 1)},
		suppressed: []Finding{at("a.go", 2, 9), at("a.go", 3, 9)},
	}
	res := Run(&scan.Model{}, diff.LineSet{"a.go": {2: true}}, []Pack{pack})
	if got := where(res.Findings); got != "a.go:2:1" {
		t.Errorf("findings = %q, want only a.go line 2", got)
	}
	if got := where(res.Suppressed); got != "a.go:2:9" {
		t.Errorf("suppressed = %q, want only a.go line 2 (suppression counts follow the diff too)", got)
	}
}

// nil means "no diff requested" (gate everything); an EMPTY set means "diff
// requested, nothing changed" and must gate nothing — never degrade to a full scan.
func TestRunEmptyDiffGatesNothing(t *testing.T) {
	pack := fakePack{findings: []Finding{at("a.go", 1, 1)}}
	if res := Run(&scan.Model{}, diff.LineSet{}, []Pack{pack}); len(res.Findings) != 0 {
		t.Errorf("empty diff produced findings: %+v", res.Findings)
	}
	if res := Run(&scan.Model{}, nil, []Pack{pack}); len(res.Findings) != 1 {
		t.Errorf("nil diff must not filter: %+v", res.Findings)
	}
}

func TestMessage(t *testing.T) {
	f := Finding{Match: "User", Use: "practitioner", Reason: "too generic", Note: "reason required"}
	want := `"User" is on the avoid list — use "practitioner": too generic [reason required]`
	if got := f.Message(); got != want {
		t.Errorf("Message() = %q, want %q", got, want)
	}
	if got := (Finding{Match: "x", Use: "y"}).Message(); strings.ContainsAny(got, ":[") {
		t.Errorf("reasonless, noteless message should have no trailing clauses: %q", got)
	}
}
