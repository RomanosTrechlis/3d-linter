package vocab

import (
	"os"
	"path/filepath"
	"testing"
)

const glossaryYAML = "terms:\n  - use: practitioner\n    avoid: [user]\n"

// A glossary may be spelled .glossary.yaml (issue #2).
func TestDiscoverYAMLExtension(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "svc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "svc", ".glossary.yaml"),
		[]byte(glossaryYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	gs, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 1 || gs[0].Dir != "svc" || gs[0].Terms[0].Use != "practitioner" {
		t.Fatalf("Discover = %+v, want the svc/.glossary.yaml glossary", gs)
	}
}

// Scanned files are never followed through symlinks, but a symlinked glossary
// is: a monorepo may share one glossary (documented in cli/README.md).
func TestDiscoverFollowsSymlinkedGlossary(t *testing.T) {
	shared := t.TempDir()
	target := filepath.Join(shared, "g.yml")
	if err := os.WriteFile(target, []byte(glossaryYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Symlink(target, filepath.Join(root, ".glossary.yml")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	gs, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 1 || gs[0].Terms[0].Use != "practitioner" {
		t.Fatalf("Discover = %+v, want the linked glossary", gs)
	}
}
