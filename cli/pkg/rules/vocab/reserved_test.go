package vocab

import (
	"slices"
	"strings"
	"testing"
)

func glossaryAvoiding(words ...string) *Glossary {
	return &Glossary{Terms: []Term{{Use: "something", Avoid: words}}}
}

// The warning names the avoid word, the language and the extension, in the
// format the issue fixes.
func TestReservedWarningsFormat(t *testing.T) {
	got := glossaryAvoiding("lambda").ReservedWarnings(map[string]bool{"python": true})
	want := []string{`avoid "lambda" is a Python reserved word — it is not flagged in .py files`}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Only languages the repo contains warn: a Python reserved word is not news to
// a Go-only repo.
func TestReservedWarningsOnlyForPresentLanguages(t *testing.T) {
	g := glossaryAvoiding("lambda")
	for _, langs := range []map[string]bool{nil, {}, {"go": true}, {"go": true, "java": true, "csharp": true, "javascript": true}} {
		if got := g.ReservedWarnings(langs); len(got) != 0 {
			t.Errorf("languages %v: want no warning, got %q", langs, got)
		}
	}
	if got := g.ReservedWarnings(map[string]bool{"go": true, "python": true}); len(got) != 1 {
		t.Errorf("python present: want one warning, got %q", got)
	}
}

// A glossary that avoids no reserved word gets no warning at all (N1), whatever
// languages the repo holds — contextual words and builtins included.
func TestReservedWarningsNoneWithoutReservedAvoidWord(t *testing.T) {
	all := map[string]bool{"go": true, "python": true, "javascript": true, "java": true, "csharp": true}
	g := glossaryAvoiding("user", "blacklist", "record", "match", "error", "list", "get")
	if got := g.ReservedWarnings(all); len(got) != 0 {
		t.Errorf("want no warning, got %q", got)
	}
	if got := (&Glossary{}).ReservedWarnings(all); len(got) != 0 {
		t.Errorf("empty glossary: want no warning, got %q", got)
	}
}

// One warning per avoid word, sorted, the same on every call — and a word
// several present languages reserve still warns once.
func TestReservedWarningsSortedOneEach(t *testing.T) {
	g := glossaryAvoiding("lambda", "user", "switch", "class")
	langs := map[string]bool{"python": true, "go": true, "java": true}
	got := g.ReservedWarnings(langs)
	if len(got) != 3 {
		t.Fatalf("want 3 warnings (class, lambda, switch), got %q", got)
	}
	if !slices.IsSorted(got) {
		t.Errorf("warnings not sorted: %q", got)
	}
	for i, w := range []string{"class", "lambda", "switch"} {
		if !strings.HasPrefix(got[i], `avoid "`+w+`" is a `) || !strings.Contains(got[i], "reserved word") {
			t.Errorf("warning %d = %q, want one for avoid %q", i, got[i], w)
		}
	}
	for range 5 {
		if again := g.ReservedWarnings(langs); !slices.Equal(again, got) {
			t.Fatalf("not deterministic: %q then %q", got, again)
		}
	}
}

// The warning names the word that is exempt, which may be another form of the
// avoid word: avoid "param" leaves `param` flagged and exempts only `params`.
func TestReservedWarningsNameTheExemptWord(t *testing.T) {
	for _, c := range []struct{ avoid, lang, want string }{
		{"param", "csharp", `"params" (a form of avoid "param") is a C# reserved word — it is not flagged in .cs files`},
		{"extend", "java", `"extends" (a form of avoid "extend") is a Java reserved word — it is not flagged in .java files`},
		{"implement", "java", `"implements" (a form of avoid "implement") is a Java reserved word — it is not flagged in .java files`},
		{"none", "python", `"None" (a form of avoid "none") is a Python reserved word — it is not flagged in .py files`},
	} {
		got := glossaryAvoiding(c.avoid).ReservedWarnings(map[string]bool{c.lang: true})
		if want := []string{c.want}; !slices.Equal(got, want) {
			t.Errorf("avoid %q: got %q, want %q", c.avoid, got, want)
		}
	}
}

// Terms are all consulted, not just the first.
func TestReservedWarningsAcrossTerms(t *testing.T) {
	g := &Glossary{Terms: []Term{
		{Use: "a", Avoid: []string{"user"}},
		{Use: "b", Avoid: []string{"lambda"}},
	}}
	if got := g.ReservedWarnings(map[string]bool{"python": true}); len(got) != 1 {
		t.Errorf("want one warning for lambda, got %q", got)
	}
}
