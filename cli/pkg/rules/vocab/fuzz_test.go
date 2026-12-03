package vocab

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// Long runs stay local: go test ./pkg/rules/vocab -run '^$' -fuzz FuzzLoad -fuzztime 60s
func FuzzLoad(f *testing.F) {
	for _, s := range []string{
		"terms:\n  - use: practitioner\n    avoid: [user, customer]\n    reason: generic\n",
		"scope:\n  exclude: [\"**/generated/**\"]\nterms:\n  - use: vice mark\n    avoid: [mark, news, end user]\n    scope:\n      include: [\"src/**\"]\n",
		"terms:\n  - use: \"  \"\n",
		"terms:\n  - use: x\n    avoid: [\"\"]\n",
		"bogus: 1\n",
		"terms: [{use: a, avoid: [b]}, {use: c, avoid: [\"[\"]}]\n",
	} {
		f.Add(s)
	}
	path := filepath.Join(f.TempDir(), ".glossary.yml")
	f.Fuzz(func(t *testing.T, s string) {
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		g, err := Load(path, "")
		if err != nil {
			return
		}
		for i, term := range g.Terms {
			if strings.TrimSpace(term.Use) == "" {
				t.Fatalf("terms[%d] loaded with an empty use", i)
			}
		}
		// Every avoid word and use term as a token: matching must not panic on
		// whatever the glossary held.
		var toks []scan.Token
		for _, term := range g.Terms {
			for _, w := range append([]string{term.Use}, term.Avoid...) {
				toks = append(toks, scan.Token{Text: w, Key: scan.Key(w), Line: 1, Col: 1})
			}
		}
		New([]*Glossary{g}).Check(&scan.Model{Files: []scan.File{{
			Path: "src/a.go", Tokens: toks, Allows: []scan.Allow{{Word: "x", Line: 1}},
		}}})
	})
}
