package scan

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Tests here were added to kill mutants that survived `gremlins unleash`
// (issue #8): each pins a branch the older tests reached but never checked.

// Exact output, not just "user is gone": the mask must keep byte columns and
// stop at the closing quote.
func TestMaskStringsExact(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`f("ab") + user`, `f("  ") + user`},
		{`a "x" b 'y' c`, `a " " b ' ' c`},
		{`"a\"b" user`, `"    " user`},
		{"`a\\` user", "`  ` user"}, // no escapes in raw strings
		{`"\x"`, `"  "`},
		{`x := "a\`, `x := "  `}, // trailing backslash must not index past the end
		{`'user`, `'    `},       // a quote at column 1 opens
	} {
		if got := maskStrings(c.in); got != c.want {
			t.Errorf("maskStrings(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestIsWordByte(t *testing.T) {
	for _, c := range []byte("azAZ09\x80\xff") {
		if !isWordByte(c) {
			t.Errorf("isWordByte(%q) = false, want true", c)
		}
	}
	for _, c := range []byte("`{@[/: '\"\x7f") {
		if isWordByte(c) {
			t.Errorf("isWordByte(%q) = true, want false", c)
		}
	}
}

func TestTokenColumnsExact(t *testing.T) {
	type tc struct {
		key, parent string
		col         int
	}
	var got []tc
	for _, tk := range tokenize("go  user_name", 1) {
		got = append(got, tc{tk.Key, tk.Parent, tk.Col})
	}
	want := []tc{
		{"go", "", 1},
		{"user", "username", 5},
		{"name", "username", 10},
		{"username", "", 5},
	}
	if !slices.Equal(got, want) {
		t.Errorf("tokens = %+v, want %+v", got, want)
	}
}

// splitWords must never emit an empty word, whatever separators it is given.
func TestSplitWordsEdges(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"_private", []string{"private"}},
		{"snake__case_", []string{"snake", "case"}},
		{"a_Bc", []string{"a", "Bc"}},
		{"getURLFor", []string{"get", "URL", "For"}},
		{"parseV2Config", []string{"parse", "V2", "Config"}}, // an upper letter after a digit starts a word (deliberate: unicode.IsDigit(prev))
		{"Ab", []string{"Ab"}},
	} {
		var got []string
		for _, s := range splitWords(c.in) {
			got = append(got, c.in[s.start:s.end])
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("splitWords(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Every directive on a line is recorded, and masking one keeps the columns of
// whatever follows it.
func TestSuppressionMasking(t *testing.T) {
	f := scanFile("x.go", []byte("/* 3dl:allow user 3dl:allow client */ customer\n"), Options{})
	var words []string
	for _, a := range f.Allows {
		words = append(words, a.Word)
	}
	if !slices.Equal(words, []string{"user", "client"}) {
		t.Errorf("allows = %q, want [user client]", words)
	}
	if len(f.Tokens) != 1 || f.Tokens[0].Key != "customer" || f.Tokens[0].Col != 39 {
		t.Errorf("tokens = %+v, want only customer at col 39", f.Tokens)
	}
}

func TestWalkFiltering(t *testing.T) {
	root := filepath.Join(t.TempDir(), "build") // a skip-dir name is fine as the root itself
	files := map[string][]byte{
		"a.go":                []byte("// user\n"),
		"node_modules/dep.go": []byte("// user\n"),
		"empty.go":            []byte("// 123\n"),                       // no tokens, no allows: dropped
		"allow.go":            []byte("// 3dl:allow user -- because\n"), // allows only: kept
		"nul.go":              append([]byte{0}, "user\n"...),           // NUL at offset 0 is binary
		"limit.go":            append([]byte("user\n"), bytes.Repeat([]byte{' '}, maxFileSize-5)...),
		"over.go":             append([]byte("user\n"), bytes.Repeat([]byte{' '}, maxFileSize-4)...),
	}
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := Walk(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range m.Files {
		got = append(got, f.Path)
	}
	// limit.go is exactly maxFileSize bytes and still scanned; over.go is one byte more.
	if want := []string{"a.go", "allow.go", "limit.go"}; !slices.Equal(got, want) {
		t.Errorf("scanned %q, want %q", got, want)
	}
}

func TestWalkMissingRoot(t *testing.T) {
	_, err := Walk(filepath.Join(t.TempDir(), "missing"), Options{})
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("a missing root must be an error, got %v", err)
	}
}
