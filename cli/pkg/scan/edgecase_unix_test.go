//go:build unix

package scan

import (
	"path/filepath"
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
	type result struct {
		m   *Model
		err error
	}
	done := make(chan result, 1)
	// Walk runs off the test goroutine, where t.Fatal is not allowed.
	go func() { m, err := Walk(dir, Options{}); done <- result{m, err} }()
	select {
	case r := <-done:
		if r.err != nil || len(r.m.Files) != 1 || r.m.Files[0].Path != "a.txt" {
			t.Errorf("Walk = %+v, %v; want only a.txt", r.m, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Walk hung reading a FIFO")
	}
}
