package vocab

import (
	"os"
	"path/filepath"
	"testing"
)

// A glossary may be spelled .glossary.yaml (issue #2).
func TestDiscoverYAMLExtension(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "svc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "svc", ".glossary.yaml"),
		[]byte("terms:\n  - use: practitioner\n    avoid: [user]\n"), 0o644); err != nil {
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
