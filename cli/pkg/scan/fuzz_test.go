package scan

import (
	"runtime"
	"strings"
	"testing"
)

var fuzzExts = []string{".go", ".md", ".ts", ".py", ".java", ".cs"}

// Long runs stay local: go test ./pkg/scan -run '^$' -fuzz FuzzScanFile -fuzztime 60s
func FuzzScanFile(f *testing.F) {
	for _, s := range []string{
		"a := b() // 3dl:allow user -- passport field\nc := d() /* 3dl:allow customer */\n",
		`esc := "a \" user" + 'x' + ` + "`raw`\r\n// don't flag the user's café",
		"getUserName black-list HTTPServer\nο ΧΡΉΣΤΗΣ getΧρήστης café_naïve",
		"\"unterminated \\\n'\xff\xfe\x00ü",
		"a = b'\"\"\"' # '''\n\ufeffr\"\"\"doc\n\"\"\" + f'#' + \"\"\"\n\\\"\"\"",
		"s = `a ${b}\n` /* ` */ + @\"c\n\"\"\" + \"\"\"\"\n\"\"\" \"\"\"\"",
	} {
		for ext := range fuzzExts {
			f.Add([]byte(s), uint8(ext), false)
		}
		f.Add([]byte(s), uint8(1), true)
	}
	f.Fuzz(func(t *testing.T, data []byte, ext uint8, strs bool) {
		rel := "x" + fuzzExts[int(ext)%len(fuzzExts)]
		lines := strings.Split(string(data), "\n")
		mk := masker{lang: Language(rel)}
		for i, l := range lines {
			lines[i] = strings.TrimSuffix(l, "\r")
			if m := maskStrings(lines[i]); len(m) != len(lines[i]) {
				t.Fatalf("maskStrings(%q) = %q changes the byte length", lines[i], m)
			}
			if m := mk.line(lines[i]); len(m) != len(lines[i]) {
				t.Fatalf("%s masker: %q = %q changes the byte length", rel, lines[i], m)
			}
		}
		file := scanFile(rel, data, Options{Strings: strs})
		for _, tok := range file.Tokens {
			if tok.Line < 1 || tok.Line > len(lines) {
				t.Fatalf("%+v: line out of range 1..%d", tok, len(lines))
			}
			line := lines[tok.Line-1]
			start := tok.Col - 1
			if start < 0 || start+len(tok.Text) > len(line) || line[start:start+len(tok.Text)] != tok.Text {
				t.Fatalf("%+v does not point into line %q", tok, line)
			}
		}
		for _, a := range file.Allows {
			if a.Line < 1 || a.Line > len(lines) {
				t.Fatalf("%+v: line out of range 1..%d", a, len(lines))
			}
		}
	})
}

// Found while fuzzing: masking rebuilt the whole line per 3dl:allow directive,
// so a long line of directives took quadratic time and memory. Allocated bytes
// are a deterministic proxy for that; wall time would be flaky.
func TestAllowMaskingIsLinear(t *testing.T) {
	line := []byte(strings.Repeat("3dl:allow x ", 1<<16/12))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	scanFile("x.go", line, Options{})
	runtime.ReadMemStats(&after)
	if n := after.TotalAlloc - before.TotalAlloc; n > 32<<20 {
		t.Errorf("scanning a %d KiB line of directives allocated %d MiB", len(line)>>10, n>>20)
	}
}
