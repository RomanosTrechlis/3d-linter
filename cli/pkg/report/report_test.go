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
