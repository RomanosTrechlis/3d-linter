package vocab

import (
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// A use Term wrapped across two lines is canonical: the last prose token of
// line N and the first of line N+1 are adjacent. Identifier sub-words (with a
// Parent) never pair across lines, and lines must be consecutive.
func TestPartOfUseTermAcrossLines(t *testing.T) {
	p := New([]*Glossary{{Terms: []Term{{Use: "vice mark", Avoid: []string{"mark"}}}}})
	tok := func(key string, line, col int, parent string) scan.Token {
		return scan.Token{Text: key, Key: key, Line: line, Col: col, Parent: parent}
	}
	for _, c := range []struct {
		name string
		toks []scan.Token
		i    int
		want bool
	}{
		{"wrapped, second word", []scan.Token{tok("vice", 1, 10, ""), tok("mark", 2, 1, "")}, 1, true},
		{"wrapped, first word", []scan.Token{tok("vice", 1, 10, ""), tok("mark", 2, 1, "")}, 0, true},
		{"wrapped plural", []scan.Token{tok("vice", 1, 10, ""), tok("marks", 2, 1, "")}, 1, true},
		{"blank line between", []scan.Token{tok("vice", 1, 10, ""), tok("mark", 3, 1, "")}, 1, false},
		{"unrelated next word", []scan.Token{tok("mark", 1, 10, ""), tok("of", 2, 1, "")}, 0, false},
		{"next line starts an identifier", []scan.Token{tok("vice", 1, 10, ""), tok("mark", 2, 1, "markcount")}, 1, false},
		{"line ends in an identifier", []scan.Token{tok("vice", 1, 10, "myvice"), tok("mark", 2, 1, "")}, 1, false},
	} {
		if got := p.partOfUseTerm(0, c.toks, c.i); got != c.want {
			t.Errorf("%s: partOfUseTerm = %v, want %v", c.name, got, c.want)
		}
	}
}
