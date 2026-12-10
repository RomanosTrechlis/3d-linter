package vocab

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// variants is deliberately bidirectional: it is used where leniency is safe
// (suppression names, canonical use-term protection), never for the avoid index.
func TestVariants(t *testing.T) {
	for _, c := range []struct{ key, want string }{
		{"user", "users"},
		{"users", "user"},
		{"category", "categories"},
		{"categories", "category"},
		{"box", "boxes"},
	} {
		if !slices.Contains(variants(c.key), c.want) {
			t.Errorf("variants(%q) misses %q: %v", c.key, c.want, variants(c.key))
		}
	}
	if slices.Contains(variants("address"), "addres") {
		t.Error(`"ss" words must not be singularized`)
	}
	if slices.Contains(variants("tim"), "times") {
		t.Error(`"es" plurals only after sibilants — "tim" must not expand to "times"`)
	}
}

// The avoid index expands an avoid word to its plurals only. Singularizing it
// as well made `avoid: [news]` flag every ordinary `new`.
func TestAvoidListIsNotSingularized(t *testing.T) {
	g := &Glossary{Terms: []Term{
		{Use: "bulletin", Avoid: []string{"news"}},
		{Use: "practitioner", Avoid: []string{"user"}},
	}}
	p := New([]*Glossary{g})
	tok := func(key string, line int) scan.Token { return scan.Token{Text: key, Key: key, Line: line, Col: 1} }
	m := &scan.Model{Files: []scan.File{{
		Path:   "a.go",
		Tokens: []scan.Token{tok("new", 1), tok("news", 2), tok("user", 3), tok("users", 4)},
	}}}
	findings, _ := p.Check(m)
	got := map[string]bool{}
	for _, f := range findings {
		for _, l := range f.Locations {
			got[l.Match] = true
		}
	}
	if got["new"] {
		t.Error(`avoid "news" must not match the unrelated word "new"`)
	}
	for _, w := range []string{"news", "user", "users"} {
		if !got[w] {
			t.Errorf("%q should be flagged: %+v", w, findings)
		}
	}
}

func TestPluralAvoidWordWarns(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".glossary.yml")
	body := "terms:\n  - use: tools\n    avoid: [projects, class, user]\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := Load(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Warnings) != 1 || !strings.Contains(g.Warnings[0], `"projects"`) {
		t.Errorf("want exactly one warning naming \"projects\" (class/user are fine), got %q", g.Warnings)
	}
}

func TestAvoidWordValidation(t *testing.T) {
	load := func(avoid string) (*Glossary, error) {
		path := filepath.Join(t.TempDir(), ".glossary.yml")
		if err := os.WriteFile(path, []byte("terms:\n  - use: practitioner\n    avoid: "+avoid+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return Load(path, "")
	}
	if _, err := load(`[user, ""]`); err == nil {
		t.Error(`an empty avoid word flags every lone "s" (it's); it must be a load error`)
	}
	g, err := load("[end user]")
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Warnings) != 1 || !strings.Contains(g.Warnings[0], "prose") {
		t.Errorf("a multi-word avoid word must warn that prose is not matched: %q", g.Warnings)
	}
}

func TestCanonicalUseTermProtection(t *testing.T) {
	g := &Glossary{Terms: []Term{
		{Use: "vice mark", Avoid: []string{"mark"}},
	}}
	p := New([]*Glossary{g})
	m := &scan.Model{Files: []scan.File{{
		Path: "a.go",
		Tokens: []scan.Token{
			// prose "Vice mark" — adjacent words, single space
			{Text: "Vice", Key: "vice", Line: 1, Col: 4},
			{Text: "mark", Key: "mark", Line: 1, Col: 9},
			// identifier viceMark — segments + compound
			{Text: "vice", Key: "vice", Line: 2, Col: 1, Parent: "vicemark"},
			{Text: "Mark", Key: "mark", Line: 2, Col: 5, Parent: "vicemark"},
			{Text: "viceMark", Key: "vicemark", Line: 2, Col: 1},
			// identifier addViceMarks — canonical term inside a longer name, plural
			{Text: "add", Key: "add", Line: 3, Col: 1, Parent: "addvicemarks"},
			{Text: "Vice", Key: "vice", Line: 3, Col: 4, Parent: "addvicemarks"},
			{Text: "Marks", Key: "marks", Line: 3, Col: 8, Parent: "addvicemarks"},
			{Text: "addViceMarks", Key: "addvicemarks", Line: 3, Col: 1},
			// a bare "mark" — this one must still flag
			{Text: "mark", Key: "mark", Line: 4, Col: 1},
		},
	}}}
	findings, _ := p.Check(m)
	if len(findings) != 1 || findings[0].Line != 4 {
		t.Fatalf("want exactly the bare mark on line 4 flagged, got %+v", findings)
	}
}

func tok(key string, line int) scan.Token {
	return scan.Token{Text: key, Key: key, Line: line, Col: 1}
}

func TestNearestAncestorOwnership(t *testing.T) {
	root := &Glossary{Terms: []Term{{Use: "practitioner", Avoid: []string{"user"}}}}
	sub := &Glossary{Dir: "sub", Terms: []Term{{Use: "practitioner", Avoid: []string{"client"}}}}
	p := New([]*Glossary{sub, root}) // Discover returns deepest first
	m := &scan.Model{Files: []scan.File{
		{Path: "a.go", Tokens: []scan.Token{tok("user", 1)}},
		{Path: "sub/b.go", Tokens: []scan.Token{tok("user", 1), tok("client", 2)}},
	}}
	findings, suppressed := p.Check(m)
	if len(suppressed) != 0 || len(findings) != 2 {
		t.Fatalf("got %d findings %d suppressed, want 2/0: %+v", len(findings), len(suppressed), findings)
	}
	// sub/b.go is owned by the sub glossary: its "user" is NOT flagged, "client" is.
	if findings[0].File != "a.go" || findings[0].Match != "user" {
		t.Errorf("findings[0] = %+v", findings[0])
	}
	if findings[1].File != "sub/b.go" || findings[1].Match != "client" {
		t.Errorf("findings[1] = %+v", findings[1])
	}
}

func TestScopes(t *testing.T) {
	g := &Glossary{
		Scope: Scope{Exclude: []string{"gen/**"}},
		Terms: []Term{
			{Use: "practitioner", Avoid: []string{"user"}},
			{Use: "journal", Avoid: []string{"diary"}, Scope: &Scope{Include: []string{"**/*.md"}}},
		},
	}
	p := New([]*Glossary{g})
	m := &scan.Model{Files: []scan.File{
		{Path: "gen/x.go", Tokens: []scan.Token{tok("user", 1)}},                   // glossary-scope excluded
		{Path: "a.go", Tokens: []scan.Token{tok("diary", 1)}},                      // term-scope: not *.md
		{Path: "docs/a.md", Tokens: []scan.Token{tok("diary", 1), tok("user", 2)}}, // both hit
	}}
	findings, _ := p.Check(m)
	if len(findings) != 2 {
		t.Fatalf("got %+v, want diary+user in docs/a.md only", findings)
	}
	for _, f := range findings {
		if f.File != "docs/a.md" {
			t.Errorf("unexpected finding in %s", f.File)
		}
	}
}

func TestSuppressionHandling(t *testing.T) {
	g := &Glossary{Terms: []Term{{Use: "practitioner", Avoid: []string{"user"}}}}
	p := New([]*Glossary{g})
	m := &scan.Model{Files: []scan.File{{
		Path:   "a.go",
		Tokens: []scan.Token{tok("user", 1), tok("users", 2)},
		Allows: []scan.Allow{
			{Word: "user", Reason: "passport field", Line: 1},
			{Word: "user", Line: 2}, // reasonless — must not suppress
		},
	}}}
	findings, suppressed := p.Check(m)
	if len(suppressed) != 1 || suppressed[0].Justification != "passport field" {
		t.Fatalf("suppressed = %+v", suppressed)
	}
	if len(findings) != 1 || findings[0].Note == "" {
		t.Fatalf("reasonless suppression must yield a finding with a note, got %+v", findings)
	}
}
