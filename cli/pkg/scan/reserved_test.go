package scan

import (
	"os"
	"path/filepath"
	"testing"
)

// Hard reserved words only: words that can never be identifiers.
func TestIsReservedHardWords(t *testing.T) {
	for lang, words := range map[string][]string{
		"go":         {"switch", "func", "interface", "range", "chan", "defer", "type", "var"},
		"python":     {"lambda", "class", "None", "True", "False", "def", "yield"},
		"javascript": {"function", "class", "typeof", "const", "switch", "delete", "var"},
		"java":       {"class", "new", "synchronized", "switch", "interface", "static"},
		"csharp":     {"class", "namespace", "unchecked", "switch", "foreach", "readonly"},
	} {
		for _, w := range words {
			if !IsReserved(lang, w) {
				t.Errorf("IsReserved(%q, %q) = false, want true", lang, w)
			}
		}
	}
}

// Compared as written: Go's `Switch` and Python's `none` are identifiers.
func TestIsReservedIsCaseSensitive(t *testing.T) {
	for _, c := range []struct{ lang, w string }{
		{"go", "Switch"}, {"go", "FUNC"},
		{"python", "none"}, {"python", "NONE"}, {"python", "true"}, {"python", "Lambda"},
		{"javascript", "Function"}, {"java", "Class"}, {"csharp", "Namespace"},
	} {
		if IsReserved(c.lang, c.w) {
			t.Errorf("IsReserved(%q, %q) = true, want false (case differs)", c.lang, c.w)
		}
	}
}

// Contextual words and builtins are common identifiers: teams own their avoid
// list, so they are never exempt.
func TestIsReservedLeavesContextualWordsAndBuiltins(t *testing.T) {
	for _, c := range []struct{ lang, w string }{
		{"java", "record"}, {"java", "var"}, {"csharp", "record"}, {"csharp", "var"},
		{"csharp", "get"}, {"csharp", "async"}, {"javascript", "type"}, {"javascript", "get"},
		{"python", "match"}, {"python", "type"}, {"python", "list"}, {"python", "print"},
		{"go", "error"}, {"go", "string"}, {"go", "len"}, {"go", "nil"},
		{"javascript", "string"}, {"java", "String"},
	} {
		if IsReserved(c.lang, c.w) {
			t.Errorf("IsReserved(%q, %q) = true, want false (contextual or builtin)", c.lang, c.w)
		}
	}
}

// A reserved word of one language is only reserved there.
func TestIsReservedPerLanguage(t *testing.T) {
	for _, c := range []struct {
		lang, w string
		want    bool
	}{
		{"go", "lambda", false}, {"go", "class", false}, {"go", "new", false},
		{"python", "switch", false}, {"python", "func", false},
		{"java", "lambda", false}, {"java", "func", false}, {"java", "function", false},
		{"javascript", "namespace", false}, {"javascript", "lambda", false},
		{"go", "func", true}, {"python", "def", true},
		// C#'s predefined type names are reserved; elsewhere they are builtins.
		{"csharp", "string", true}, {"go", "string", false}, {"java", "String", false},
		{"csharp", "bool", true}, {"csharp", "byte", true}, {"csharp", "char", true},
		{"csharp", "decimal", true}, {"csharp", "double", true}, {"csharp", "float", true},
		{"csharp", "int", true}, {"csharp", "long", true}, {"csharp", "object", true},
		{"csharp", "sbyte", true}, {"csharp", "short", true}, {"csharp", "uint", true},
		{"csharp", "ulong", true}, {"csharp", "ushort", true}, {"csharp", "String", false},
	} {
		if got := IsReserved(c.lang, c.w); got != c.want {
			t.Errorf("IsReserved(%q, %q) = %v, want %v", c.lang, c.w, got, c.want)
		}
	}
}

// No language (prose, unknown) reserves anything.
func TestIsReservedUnknownLanguage(t *testing.T) {
	for _, lang := range []string{"", "rust", "markdown", "Go", "PYTHON"} {
		for _, w := range []string{"switch", "class", "lambda", "func"} {
			if IsReserved(lang, w) {
				t.Errorf("IsReserved(%q, %q) = true, want false", lang, w)
			}
		}
	}
	if IsReserved("go", "") {
		t.Error(`IsReserved("go", "") = true, want false`)
	}
}

func writeFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(root, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func wantLangs(t *testing.T, m *Model, want ...string) {
	t.Helper()
	if len(m.Languages) != len(want) {
		t.Errorf("Languages = %v, want exactly %v", m.Languages, want)
	}
	for _, l := range want {
		if !m.Languages[l] {
			t.Errorf("Languages = %v, misses %q", m.Languages, l)
		}
	}
}

// Model.Languages lists the language of every visited file; prose and unknown
// extensions contribute nothing.
func TestWalkReportsLanguages(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, "main.go", "web/app.tsx", "tools/gen.py", "README.md", "Makefile", "notes.txt")
	m, err := Walk(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantLangs(t, m, "go", "javascript", "python")
}

// A language is present even when the file has no tokens (so no File entry).
func TestWalkLanguagesCountEmptyFile(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "empty.java")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Walk(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantLangs(t, m, "java")
}

// Diff-only mode skips reading unchanged files, but their languages still
// count: the load-time warning must not depend on what changed.
func TestWalkLanguagesIncludeFilesSkippedByOnly(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, "a.go", "b.py", "c/D.cs", "e.md")
	only := func(rel string) bool { return rel == "b.py" }
	m, err := Walk(root, Options{Only: only})
	if err != nil {
		t.Fatal(err)
	}
	wantLangs(t, m, "go", "python", "csharp")
	if len(m.Files) != 1 || m.Files[0].Path != "b.py" {
		t.Errorf("Only must still limit the scanned files, got %v", m.Files)
	}
}

// Directories and files the walk never visits contribute no language.
func TestWalkLanguagesSkipsIgnoredPaths(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, "node_modules/x.js", "vendor/y.go", "testdata/z.py", "ok.md")
	m, err := Walk(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantLangs(t, m)
}
