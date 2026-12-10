package scan

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Changelogs record the past and legitimately name avoid words, so they are
// never scanned (#41).

var changelogNames = []string{
	"CHANGELOG", "CHANGES", "HISTORY", "NEWS", "RELEASES", "RELEASE-NOTES", "RELEASE_NOTES",
}

func TestIsChangelogNames(t *testing.T) {
	for _, n := range changelogNames {
		mixed := n[:1] + strings.ToLower(n[1:])
		for _, rel := range []string{n + ".md", strings.ToLower(n) + ".md", mixed + ".md"} {
			if !IsChangelog(rel) {
				t.Errorf("IsChangelog(%q) = false, want true", rel)
			}
		}
	}
}

func TestIsChangelogExtensions(t *testing.T) {
	for _, n := range changelogNames {
		for _, ext := range []string{"", ".md", ".markdown", ".rst", ".txt", ".adoc", ".MD", ".Rst"} {
			if !IsChangelog(n + ext) {
				t.Errorf("IsChangelog(%q) = false, want true", n+ext)
			}
		}
	}
}

func TestIsChangelogNestedPath(t *testing.T) {
	for _, rel := range []string{"docs/HISTORY.md", "a/b/c/changelog", "news/NEWS.rst"} {
		if !IsChangelog(rel) {
			t.Errorf("IsChangelog(%q) = false, want true", rel)
		}
	}
}

func TestIsChangelogRejects(t *testing.T) {
	for _, rel := range []string{
		// code
		"history.go", "news.ts", "changes.py", "releases.rb", "docs/changelog.js",
		// not in the prose extension list
		"CHANGELOG.mdx", "HISTORY.html",
		// near-misses
		"CHANGELOG-tool.md", "history-of-x.md", "NEWSLETTER.md", "MY-CHANGES.md",
		"RELEASE.md", "RELEASE NOTES.md", "CHANGELOG.old.md",
		// directories are not matched
		"news/item.md", "HISTORY/a.go", "changes.md/item.md",
		"", "README.md",
	} {
		if IsChangelog(rel) {
			t.Errorf("IsChangelog(%q) = true, want false", rel)
		}
	}
}

// changelogTree writes changelogs, which hold "pastword", next to files that
// only look like them, which hold "liveword".
func changelogTree(t *testing.T) (root string, changelogs, scanned []string) {
	t.Helper()
	root = t.TempDir()
	changelogs = []string{"CHANGELOG.md", "RELEASES", "docs/HISTORY.md", "sub/release-notes.txt", "news/NEWS.adoc"}
	scanned = []string{"HISTORY/a.go", "NEWSLETTER.md", "changes.md/item.md", "history.go", "news/item.md"}
	write := func(rel, content string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range changelogs {
		write(rel, "pastword\n3dl:allow pastword -- on record\n")
	}
	for _, rel := range scanned {
		write(rel, "// liveword\n")
	}
	return root, changelogs, scanned
}

func checkScanned(t *testing.T, m *Model, want []string) {
	t.Helper()
	var got []string
	for _, f := range m.Files {
		got = append(got, f.Path)
		if keysOf(f.Tokens)["pastword"] {
			t.Errorf("changelog token reached the Model from %s", f.Path)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("scanned files = %v, want %v", got, want)
	}
}

func TestWalkSkipsChangelogs(t *testing.T) {
	root, _, scanned := changelogTree(t)
	m, err := Walk(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	checkScanned(t, m, scanned)
}

// Diff-only mode: a changelog that is part of the change is still skipped.
func TestWalkSkipsChangelogsWithOnly(t *testing.T) {
	root, changelogs, _ := changelogTree(t)
	changed := append([]string{"history.go"}, changelogs...)
	m, err := Walk(root, Options{Only: func(rel string) bool { return slices.Contains(changed, rel) }})
	if err != nil {
		t.Fatal(err)
	}
	checkScanned(t, m, []string{"history.go"})
}
