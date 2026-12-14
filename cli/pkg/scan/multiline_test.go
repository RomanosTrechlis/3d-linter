package scan

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Issue #32: string literals that span several lines are masked, chosen by
// Language(path). In every source below, "mask" marks a word that sits inside
// a string (no Token expected) and "keep" one that is code, a comment or a
// docstring (a Token expected at exactly that line and column). A "§" stands
// for a backtick, so the Go and JavaScript sources fit in a raw string.

// wordPositions lists "line:col" of every whole-word occurrence of word in src.
func wordPositions(src, word string) []string {
	re := regexp.MustCompile(`\b` + word + `\b`)
	var out []string
	for i, line := range strings.Split(src, "\n") {
		for _, loc := range re.FindAllStringIndex(line, -1) {
			out = append(out, strconv.Itoa(i+1)+":"+strconv.Itoa(loc[0]+1))
		}
	}
	return out
}

// tokenPositions lists "line:col" of every Token with this key, in order.
func tokenPositions(f File, key string) []string {
	var out []string
	for _, tok := range f.Tokens {
		if tok.Key == key {
			out = append(out, strconv.Itoa(tok.Line)+":"+strconv.Itoa(tok.Col))
		}
	}
	return out
}

type mlCase struct{ name, path, src string }

func tick(s string) string { return strings.ReplaceAll(s, "§", "`") }

// A literal still open at end of file falls back to line-local masking, so the
// "unterminated" cases keep every line after the opener: likelier a misread.
var multilineCases = []mlCase{
	// Go: backtick raw strings.
	{"go raw string", "x.go", tick("package p\n\nvar a = §mask\n\tmask \"mask\" 'mask' mask // mask\nmask§; var keep = 1 // keep\nvar keep = 1\n")},
	{"go two raw strings in a row", "x.go", tick("a := §mask\nmask§ + §mask\nmask§ + keep\nkeep()\n")},
	{"go // inside a string does not start a comment", "x.go", tick("var u = \"http://mask\" + §mask\nmask§ + keep\n")},
	{"go backtick in a comment opens nothing", "x.go", tick("// keep §go test\nvar keep = 1\nvar s = §mask\nmask§\nkeep()\n")},
	{"go single-line strings as before", "x.go", tick("var s = §mask§ + keep\nvar t = \"mask\" + keep // keep\n")},
	{"go CRLF line endings", "x.go", tick("var s = §mask\r\nmask§ + keep\r\nkeep\r\n")},
	{"go unterminated, no final newline", "x.go", tick("var keep = 1\nvar s = §mask\nkeep\nkeep")},
	{"go unterminated, final newline", "x.go", tick("var keep = 1\nvar s = §mask\nkeep\n")},

	// JavaScript / TypeScript: template literals, interpolations included.
	{"js template literal", "x.js", tick("const a = §mask\n${mask} mask ${ mask }\nmask§ + keep;\nkeep();\n")},
	{"ts template literal", "x.ts", tick("const a: string = §mask\n${mask} mask ${ mask }\nmask§ + keep;\nkeep();\n")},
	{"tsx template literal", "x.tsx", tick("const a = §mask\n${mask} mask\nmask§;\nkeep();\n")},
	{"js backtick in a comment opens nothing", "x.js", tick("// keep §tsc\nconst keep = §mask\nmask§;\nkeep();\n")},
	{"js single-line strings as before", "x.js", tick("const a = §mask§ + 'mask' + \"mask\" + keep;\n")},
	{"js unterminated", "x.ts", tick("const keep = 1;\nconst s = §mask\n${keep}\nkeep")},

	{"ts backtick in a regex does not hide the file", "x.ts", tick("s.replace(/[§]/g, '');\nconst keep = 1;\n")},

	// Java: text blocks.
	{"java text block", "A.java", "class A {\n    String s = \"\"\"\n        mask\n        mask \"mask\" mask\n        \"\"\" + keep;\n    int keep;\n}\n"},
	{"java quote in a comment opens nothing", "A.java", "// keep \" unclosed\nString s = \"\"\"\n    mask\n    \"\"\";\nkeep();\n"},
	{"java unterminated", "A.java", "int keep;\nString s = \"\"\"\n    keep\n    keep"},

	// C#: verbatim and raw strings.
	{"csharp verbatim string", "A.cs", "var s = @\"mask\nmask \"\"mask\"\" mask\nmask\" + keep;\nkeep();\n"},
	{"csharp verbatim backslash is no escape", "A.cs", "var p = @\"C:\\mask\\\" + keep;\nkeep();\n"},
	{"csharp raw string", "A.cs", "var s = \"\"\"\n    mask \"mask\" mask\n    \"\"\" + keep;\nkeep();\n"},
	{"csharp quote in a comment opens nothing", "A.cs", "// keep @\" unclosed\nvar s = @\"mask\nmask\";\nkeep();\n"},
	{"csharp unterminated verbatim", "A.cs", "var keep = 1;\nvar s = @\"mask\nkeep"},

	// Python: assigned triple-quoted strings are masked, docstrings are not.
	{"python assigned triple double", "x.py", "x = \"\"\"mask\nmask\nmask\"\"\" + keep\nkeep\n"},
	{"python assigned triple single", "x.py", "x = '''mask\nmask\nmask''' + keep\nkeep\n"},
	{"python assigned raw", "x.py", "x = r\"\"\"mask \\d\nmask\"\"\"\nkeep\n"},
	{"python assigned f-string", "x.py", "x = f\"\"\"mask {mask}\nmask\"\"\"\nkeep\n"},
	{"python two assigned strings in a row", "x.py", "a = \"\"\"mask\nmask\"\"\" + \"\"\"mask\nmask\"\"\" + keep\n"},
	{"python hash inside a string is no comment", "x.py", "x = \"a # b\" + \"\"\"mask\nmask\"\"\" + keep\n"},
	{"python quotes in a comment open nothing", "x.py", "# keep \"\"\" and '''\nx = \"\"\"mask\nmask\"\"\"\nkeep\n"},
	{"python module docstring", "x.py", "\"\"\"keep module\nkeep\n\"\"\"\nkeep = 1\n"},
	{"python function docstring", "x.py", "def keep():\n    \"\"\"keep\n    keep\"\"\"\n    return keep\n"},
	{"python single-line docstring", "x.py", "def keep():\n    \"\"\"keep\"\"\"\n    x = \"\"\"mask\"\"\"\n    return keep\n"},
	{"python triple single docstring", "x.py", "class C:\n    '''keep\n    keep\n    '''\n\n    def g(self):\n        r\"\"\"keep \\d\n        keep\"\"\"\n"},
	{"python docstring then assigned string", "x.py", "def f():\n    \"\"\"keep\n    keep\"\"\"\n    x = \"\"\"mask\n    mask\"\"\"\n    return keep\n"},
	{"python bytes quoting triple quotes", "x.py", "a = b'\"\"\"'\nkeep = 1\nb = \"\"\"mask\nmask\"\"\"\nkeep\n"},
	{"python raw quoting triple quotes", "x.py", "a = r'\"\"\"'\nkeep = 1\nb = \"\"\"mask\nmask\"\"\"\nkeep\n"},
	{"python hash in a prefixed string is no comment", "x.py", "x = f'#' + \"\"\"mask\nmask\"\"\" + keep\n"},
	{"python module docstring after a BOM", "x.py", "\ufeff\"\"\"keep module\nkeep\n\"\"\"\n"},
	{"csharp short quote runs in a raw string", "A.cs", "var s = \"\"\"\"\n    mask \"\"\" mask \"\" mask\n    \"\"\"\" + keep;\nkeep();\n"},
	{"python unterminated", "x.py", "keep = 1\nx = \"\"\"mask\nkeep"},
}

// A string spanning several lines is masked; everything else stays a Token.
func TestMultilineStringsMasked(t *testing.T) {
	for _, c := range multilineCases {
		t.Run(c.name, func(t *testing.T) {
			f := scanFile(c.path, []byte(c.src), Options{})
			if got := tokenPositions(f, "mask"); len(got) > 0 {
				t.Errorf("words inside a string still scanned at line:col %v", got)
			}
			if got, want := tokenPositions(f, "keep"), wordPositions(c.src, "keep"); !slices.Equal(got, want) {
				t.Errorf("code Tokens at %v, want %v", got, want)
			}
		})
	}
}

// --strings leaves every string scanned, multi-line or not.
func TestMultilineStringsOptIn(t *testing.T) {
	for _, c := range multilineCases {
		t.Run(c.name, func(t *testing.T) {
			f := scanFile(c.path, []byte(c.src), Options{Strings: true})
			for _, w := range []string{"mask", "keep"} {
				if got, want := tokenPositions(f, w), wordPositions(c.src, w); !slices.Equal(got, want) {
					t.Errorf("%q Tokens at %v, want %v", w, got, want)
				}
			}
		})
	}
}

// Prose is never masked, whatever it quotes.
func TestMultilineProseNeverMasked(t *testing.T) {
	src := tick("§mask\nmask§\nx = \"\"\"mask\nmask\"\"\"\nkeep\n")
	f := scanFile("notes.md", []byte(src), Options{})
	for _, w := range []string{"mask", "keep"} {
		if got, want := tokenPositions(f, w), wordPositions(src, w); !slices.Equal(got, want) {
			t.Errorf("%q Tokens at %v, want %v", w, got, want)
		}
	}
}

// An unrecognized extension keeps the line-local masker: a string closes (or is
// dropped) at the end of its line, so the next line is scanned again.
func TestMultilineUnknownExtensionLineLocal(t *testing.T) {
	src := tick("s=\"mask\nkeep mask\n§mask\nkeep mask\n")
	for _, path := range []string{"run.sh", "x.rb", "Makefile"} {
		t.Run(path, func(t *testing.T) {
			f := scanFile(path, []byte(src), Options{})
			if got, want := tokenPositions(f, "keep"), []string{"2:1", "4:1"}; !slices.Equal(got, want) {
				t.Errorf("keep Tokens at %v, want %v", got, want)
			}
			if got, want := tokenPositions(f, "mask"), []string{"2:6", "4:6"}; !slices.Equal(got, want) {
				t.Errorf("mask Tokens at %v, want %v", got, want)
			}
		})
	}
}
