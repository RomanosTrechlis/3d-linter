package scan

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Edge-case file inputs (issue #2).

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// paths walks root and returns the scanned file paths.
func paths(t *testing.T, root string) []string {
	t.Helper()
	m, err := Walk(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range m.Files {
		out = append(out, f.Path)
	}
	return out
}

// where returns "line:col" of every token with key k.
func where(toks []Token, k string) []string {
	var out []string
	for _, tok := range toks {
		if tok.Key == k {
			out = append(out, fmt.Sprintf("%d:%d", tok.Line, tok.Col))
		}
	}
	return out
}

func TestCRLFPositions(t *testing.T) {
	f := scanFile("a.go", []byte("// ok\r\n  // user\r\nx := user\r\n"), Options{})
	if got, want := where(f.Tokens, "user"), []string{"2:6", "3:6"}; !slices.Equal(got, want) {
		t.Errorf("CRLF positions = %v, want %v", got, want)
	}
	f = scanFile("a.go", []byte("y := 1 // 3dl:allow user -- legacy\r\n"), Options{})
	if len(f.Allows) != 1 || f.Allows[0].Reason != "legacy" {
		t.Errorf("CR must not leak into the reason: %+v", f.Allows)
	}
}

// A BOM is not a letter, so it never glues onto the first word; columns stay
// byte offsets and count its 3 bytes (documented in cli/README.md).
func TestUTF8BOM(t *testing.T) {
	f := scanFile("a.md", []byte("\uFEFFuser here\nuser\n"), Options{})
	if got, want := where(f.Tokens, "user"), []string{"1:4", "2:1"}; !slices.Equal(got, want) {
		t.Errorf("BOM positions = %v, want %v", got, want)
	}
}

func TestMaxFileSizeBoundary(t *testing.T) {
	dir := t.TempDir()
	body := func(n int) []byte {
		b := bytes.Repeat([]byte(" "), n)
		copy(b, "user\n")
		return b
	}
	write(t, filepath.Join(dir, "exact.txt"), body(maxFileSize))
	write(t, filepath.Join(dir, "over.txt"), body(maxFileSize+1))
	if got := paths(t, dir); !slices.Equal(got, []string{"exact.txt"}) {
		t.Errorf("scanned %v, want only exact.txt (1 MiB is in, 1 MiB + 1 byte is out)", got)
	}
}

// Binary detection looks at the first 8,000 bytes only, like git.
func TestNULByteWindow(t *testing.T) {
	dir := t.TempDir()
	body := func(nulAt int) []byte {
		b := bytes.Repeat([]byte(" "), 9000)
		copy(b, "user\n")
		b[nulAt] = 0
		return b
	}
	write(t, filepath.Join(dir, "late.txt"), body(8000))
	write(t, filepath.Join(dir, "early.txt"), body(7999))
	if got := paths(t, dir); !slices.Equal(got, []string{"late.txt"}) {
		t.Errorf("scanned %v, want only late.txt (a NUL past byte 8,000 is not seen)", got)
	}
}

// Symlinks are never followed, whether they point inside or outside the root.
func TestSymlinksAreNotFollowed(t *testing.T) {
	outside := t.TempDir()
	write(t, filepath.Join(outside, "o.txt"), []byte("user\n"))
	root := t.TempDir()
	write(t, filepath.Join(root, "real", "r.txt"), []byte("user\n"))
	for link, target := range map[string]string{
		"in-file.txt": filepath.Join(root, "real", "r.txt"),
		"in-dir":      filepath.Join(root, "real"),
		"out-file":    filepath.Join(outside, "o.txt"),
		"out-dir":     outside,
	} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Skipf("cannot create symlinks here: %v", err)
		}
	}
	if got := paths(t, root); !slices.Equal(got, []string{"real/r.txt"}) {
		t.Errorf("scanned %v, want only real/r.txt", got)
	}
}

func TestUnreadableFileIsSkipped(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root or on Windows")
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), []byte("user\n"))
	write(t, filepath.Join(dir, "locked.txt"), []byte("user\n"))
	if err := os.Chmod(filepath.Join(dir, "locked.txt"), 0); err != nil {
		t.Fatal(err)
	}
	if got := paths(t, dir); !slices.Equal(got, []string{"a.txt"}) {
		t.Errorf("scanned %v, want only a.txt (unreadable files are skipped, not fatal)", got)
	}
}

func TestGlossaryFilesAreNotScanned(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{".glossary.yml", ".glossary.yaml", "sub/.glossary.yaml", "a.txt"} {
		write(t, filepath.Join(dir, filepath.FromSlash(n)), []byte("user\n"))
	}
	if got := paths(t, dir); !slices.Equal(got, []string{"a.txt"}) {
		t.Errorf("scanned %v, want only a.txt", got)
	}
}

func TestAllowDirectiveEdgeCases(t *testing.T) {
	for _, c := range []struct {
		name, line string
		want       []Allow
	}{
		{"two on one line", "x := user + customer // 3dl:allow user -- field a 3dl:allow customer -- field b",
			[]Allow{{"user", "field a", 1}, {"customer", "field b", 1}}},
		{"two block comments", "x := user + customer /* 3dl:allow user -- a */ /* 3dl:allow customer -- b */",
			[]Allow{{"user", "a", 1}, {"customer", "b", 1}}},
		{"first without a reason", "// 3dl:allow user 3dl:allow customer -- b",
			[]Allow{{"user", "", 1}, {"customer", "b", 1}}},
		{"two jinja comments", "{# 3dl:allow user -- tpl a #} {# 3dl:allow client -- tpl b #}",
			[]Allow{{"user", "tpl a", 1}, {"client", "tpl b", 1}}},
		{"two hash comments", "x = 1  # 3dl:allow user -- py a  # 3dl:allow client -- py b",
			[]Allow{{"user", "py a", 1}, {"client", "py b", 1}}},
		{"two sql comments", "-- 3dl:allow user -- sql a -- 3dl:allow client -- sql b",
			[]Allow{{"user", "sql a", 1}, {"client", "sql b", 1}}},
		{"only one opener is trimmed", "// 3dl:allow user -- ported from C# // 3dl:allow client -- b",
			[]Allow{{"user", "ported from C#", 1}, {"client", "b", 1}}},
		{"lone reason keeps its trailing slashes", "// 3dl:allow user -- path is a/b//",
			[]Allow{{"user", "path is a/b//", 1}}},
		{"dashes inside a reason", "// 3dl:allow user -- see RFC -- section 2",
			[]Allow{{"user", "see RFC -- section 2", 1}}},
		{"block comment", "x := user /* 3dl:allow user -- passport field */",
			[]Allow{{"user", "passport field", 1}}},
		{"html comment", "the user <!-- 3dl:allow user -- quoted text -->",
			[]Allow{{"user", "quoted text", 1}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := scanFile("a.go", []byte(c.line), Options{})
			if !slices.Equal(f.Allows, c.want) {
				t.Errorf("allows = %+v, want %+v", f.Allows, c.want)
			}
			// Only the code before the directives is tokenized.
			for _, tok := range f.Tokens {
				if strings.Contains(c.line[:tok.Col-1], "3dl:allow") {
					t.Errorf("directive text leaked into tokens: %+v", tok)
				}
			}
		})
	}
}

func TestEmptyAndUnterminatedFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "empty.txt"), nil)
	write(t, filepath.Join(dir, "no-eol.txt"), []byte("ok\nthe user"))
	m, err := Walk(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Files) != 1 || m.Files[0].Path != "no-eol.txt" {
		t.Fatalf("files = %+v, want only no-eol.txt", m.Files)
	}
	if got, want := where(m.Files[0].Tokens, "user"), []string{"2:5"}; !slices.Equal(got, want) {
		t.Errorf("last line without newline: %v, want %v", got, want)
	}
}
