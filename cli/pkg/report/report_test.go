package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
)

func render(t *testing.T, format string, res engine.Result) string {
	t.Helper()
	var b bytes.Buffer
	if err := Render(&b, format, res); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// A path or message containing , : % or a newline would otherwise corrupt the
// workflow command, and with it the PR annotation.
func TestGithubEscaping(t *testing.T) {
	res := engine.Result{Findings: []engine.Finding{{
		File: "dir/a,b:c%.go", Line: 3, Col: 4, Match: "x", Use: "y",
		Reason: "first line\nsecond 100%", Rule: "vocab",
	}}}
	out := render(t, "github", res)
	if !strings.Contains(out, "file=dir/a%2Cb%3Ac%25.go,") {
		t.Errorf("file property not escaped: %q", out)
	}
	if !strings.Contains(out, "first line%0Asecond 100%25") {
		t.Errorf("message not escaped: %q", out)
	}
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 2 { // annotation + summary
		t.Errorf("a raw newline split the annotation: %q", lines)
	}
}

func TestSarifShapeAndSuppressions(t *testing.T) {
	res := engine.Result{
		Findings:   []engine.Finding{{File: "a.go", Line: 1, Col: 2, Match: "user", Use: "practitioner", Rule: "vocab"}},
		Suppressed: []engine.Finding{{File: "b.go", Line: 3, Col: 4, Match: "user", Use: "practitioner", Rule: "vocab", Justification: "api field"}},
	}
	var doc struct {
		Version string `json:"version"`
		Runs    []struct {
			Results []struct {
				Level        string `json:"level"`
				Suppressions []struct {
					Kind          string `json:"kind"`
					Justification string `json:"justification"`
				} `json:"suppressions"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal([]byte(render(t, "sarif", res)), &doc); err != nil {
		t.Fatalf("sarif is not valid JSON: %v", err)
	}
	if doc.Version != "2.1.0" || len(doc.Runs) != 1 || len(doc.Runs[0].Results) != 2 {
		t.Fatalf("unexpected sarif shape: %+v", doc)
	}
	active, suppressed := doc.Runs[0].Results[0], doc.Runs[0].Results[1]
	if len(active.Suppressions) != 0 {
		t.Errorf("an active finding must carry no suppressions: %+v", active)
	}
	if len(suppressed.Suppressions) != 1 || suppressed.Suppressions[0].Kind != "inSource" || suppressed.Suppressions[0].Justification != "api field" {
		t.Errorf("suppressed finding lost its justification: %+v", suppressed)
	}
}

// The SARIF schema wants an array of rules, also when nothing was found.
func TestSarifCleanRunHasEmptyRules(t *testing.T) {
	out := render(t, "sarif", engine.Result{})
	if !strings.Contains(out, `"rules": []`) || strings.Contains(out, "null") {
		t.Errorf("clean run must serialize arrays as []: %s", out)
	}
}

// SARIF 3.27.23: suppressions is on every result of a run or on none.
func TestSarifSuppressionsOnEveryResult(t *testing.T) {
	f := engine.Finding{File: "a.go", Line: 1, Col: 2, Match: "user", Use: "practitioner", Rule: "vocab"}
	got := sarifResults(t, engine.Result{Findings: []engine.Finding{f}, Suppressed: []engine.Finding{f}})
	if got[0].Suppressions == nil || len(got[0].Suppressions) != 0 {
		t.Errorf("an active result must carry an empty suppressions array, got %#v", got[0].Suppressions)
	}
}

func TestJSONEmptyResultUsesArraysNotNull(t *testing.T) {
	out := render(t, "json", engine.Result{})
	if strings.Contains(out, "null") {
		t.Errorf("empty result must serialize as [] so consumers can iterate: %s", out)
	}
}

func TestTextAndUnknownFormat(t *testing.T) {
	if got := render(t, "text", engine.Result{Suppressed: []engine.Finding{{}}}); !strings.Contains(got, "No findings.") || !strings.Contains(got, "(1 suppressed)") {
		t.Errorf("clean text output wrong: %q", got)
	}
	err := Render(&bytes.Buffer{}, "yaml", engine.Result{})
	if err == nil || !strings.Contains(err.Error(), "text|json|sarif|github") {
		t.Errorf("unknown format must fail and list the valid ones, got %v", err)
	}
}

// SARIF 3.4.3: artifactLocation.uri is a URI reference, not a raw path (#62).
func TestSarifURIIsPercentEncoded(t *testing.T) {
	for path, want := range map[string]string{
		"dir/a b#c%d.go":   "dir/a%20b%23c%25d.go",
		"ελ/é.go":          "%CE%B5%CE%BB/%C3%A9.go",
		"c:x/y z.go":       "./c:x/y%20z.go", // else "c" reads as a URI scheme
		"c:x":              "./c:x",
		"dir/c:x.go":       "dir/c:x.go",
		"cli/pkg/a_b-c.go": "cli/pkg/a_b-c.go",
	} {
		f := group(engine.Location{Line: 1, Col: 2}, engine.Location{Line: 3, Col: 4})
		f.File = path
		got := sarifResults(t, engine.Result{Findings: []engine.Finding{f}})[0]
		for name, ls := range map[string][]loc{"locations": got.Locations, "relatedLocations": got.RelatedLocations} {
			if len(ls) != 1 || ls[0].PhysicalLocation.ArtifactLocation.URI != want {
				t.Errorf("%q: %s = %q, want uri %q", path, name, where(ls), want)
			}
		}
	}
}

// SARIF 3.11.5 and 3.11.6: braces in a message are placeholders and [text](id)
// is a link, so text from the glossary, the file or a note is escaped. The links
// 3dl writes are not (#63).
func TestSarifMessagesEscapeForeignText(t *testing.T) {
	const raw = `{0} } [x](1) a\b`
	const escaped = `{{0}} }} \[x\](1) a\\b`
	f := group(
		engine.Location{Line: 1, Col: 2, Note: "first " + raw},
		engine.Location{Line: 3, Col: 4, Note: "third " + raw, Justification: raw},
	)
	f.Match, f.Use, f.Reason = `[u]`, `{p}\q`, "why "+raw
	got := sarifResults(t, engine.Result{Suppressed: []engine.Finding{f}})[0]

	// Match and Use are Go-quoted first, as in the other formats. Neither can
	// form a link, so only their braces are escaped.
	want := `"[u]" is on the avoid list — use "{{p}}\\q": why ` + escaped +
		` [first ` + escaped + `] [line 3: third ` + escaped + `] (also [3](1))`
	if got.Message.Text != want {
		t.Errorf("message:\n got %s\nwant %s", got.Message.Text, want)
	}
	if len(got.RelatedLocations) != 1 || got.RelatedLocations[0].Message.Text != "third "+escaped {
		t.Errorf("relatedLocations = %q, want message %q", where(got.RelatedLocations), "third "+escaped)
	}
	// justification is a plain string property, not a message string
	if got.Suppressions[len(got.Suppressions)-1].Justification != raw {
		t.Errorf("justification must stay raw: %+v", got.Suppressions)
	}
	text := render(t, "text", engine.Result{Findings: []engine.Finding{f}})
	if !strings.Contains(text, `"[u]" is on the avoid list — use "{p}\\q": why `+raw+` [first `+raw+`] [line 3: third `+raw+`]`) {
		t.Errorf("text output must not change: %s", text)
	}
}

// SARIF 3.11.6 wants \ [ ] escaped in link text only: a viewer that unescapes
// just links would show the escapes in text that cannot form one (#63).
func TestSarifMessagesKeepBracketsOutsideLinks(t *testing.T) {
	const raw = `C:\tmp [TODO]`
	f := group(
		engine.Location{Line: 1, Col: 2},
		engine.Location{Line: 3, Col: 4, Note: raw},
	)
	f.Reason = raw
	got := sarifResults(t, engine.Result{Findings: []engine.Finding{f}})[0]

	if !strings.Contains(got.Message.Text, ": "+raw+" [line 3: "+raw+"] (also [3](1))") {
		t.Errorf("message = %s", got.Message.Text)
	}
	if len(got.RelatedLocations) != 1 || got.RelatedLocations[0].Message.Text != raw {
		t.Errorf("relatedLocations = %q, want message %q", where(got.RelatedLocations), raw)
	}
}
