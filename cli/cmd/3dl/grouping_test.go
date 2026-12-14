package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/report"
)

// JSON gains `locations`; file/line/col/match stay and mean the anchor; counts
// count Findings.
func TestJSONCarriesLocations(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, ".glossary.yml", avoidUser)
	put(t, dir, "a.go", "// user\n"+
		"var users int\n"+
		"type user int // 3dl:allow user -- legacy API field\n"+
		"type userID int // 3dl:allow user -- legacy API field\n")

	res, err := run(dir, runOpts{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := report.Render(&buf, "json", res); err != nil {
		t.Fatal(err)
	}
	var got any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var want any
	if err := json.Unmarshal([]byte(`{
		"findings": [{"file": "a.go", "line": 1, "col": 4, "match": "user", "use": "practitioner", "rule": "vocab",
			"locations": [{"line": 1, "col": 4, "match": "user"}, {"line": 2, "col": 5, "match": "users"}]}],
		"suppressed": [{"file": "a.go", "line": 3, "col": 6, "match": "user", "use": "practitioner", "rule": "vocab",
			"suppress_reason": "legacy API field",
			"locations": [{"line": 3, "col": 6, "match": "user", "suppress_reason": "legacy API field"},
				{"line": 4, "col": 6, "match": "user", "suppress_reason": "legacy API field"}]}],
		"counts": {"findings": 1, "suppressed": 1}
	}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("json:\n%s", buf.String())
	}
}

// Diff-only mode groups only the changed lines: a pre-existing occurrence is
// neither flagged nor listed, and a file whose occurrences are all old is clean.
func TestDiffOnlyGroupsChangedLines(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	put(t, dir, ".glossary.yml", avoidUser)
	put(t, dir, "a.go", "// ok\n// user\n// ok\n")
	put(t, dir, "b.go", "// user\n")
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-qm", "base")
	put(t, dir, "a.go", "// ok\n// user\n// ok\n// users\nvar userID int\n")
	put(t, dir, "b.go", "// user\n// ok\n")

	res, err := run(dir, runOpts{base: "HEAD"})
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.Finding{{
		File: "a.go", Line: 4, Col: 4, Match: "users", Use: "practitioner", Rule: "vocab",
		Locations: []engine.Location{{Line: 4, Col: 4, Match: "users"}, {Line: 5, Col: 5, Match: "user"}},
	}}
	if !reflect.DeepEqual(res.Findings, want) {
		t.Errorf("diff-only findings:\n got %+v\nwant %+v", res.Findings, want)
	}
}
