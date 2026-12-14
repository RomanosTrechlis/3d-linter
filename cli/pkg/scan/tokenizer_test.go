package scan

import (
	"regexp"
	"slices"
	"testing"
)

// rawTokenRe is the regexp nextRaw replaced; it stays as the reference.
var rawTokenRe = regexp.MustCompile(`\p{L}[\p{L}\p{M}\p{N}]*(?:[-_][\p{L}\p{M}\p{N}]+)*`)

func rawSpans(s string) [][]int {
	var out [][]int
	for start, end := nextRaw(s, 0); start >= 0; start, end = nextRaw(s, end) {
		out = append(out, []int{start, end})
	}
	return out
}

// Long runs stay local: go test ./pkg/scan -run '^$' -fuzz FuzzNextRaw -fuzztime 60s
func FuzzNextRaw(f *testing.F) {
	for _, s := range []string{
		"", "a", "é", "1abc", "getUserName black-list HTTPServer", "a_1 a- -a a__b a-_b",
		"ο ΧΡΉΣΤΗΣ getΧρήστης café_naïve été", "\xff\xfea\xc3", "x٣y ⅷa a⁄b", "日本語_テスト",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := rawSpans(s), rawTokenRe.FindAllStringIndex(s, -1); !slices.EqualFunc(got, want, slices.Equal) {
			t.Fatalf("nextRaw(%q) = %v, regexp = %v", s, got, want)
		}
	})
}

func TestKeyPlainIsUnchanged(t *testing.T) {
	for _, s := range []string{"user", "user2", "a.b", ""} {
		if got := Key(s); got != s {
			t.Errorf("Key(%q) = %q", s, got)
		}
	}
	for s, want := range map[string]string{"User": "user", "black_list": "blacklist", "a b": "ab", "ΧΡΉΣΤΗΣ": "χρήστησ"} {
		if got := Key(s); got != want {
			t.Errorf("Key(%q) = %q, want %q", s, got, want)
		}
	}
}
