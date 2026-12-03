package report

import (
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
)

// Added to kill mutants that survived `gremlins unleash` (issue #8).

func TestSuppressedCountOnlyWhenNonZero(t *testing.T) {
	one := []engine.Finding{{File: "a.go", Line: 1, Col: 1, Match: "user", Use: "practitioner", Rule: "vocab"}}
	for _, c := range []struct {
		name      string
		res       engine.Result
		want, not string
	}{
		{"clean, none suppressed", engine.Result{}, "No findings.\n", "suppressed"},
		{"findings, none suppressed", engine.Result{Findings: one}, "1 finding(s)\n", "suppressed"},
		{"findings and suppressed", engine.Result{Findings: one, Suppressed: one}, "1 finding(s), 1 suppressed\n", ""},
	} {
		got := render(t, "text", c.res)
		if !strings.HasSuffix(got, c.want) || (c.not != "" && strings.Contains(got, c.not)) {
			t.Errorf("%s: got %q, want suffix %q without %q", c.name, got, c.want, c.not)
		}
	}
}

// A rule with no registered description falls back to its id rather than an
// empty shortDescription, which SARIF viewers render as a blank rule.
func TestSarifRuleDescriptionFallback(t *testing.T) {
	out := render(t, "sarif", engine.Result{Findings: []engine.Finding{
		{File: "a.go", Line: 1, Col: 1, Rule: "vocab"},
		{File: "a.go", Line: 2, Col: 1, Rule: "naming"},
	}})
	if !strings.Contains(out, `"text": "naming"`) || !strings.Contains(out, ruleDescriptions["vocab"]) {
		t.Errorf("rule descriptions wrong:\n%s", out)
	}
}
