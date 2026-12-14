package scan

import (
	"cmp"
	"embed"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	ts "github.com/odvcencio/gotreesitter"
	csharp "github.com/odvcencio/gotreesitter/grammars/c_sharp"
	golang "github.com/odvcencio/gotreesitter/grammars/go"
	java "github.com/odvcencio/gotreesitter/grammars/java"
	javascript "github.com/odvcencio/gotreesitter/grammars/javascript"
	python "github.com/odvcencio/gotreesitter/grammars/python"
	tsx "github.com/odvcencio/gotreesitter/grammars/tsx"
	typescript "github.com/odvcencio/gotreesitter/grammars/typescript"
)

// Declaration-aware scanning (F8): in code, a name is flagged only where it is
// declared, not where it is referenced. `http.Client` or `req.user` name
// another library's concept; the team chose the word only where it introduced
// it. Comments and strings are not names and stay scanned in full.
//
// One mechanism for every language: a pure-Go tree-sitter parse (no cgo), and
// a query per language (decl/*.scm) that captures where names are introduced.
// Every other identifier is a reference. Adding a language is a grammar import
// and a query file.

//go:embed decl/*.scm
var declQueries embed.FS

type declGrammar struct {
	query    string // file in decl/
	language func() *ts.Language
}

var declByExt = map[string]declGrammar{
	".go":   {"go.scm", golang.Language},
	".ts":   {"typescript.scm", typescript.Language},
	".mts":  {"typescript.scm", typescript.Language},
	".cts":  {"typescript.scm", typescript.Language},
	".tsx":  {"typescript.scm", tsx.Language},
	".js":   {"javascript.scm", javascript.Language},
	".jsx":  {"javascript.scm", javascript.Language},
	".mjs":  {"javascript.scm", javascript.Language},
	".cjs":  {"javascript.scm", javascript.Language},
	".py":   {"python.scm", python.Language},
	".java": {"java.scm", java.Language},
	".cs":   {"csharp.scm", csharp.Language},
}

type declLang struct {
	lang  *ts.Language
	pool  *ts.ParserPool
	query *ts.Query
}

var (
	declMu    sync.Mutex
	declCache = map[string]*declLang{} // by extension
)

// loadDecl compiles a grammar's parser and query once. Grammars load lazily:
// a repo without Java never pays for the Java tables.
func loadDecl(ext string, g declGrammar) (*declLang, error) {
	declMu.Lock()
	defer declMu.Unlock()
	if d, ok := declCache[ext]; ok {
		return d, nil
	}
	src, err := declQueries.ReadFile("decl/" + g.query)
	if err != nil {
		return nil, err
	}
	lang := g.language()
	q, err := ts.NewQuery(string(src), lang)
	if err != nil {
		return nil, err
	}
	d := &declLang{lang: lang, pool: ts.NewParserPool(lang), query: q}
	declCache[ext] = d
	return d, nil
}

// identSpan is a referenced identifier: Line and Col (1-based, bytes) of its
// first byte, and its length in bytes.
type identSpan struct{ line, col, n int }

// references returns every identifier in src that is not a declaration. ok is
// false for a language without a declaration query, or a file that does not
// parse cleanly: then nothing is dropped, so a parse problem never hides a
// Finding.
func references(rel string, src []byte) (refs []identSpan, ok bool) {
	ext := strings.ToLower(filepath.Ext(rel))
	g, known := declByExt[ext]
	if !known {
		return nil, false
	}
	d, err := loadDecl(ext, g)
	if err != nil {
		return nil, false
	}
	tree, err := d.pool.ParseStrict(src) // an early stop (a parser limit) is an error
	if tree != nil {
		defer tree.Release()
	}
	if err != nil || tree == nil {
		return nil, false
	}
	root := tree.RootNode()
	if root == nil || root.HasError() {
		return nil, false
	}

	declared := map[uint32]bool{} // start byte of each declared name leaf
	for _, m := range d.query.Execute(tree) {
		for _, c := range m.Captures {
			if c.Name == "decl" {
				markNames(c.Node, d.lang, declared)
			}
		}
	}
	var walk func(n *ts.Node)
	walk = func(n *ts.Node) {
		if n.ChildCount() == 0 {
			if isName(n, d.lang) && !declared[n.StartByte()] {
				p := n.StartPoint()
				refs = append(refs, identSpan{int(p.Row) + 1, int(p.Column) + 1, int(n.EndByte() - n.StartByte())})
			}
			return
		}
		for i := 0; i < n.ChildCount(); i++ {
			walk(n.Child(i))
		}
	}
	walk(root)
	return refs, true
}

// isName: a leaf the grammar calls an identifier (identifier, type_identifier,
// property_identifier, …) or another name-only leaf.
func isName(n *ts.Node, lang *ts.Language) bool {
	if !n.IsNamed() {
		return false
	}
	t := n.Type(lang)
	return strings.Contains(t, "identifier") || t == "label_name" || t == "implicit_parameter"
}

// notBound are the fields inside a binding pattern that hold no new name: a
// destructured key (`{ key: local }`), a default value, a type annotation, or
// the parts of an attribute or subscript target (`a.b, c = …`).
var notBound = map[string]bool{
	"key": true, "right": true, "default": true, "type": true,
	"object": true, "attribute": true, "property": true, "index": true,
	"subscript": true, "function": true, "arguments": true,
}

// markNames records every name leaf in n's subtree as declared, skipping the
// parts of a pattern that bind nothing.
func markNames(n *ts.Node, lang *ts.Language, declared map[uint32]bool) {
	if n.ChildCount() == 0 {
		if isName(n, lang) {
			declared[n.StartByte()] = true
		}
		return
	}
	for i := 0; i < n.ChildCount(); i++ {
		if !notBound[n.FieldNameForChild(i, lang)] {
			markNames(n.Child(i), lang, declared)
		}
	}
}

// dropRefs removes the tokens that lie inside a referenced identifier.
func dropRefs(toks []Token, refs []identSpan) []Token {
	if len(refs) == 0 {
		return toks
	}
	cmpPos := func(a identSpan, line, col int) int {
		return cmp.Or(cmp.Compare(a.line, line), cmp.Compare(a.col, col))
	}
	slices.SortFunc(refs, func(a, b identSpan) int { return cmpPos(a, b.line, b.col) })
	out := toks[:0]
	for _, t := range toks {
		// The last ref starting at or before the token is the only one that can hold it.
		i, found := slices.BinarySearchFunc(refs, t, func(r identSpan, t Token) int { return cmpPos(r, t.Line, t.Col) })
		if !found {
			i--
		}
		if i >= 0 && refs[i].line == t.Line && t.Col < refs[i].col+refs[i].n {
			continue
		}
		out = append(out, t)
	}
	return out
}
