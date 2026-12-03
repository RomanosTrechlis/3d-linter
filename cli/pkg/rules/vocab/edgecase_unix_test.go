//go:build unix

package vocab

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A FIFO named like a glossary would block Load forever.
func TestDiscoverSkipsFIFOGlossary(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".glossary.yml"), []byte(glossaryYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "sub", ".glossary.yml"), 0o644); err != nil {
		t.Skipf("cannot create a FIFO here: %v", err)
	}
	type result struct {
		gs  []*Glossary
		err error
	}
	done := make(chan result, 1)
	go func() { gs, err := Discover(root); done <- result{gs, err} }()
	select {
	case r := <-done:
		if r.err != nil || len(r.gs) != 1 || r.gs[0].Dir != "" {
			t.Errorf("Discover = %+v, %v; want only the root glossary", r.gs, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Discover hung reading a FIFO")
	}
}
