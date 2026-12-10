package vocab

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// checkTree writes files under a temp root, then discovers, scans and checks it.
// It also returns the root glossary.
func checkAllowTree(t *testing.T, files map[string]string) (findings, suppressed []engine.Finding, g *Glossary) {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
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
	findings, suppressed = New(gs).Check(m)
	return findings, suppressed, gs[0]
}

// places renders Findings as sorted "file:line:match".
func places(fs []engine.Finding) []string {
	var s []string
	for _, f := range fs {
		for _, l := range f.Locations { // every occurrence, not just the anchor (#36)
			s = append(s, fmt.Sprintf("%s:%d:%s", f.File, l.Line, l.Match))
		}
	}
	slices.Sort(s)
	return s
}

const hookGlossary = `terms:
  - use: hook
    avoid: [callback]
    allow: ["callback function"]
`

// An avoid word inside an allowed phrase is not a suppression either, whatever
// the inline 3dl:allow on its line says.
func TestAllowedPhraseIsNotASuppression(t *testing.T) {
	findings, suppressed, _ := checkAllowTree(t, map[string]string{
		".glossary.yml": hookGlossary,
		"a.go": "// a callback function. 3dl:allow callback -- upstream name\n" +
			"// a callback function. 3dl:allow callback\n" +
			"// a callback. 3dl:allow callback -- upstream name\n",
	})
	if len(findings) != 0 {
		t.Errorf("findings = %+v, want none", findings)
	}
	if got, want := places(suppressed), []string{"a.go:3:callback"}; !slices.Equal(got, want) {
		t.Errorf("suppressed = %q, want %q", got, want)
	}
}

func TestAllowedPhraseKeepsScopes(t *testing.T) {
	findings, _, _ := checkAllowTree(t, map[string]string{
		".glossary.yml": `scope:
  exclude: ["gen/**"]
terms:
  - use: hook
    avoid: [callback]
    allow: ["callback function"]
    scope:
      include: ["**/*.md"]
`,
		"a.md":     "a callback function\na callback\n",
		"b.go":     "// a callback\n", // outside the Term scope
		"gen/c.md": "a callback\n",    // outside the glossary scope
	})
	if got, want := places(findings), []string{"a.md:2:callback"}; !slices.Equal(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
}

// A phrase with none of its Term's avoid words does nothing, so Load says so.
// Case and the trivial plurals of the avoid word count; a substring does not.
func TestAllowedPhraseWithoutAvoidWordWarns(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".glossary.yml")
	body := `terms:
  - use: hook
    avoid: [handler, callback]
    allow: ["Callback Function", "event callbacks", "function pointer", "callbacky function"]
  - use: panic
    avoid: [crash]
    allow: ["crash and burn", "callback function"]
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := Load(path, "")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, w := range [][2]string{{"hook", "function pointer"}, {"hook", "callbacky function"}, {"panic", "callback function"}} {
		want = append(want, fmt.Sprintf("%s: use %q: allow %q contains none of its avoid words", path, w[0], w[1]))
	}
	if !slices.Equal(g.Warnings, want) {
		t.Errorf("warnings = %q, want %q", g.Warnings, want)
	}
}

func TestAllowedPhraseDeterministic(t *testing.T) {
	files := map[string]string{
		".glossary.yml": `terms:
  - use: hook
    avoid: [callback]
    allow: ["callback function", "callback function pointer", "no match", "nor this"]
`,
		"a.md": "a callback function pointer\na callback\n",
		"b.go": "var callbackFunction, callbackCount int\n",
	}
	want := []string{"a.md:2:callback", "b.go:1:callback"}
	var first []string
	for i := range 20 {
		findings, suppressed, g := checkAllowTree(t, files)
		if got := places(findings); !slices.Equal(got, want) || len(suppressed) != 0 {
			t.Fatalf("run %d: findings = %q, suppressed = %+v, want %q only", i, got, suppressed, want)
		}
		// Warnings name a temp path, so compare them without it.
		var warnings []string
		for _, w := range g.Warnings {
			warnings = append(warnings, w[len(g.Path):])
		}
		if i == 0 {
			first = warnings
		}
		if len(warnings) != 2 || !slices.Equal(warnings, first) {
			t.Fatalf("run %d: warnings = %q, want the same two every run (first %q)", i, warnings, first)
		}
	}
}

// Phrases that Load accepts but that cannot do what they say.
func TestAllowedPhraseUselessWarns(t *testing.T) {
	for _, c := range []struct {
		name, terms string
		want        []string // after "<path>: "
	}{
		{"an earlier Term lists the avoid word", `
  - use: hook
    avoid: [callback]
  - use: routine
    avoid: [callback, subroutine]
    allow: ["callback function", "subroutine library"]
`, []string{`use "routine": allow "callback function" does nothing: "hook" lists the same avoid word first; move the phrase there`}},
		{"an earlier Term takes the plural", `
  - use: hook
    avoid: [callback]
  - use: routine
    avoid: [callbacks]
    allow: ["callbacks list"]
`, []string{
			`use "routine": allow "callbacks list" does nothing: "hook" lists the same avoid word first; move the phrase there`,
		}},
		{"the phrase is the avoid word", `
  - use: hook
    avoid: [callback, handler]
    allow: ["call back", "Handlers", "call back function"]
`, []string{
			`use "hook": allow "call back" is the avoid word "callback" itself, so every occurrence is allowed`,
			`use "hook": allow "Handlers" is the avoid word "handler" itself, so every occurrence is allowed`,
		}},
	} {
		path := filepath.Join(t.TempDir(), ".glossary.yml")
		if err := os.WriteFile(path, []byte("terms:"+c.terms), 0o644); err != nil {
			t.Fatal(err)
		}
		g, err := Load(path, "")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, w := range g.Warnings {
			if !strings.Contains(w, "ends in \"s\"") { // the plural-avoid warning
				got = append(got, strings.TrimPrefix(w, path+": "))
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: warnings = %q, want %q", c.name, got, c.want)
		}
	}
}

// Speed is a non-negotiable: no hit may walk its whole identifier. Quadratic,
// this takes tens of seconds; linear, well under one. The deadline is for CI.
func TestAllowedPhraseHugeIdentifierIsLinear(t *testing.T) {
	const words = 60_000
	start := time.Now()
	findings, _, _ := checkAllowTree(t, map[string]string{
		".glossary.yml": hookGlossary,
		"a.go":          "var " + strings.Repeat("callback_", words) + "x int",
	})
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
	// One avoid word in one file is one Finding (#36), with every occurrence.
	if len(findings) != 1 || len(findings[0].Locations) != words {
		t.Errorf("findings = %d, want 1 with %d locations", len(findings), words)
	}
}
