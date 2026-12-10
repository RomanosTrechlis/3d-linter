package vocab

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// Tests here were added to kill mutants that survived `gremlins unleash`
// (issue #8): each pins a branch the older tests reached but never checked.

func TestVariantsSingularizesSibilantPlurals(t *testing.T) {
	for _, c := range []struct{ key, want string }{
		{"boxes", "box"},
		{"churches", "church"},
		{"buzzes", "buzz"},
	} {
		if !slices.Contains(variants(c.key), c.want) {
			t.Errorf("variants(%q) misses %q: %v", c.key, c.want, variants(c.key))
		}
	}
	if slices.Contains(variants("times"), "tim") {
		t.Error(`"es" is only stripped after a sibilant — "times" must not yield "tim"`)
	}
}

func TestDiscover(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const g = "terms:\n  - use: practitioner\n    avoid: [user]\n"
	write(".glossary.yml", g)
	write("a/b/.glossary.yaml", g)
	write("a/.glossary.yml", g)
	write("node_modules/dep/.glossary.yml", g) // skipped like the scanner skips it
	write("a/notes.yml", g)                    // not a glossary name

	gs, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, g := range gs {
		dirs = append(dirs, g.Dir)
	}
	// Deepest first, and the root glossary's Dir is "" (not ".").
	if want := []string{"a/b", "a", ""}; !slices.Equal(dirs, want) {
		t.Errorf("Discover dirs = %q, want %q", dirs, want)
	}
}

func TestDiscoverErrors(t *testing.T) {
	if _, err := Discover(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a missing root must be an error, not an empty glossary set")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".glossary.yml"), []byte("terms:\n  - avoid: [user]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Discover(root); err == nil {
		t.Error("an invalid glossary found by discovery must fail the run")
	}
}

func TestReasonFallsBackToDefinition(t *testing.T) {
	g := &Glossary{Terms: []Term{
		{Use: "practitioner", Avoid: []string{"user"}, Definition: "a licensed professional"},
		{Use: "journal", Avoid: []string{"diary"}, Definition: "ignored", Reason: "house style"},
	}}
	findings, _ := New([]*Glossary{g}).Check(&scan.Model{Files: []scan.File{{
		Path: "a.go", Tokens: []scan.Token{tok("user", 1), tok("diary", 2)},
	}}})
	if len(findings) != 2 {
		t.Fatalf("got %+v", findings)
	}
	if findings[0].Reason != "a licensed professional" {
		t.Errorf("no reason: want the definition, got %q", findings[0].Reason)
	}
	if findings[1].Reason != "house style" {
		t.Errorf("an explicit reason must win over the definition, got %q", findings[1].Reason)
	}
}

func TestFileOutsideEveryGlossaryIsIgnored(t *testing.T) {
	sub := &Glossary{Dir: "sub", Terms: []Term{{Use: "practitioner", Avoid: []string{"user"}}}}
	findings, _ := New([]*Glossary{sub}).Check(&scan.Model{Files: []scan.File{
		{Path: "top.go", Tokens: []scan.Token{tok("user", 1)}},
		{Path: "subway/x.go", Tokens: []scan.Token{tok("user", 1)}}, // prefix, not a child dir
	}})
	if len(findings) != 0 {
		t.Errorf("files no glossary owns must not be checked: %+v", findings)
	}
}

// Scopes are relative to the glossary's own directory, not the scan root.
func TestScopeIsRelativeToGlossaryDir(t *testing.T) {
	sub := &Glossary{
		Dir:   "sub",
		Scope: Scope{Include: []string{"*.go"}},
		Terms: []Term{{Use: "practitioner", Avoid: []string{"user"}}},
	}
	findings, _ := New([]*Glossary{sub}).Check(&scan.Model{Files: []scan.File{
		{Path: "sub/a.go", Tokens: []scan.Token{tok("user", 1)}},
		{Path: "sub/deep/b.go", Tokens: []scan.Token{tok("user", 1)}},
	}})
	if len(findings) != 1 || findings[0].File != "sub/a.go" {
		t.Errorf("want only sub/a.go (matches *.go relative to sub/), got %+v", findings)
	}
}

func TestCanonicalUseTermProtectionMore(t *testing.T) {
	g := &Glossary{Terms: []Term{
		{Use: "mark holder", Avoid: []string{"mark"}},
		{Use: "vice mark holder", Avoid: []string{"vice"}},
	}}
	findings, _ := New([]*Glossary{g}).Check(&scan.Model{Files: []scan.File{{
		Path: "a.go",
		Tokens: []scan.Token{
			// prose "mark holder": the avoided word comes first in the pair
			{Text: "mark", Key: "mark", Line: 1, Col: 1},
			{Text: "holder", Key: "holder", Line: 1, Col: 6},
			// viceMarkHolder: a 3-word use term is protected through Parent only;
			// no adjacent pair (vicemark, markholder) is itself a use term for "vice"
			{Text: "vice", Key: "vice", Line: 2, Col: 1, Parent: "vicemarkholder"},
			{Text: "Mark", Key: "mark", Line: 2, Col: 5, Parent: "vicemarkholder"},
			{Text: "Holder", Key: "holder", Line: 2, Col: 9, Parent: "vicemarkholder"},
			{Text: "viceMarkHolder", Key: "vicemarkholder", Line: 2, Col: 1},
			// "mark  holder" with two spaces is not the term
			{Text: "mark", Key: "mark", Line: 3, Col: 1},
			{Text: "holder", Key: "holder", Line: 3, Col: 7},
			// adjacent in the token list but not on consecutive lines (a wrap onto
			// the very next line is the term) is not the term either
			{Text: "mark", Key: "mark", Line: 4, Col: 1},
			{Text: "holder", Key: "holder", Line: 6, Col: 6},
		},
	}}})
	var lines []int
	for _, f := range findings {
		for _, l := range f.Locations {
			lines = append(lines, l.Line)
		}
	}
	if want := []int{3, 4}; !slices.Equal(lines, want) {
		t.Errorf("flagged lines = %v, want %v: %+v", lines, want, findings)
	}
}

func TestSuppressionAppliesToItsOwnLineOnly(t *testing.T) {
	g := &Glossary{Terms: []Term{{Use: "practitioner", Avoid: []string{"user"}}}}
	findings, suppressed := New([]*Glossary{g}).Check(&scan.Model{Files: []scan.File{{
		Path:   "a.go",
		Tokens: []scan.Token{tok("user", 1), tok("user", 2)},
		Allows: []scan.Allow{{Word: "users", Reason: "legacy API", Line: 1}},
	}}})
	if len(suppressed) != 1 || suppressed[0].Line != 1 {
		t.Errorf("suppressed = %+v, want line 1 only", suppressed)
	}
	if len(findings) != 1 || findings[0].Line != 2 || findings[0].Note != "" {
		t.Errorf("findings = %+v, want a plain finding on line 2", findings)
	}
}
