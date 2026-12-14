package scan

import "testing"

// Every extension's grammar loads and its declaration query compiles: a bad
// query would silently turn F8 off for that language.
func TestDeclQueriesCompile(t *testing.T) {
	for ext, g := range declByExt {
		if _, err := loadDecl(ext, g); err != nil {
			t.Errorf("%s: %v", ext, err)
		}
	}
}
