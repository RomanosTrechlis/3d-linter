//go:build unix

package scan

import (
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

// Reading a FIFO blocks until a writer appears, so the scanner must not open it.
func TestFIFOIsSkipped(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), []byte("user\n"))
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.txt"), 0o644); err != nil {
		t.Skipf("cannot create a FIFO here: %v", err)
	}
	done := make(chan []string, 1)
	go func() { done <- paths(t, dir) }()
	select {
	case got := <-done:
		if !slices.Equal(got, []string{"a.txt"}) {
			t.Errorf("scanned %v, want only a.txt", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Walk hung reading a FIFO")
	}
}
