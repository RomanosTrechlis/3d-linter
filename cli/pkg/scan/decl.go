package scan

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
)

// Declaration-aware scanning (F8): in code, a name is flagged only where it is
// declared, not where it is referenced. `http.Client` or `req.User` name
// another package's concept; the team chose the word only where it introduced
// it. Comments are prose the team wrote and stay scanned in full.
//
// shortcut: Go only, through the standard library parser (no dependency, no
// cgo). TS/JS, Python, Java and C# keep regex scanning until a parser backend
// for them is chosen (tree-sitter per SPEC F8).

// identSpan is a referenced identifier: Line and Col (1-based, bytes) of its
// first byte, and its length in bytes.
type identSpan struct{ line, col, n int }

// goReferences returns every identifier in Go source src that is not a
// declaration. ok is false when the file does not parse: then nothing is
// dropped, so a syntax error never hides a Finding.
func goReferences(src []byte) (refs []identSpan, ok bool) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, false
	}
	decl := map[*ast.Ident]bool{f.Name: true}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			decl[n.Name] = true
		case *ast.TypeSpec:
			decl[n.Name] = true
		case *ast.ValueSpec: // var, const
			for _, id := range n.Names {
				decl[id] = true
			}
		case *ast.Field: // params, results, receivers, struct fields, interface methods, type params
			for _, id := range n.Names {
				decl[id] = true
			}
		case *ast.ImportSpec:
			if n.Name != nil {
				decl[n.Name] = true
			}
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				for _, e := range n.Lhs {
					if id, ok := e.(*ast.Ident); ok {
						decl[id] = true
					}
				}
			}
		case *ast.RangeStmt:
			if n.Tok == token.DEFINE {
				for _, e := range []ast.Expr{n.Key, n.Value} {
					if id, ok := e.(*ast.Ident); ok {
						decl[id] = true
					}
				}
			}
		case *ast.LabeledStmt:
			decl[n.Label] = true
		}
		return true
	})
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && !decl[id] {
			p := fset.Position(id.Pos())
			refs = append(refs, identSpan{p.Line, p.Column, len(id.Name)})
		}
		return true
	})
	return refs, true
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
