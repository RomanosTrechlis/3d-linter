package report

import (
	"encoding/json"
	"reflect"
	"strconv"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
)

// A grouped Finding renders once, at its anchor (issue #37).

const (
	msg  = `"user" is on the avoid list — use "practitioner"`
	note = "suppression ignored — a reason is required: 3dl:allow user -- why"
)

func group(locs ...engine.Location) engine.Finding {
	for i := range locs {
		locs[i].Match = "user"
	}
	f := engine.Finding{File: "a.go", Use: "practitioner", Rule: "vocab", Locations: locs}
	f.FromLocations()
	return f
}

// onLines is one occurrence on each line, at column 4.
func onLines(lines ...int) []engine.Location {
	var locs []engine.Location
	for _, l := range lines {
		locs = append(locs, engine.Location{Line: l, Col: 4})
	}
	return locs
}

// text is the anchor entry followed by the other lines; the summary counts
// Findings. github carries the same message and list.
func TestTextAndGithubListOtherLines(t *testing.T) {
	noted := onLines(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15)
	noted[13].Note = note // line 14, past the list's limit
	for _, c := range []struct {
		name  string
		locs  []engine.Location
		notes string // after the message
		also  string // after the rule
	}{
		{"other lines", onLines(47, 48, 49, 51), "", " (also 48, 49, 51)"},
		{
			"a line is listed once, the anchor's line never",
			[]engine.Location{{Line: 3, Col: 4}, {Line: 3, Col: 9}, {Line: 5, Col: 4}, {Line: 5, Col: 9}},
			"", " (also 5)",
		},
		{"all on the anchor's line", []engine.Location{{Line: 3, Col: 4}, {Line: 3, Col: 9}}, "", ""},
		{"ten other lines", onLines(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11), "",
			" (also 2, 3, 4, 5, 6, 7, 8, 9, 10, 11)"},
		{"eleven other lines", onLines(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12), "",
			" (also 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, …)"},
		{"the limit counts lines, not occurrences",
			append([]engine.Location{{Line: 1, Col: 4}, {Line: 2, Col: 1}}, onLines(2, 3, 4, 5, 6, 7, 8, 9, 10, 11)...), "",
			" (also 2, 3, 4, 5, 6, 7, 8, 9, 10, 11)"},
		{
			"note on another line",
			[]engine.Location{{Line: 3, Col: 4}, {Line: 6, Col: 4, Note: note}, {Line: 6, Col: 9, Note: note}},
			" [line 6: " + note + "]", " (also 6)",
		},
		{
			"notes on the anchor's line and another",
			[]engine.Location{{Line: 3, Col: 4, Note: note}, {Line: 3, Col: 9, Note: note}, {Line: 6, Col: 4, Note: note}, {Line: 8, Col: 4, Note: note}},
			" [" + note + "] [line 6: " + note + "] [line 8: " + note + "]", " (also 6, 8)",
		},
		{"a note on a later occurrence of the anchor's line",
			[]engine.Location{{Line: 3, Col: 4}, {Line: 3, Col: 9, Note: note}},
			" [" + note + "]", ""},
		{"a noted line past the limit is still named", noted,
			" [line 14: " + note + "]", " (also 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, …)"},
	} {
		first := c.locs[0]
		res := engine.Result{Findings: []engine.Finding{group(c.locs...)}}

		want := "a.go:" + strconv.Itoa(first.Line) + ":" + strconv.Itoa(first.Col) + ": " + msg + c.notes + " [vocab]" + c.also + "\n1 finding(s)\n"
		if got := render(t, "text", res); got != want {
			t.Errorf("%s, text:\n got %q\nwant %q", c.name, got, want)
		}
		want = "::error file=a.go,line=" + strconv.Itoa(first.Line) + ",col=" + strconv.Itoa(first.Col) + ",title=3D-Linter (vocab)::" + msg + c.notes + c.also + "\n1 finding(s)\n"
		if got := render(t, "github", res); got != want {
			t.Errorf("%s, github:\n got %q\nwant %q", c.name, got, want)
		}
	}
}

// A % or newline in the reason or in another line's note must not corrupt or
// split the one annotation.
func TestGithubEscapingOfAGroup(t *testing.T) {
	f := group(engine.Location{Line: 1, Col: 2}, engine.Location{Line: 7, Col: 2, Note: "50%\r\nof it"})
	f.Reason = "100%\nsure"
	got := render(t, "github", engine.Result{Findings: []engine.Finding{f}})
	want := "::error file=a.go,line=1,col=2,title=3D-Linter (vocab)::" + msg +
		": 100%25%0Asure [line 7: 50%25%0D%0Aof it] (also 7)\n1 finding(s)\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

type loc struct {
	ID               int
	PhysicalLocation struct {
		ArtifactLocation struct{ URI string }
		Region           struct{ StartLine, StartColumn int }
	}
	Message struct{ Text string }
}

type result struct {
	Message          struct{ Text string }
	Locations        []loc
	RelatedLocations []loc
	Suppressions     []struct{ Kind, Justification string }
}

func sarifResults(t *testing.T, res engine.Result) []result {
	t.Helper()
	var doc struct{ Runs []struct{ Results []result } }
	if err := json.Unmarshal([]byte(render(t, "sarif", res)), &doc); err != nil || len(doc.Runs) != 1 {
		t.Fatalf("sarif: %v", err)
	}
	return doc.Runs[0].Results
}

// where renders locations as "[#id ]uri:line:col" plus the location's own
// message.
func where(ls []loc) []string {
	var out []string
	for _, l := range ls {
		p := l.PhysicalLocation
		s := p.ArtifactLocation.URI + ":" + strconv.Itoa(p.Region.StartLine) + ":" + strconv.Itoa(p.Region.StartColumn)
		if l.ID != 0 {
			s = "#" + strconv.Itoa(l.ID) + " " + s
		}
		if l.Message.Text != "" {
			s += " " + l.Message.Text
		}
		out = append(out, s)
	}
	return out
}

// One result per Finding: the anchor in locations, every other occurrence in
// relatedLocations with ids 1..n in location order, each note on its own
// location. Code scanning shows a related location only when the message links
// to it, so the message ends with the text format's line list as links.
func TestSarifRelatedLocations(t *testing.T) {
	f := group(engine.Location{Line: 3, Col: 4}, engine.Location{Line: 3, Col: 9},
		engine.Location{Line: 6, Col: 2, Note: note}, engine.Location{Line: 6, Col: 9, Note: note},
		engine.Location{Line: 8, Col: 4})
	long := group(onLines(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13)...)
	anchorNoted := group(engine.Location{Line: 1, Col: 4, Note: note}, engine.Location{Line: 2, Col: 4})
	oneLine := group(engine.Location{Line: 3, Col: 4}, engine.Location{Line: 3, Col: 9})
	got := sarifResults(t, engine.Result{Findings: []engine.Finding{f, long, anchorNoted, oneLine}})
	if len(got) != 4 {
		t.Fatalf("want one result per Finding, got %d", len(got))
	}
	if want := []string{"a.go:3:4"}; !reflect.DeepEqual(where(got[0].Locations), want) {
		t.Errorf("locations = %q, want %q", where(got[0].Locations), want)
	}
	want := []string{"#1 a.go:3:9", "#2 a.go:6:2 " + note, "#3 a.go:6:9 " + note, "#4 a.go:8:4"}
	if !reflect.DeepEqual(where(got[0].RelatedLocations), want) {
		t.Errorf("relatedLocations = %q, want %q", where(got[0].RelatedLocations), want)
	}
	for i, want := range []string{
		// a line is linked once, to its first occurrence
		msg + " [line 6: " + note + "] (also [6](2), [8](4))",
		msg + " (also [2](1), [3](2), [4](3), [5](4), [6](5), [7](6), [8](7), [9](8), [10](9), [11](10), …)",
		msg + " [" + note + "] (also [2](1))",
		msg, // nothing to link: no other line
	} {
		if got[i].Message.Text != want {
			t.Errorf("result %d message:\n got %q\nwant %q", i, got[i].Message.Text, want)
		}
	}
	if want := []string{"#1 a.go:3:9"}; !reflect.DeepEqual(where(got[3].RelatedLocations), want) {
		t.Errorf("same line: relatedLocations = %q, want %q", where(got[3].RelatedLocations), want)
	}
}

// The message's line list is shortened; relatedLocations is not. GitHub itself
// shows at most 100 related locations per result, but the file carries them all.
func TestSarifRelatedLocationsAreNotCapped(t *testing.T) {
	var lines []int
	for l := range 102 {
		lines = append(lines, l+1)
	}
	got := sarifResults(t, engine.Result{Findings: []engine.Finding{group(onLines(lines...)...)}})
	if n := len(got[0].RelatedLocations); n != 101 {
		t.Fatalf("relatedLocations = %d, want 101", n)
	}
	if last := got[0].RelatedLocations[100]; last.ID != 101 || last.PhysicalLocation.Region.StartLine != 102 {
		t.Errorf("last related location = %+v", last)
	}
}

// A suppressed group renders the same way, with one suppression per distinct
// reason, in location order.
func TestSarifSuppressedGroup(t *testing.T) {
	f := group(
		engine.Location{Line: 1, Col: 4, Justification: "legacy API field"},
		engine.Location{Line: 2, Col: 4, Justification: "external schema"},
		engine.Location{Line: 3, Col: 4, Justification: "legacy API field"},
		engine.Location{Line: 4, Col: 4, Justification: "a quote"},
	)
	got := sarifResults(t, engine.Result{Suppressed: []engine.Finding{f}})
	if len(got) != 1 {
		t.Fatalf("want one result, got %d", len(got))
	}
	if want := msg + " (also [2](1), [3](2), [4](3))"; got[0].Message.Text != want {
		t.Errorf("message = %q, want %q", got[0].Message.Text, want)
	}
	if want := []string{"#1 a.go:2:4", "#2 a.go:3:4", "#3 a.go:4:4"}; !reflect.DeepEqual(where(got[0].RelatedLocations), want) {
		t.Errorf("relatedLocations = %q, want %q", where(got[0].RelatedLocations), want)
	}
	var reasons []string
	for _, s := range got[0].Suppressions {
		reasons = append(reasons, s.Kind+": "+s.Justification)
	}
	want := []string{"inSource: legacy API field", "inSource: external schema", "inSource: a quote"}
	if !reflect.DeepEqual(reasons, want) {
		t.Errorf("suppressions = %q, want %q", reasons, want)
	}
}

// A one-location Finding renders as it did before Locations existed. The golden
// files lock the literal bytes.
func TestSingleLocationUnchanged(t *testing.T) {
	grouped := group(engine.Location{Line: 3, Col: 4, Note: note})
	bare := grouped
	bare.Locations = nil
	sup := group(engine.Location{Line: 5, Col: 4, Justification: "api field"})
	bareSup := sup
	bareSup.Locations = nil
	for _, format := range []string{"text", "github", "sarif"} {
		got := render(t, format, engine.Result{Findings: []engine.Finding{grouped}, Suppressed: []engine.Finding{sup}})
		want := render(t, format, engine.Result{Findings: []engine.Finding{bare}, Suppressed: []engine.Finding{bareSup}})
		if got != want {
			t.Errorf("%s:\n got %q\nwant %q", format, got, want)
		}
	}
}

// N1: the same input gives the same bytes (no map order in the output).
func TestGroupedRenderIsDeterministic(t *testing.T) {
	var locs []engine.Location
	for i, why := range []string{"e", "d", "c", "b", "a"} {
		locs = append(locs, engine.Location{Line: i + 1, Col: 1, Justification: why, Note: why})
	}
	res := engine.Result{Findings: []engine.Finding{group(locs...)}, Suppressed: []engine.Finding{group(locs...)}}
	for _, format := range Formats {
		first := render(t, format, res)
		for range 30 {
			if got := render(t, format, res); got != first {
				t.Fatalf("%s differs between runs:\n%s\n%s", format, first, got)
			}
		}
	}
}
