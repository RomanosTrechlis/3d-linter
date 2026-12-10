package scan

import (
	"slices"
	"testing"
)

// maskStrings masks one line on its own: the line-local masker.
func maskStrings(line string) string { return (&masker{}).line(line) }

// A lone backtick in a /* */ comment opens no raw string; the comment's end
// returns to code, where a backtick does.
func TestMaskBlockCommentOpensNoString(t *testing.T) {
	src := "/* a ` tick\nkeep */ var s = `mask\nmask`\nkeep()\n"
	f := scanFile("x.go", []byte(src), Options{})
	if got := tokenPositions(f, "mask"); len(got) > 0 {
		t.Errorf("string content scanned at %v", got)
	}
	if got, want := tokenPositions(f, "keep"), []string{"2:1", "4:1"}; !slices.Equal(got, want) {
		t.Errorf("keep Tokens at %v, want %v", got, want)
	}
}
