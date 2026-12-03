package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// N3: diff-only mode stays under a second on a typical PR. A ~5,000-file repo
// with one changed file must not be read whole; the budget is generous because
// a regression to scanning everything costs several seconds, not milliseconds.
func TestDiffModeTimeBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a 5,000-file git repo")
	}
	if exec.Command("git", "--version").Run() != nil {
		t.Skip("git not installed")
	}
	const files, budget = 5000, time.Second
	root := t.TempDir()
	body := strings.Repeat("// getAccountName returns the display name for an account record.\n"+
		"func getAccountName(id string) string { return names[id] }\n", 40)
	for i := range files {
		p := filepath.Join(root, fmt.Sprintf("pkg%03d", i/50), fmt.Sprintf("file%04d.go", i))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeTree(t, root, map[string]string{".glossary.yml": glossary})
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "base")
	writeTree(t, root, map[string]string{"pkg050/file2500.go": body + "// the user\n"})

	// Best of three: the budget guards the code path, not a noisy machine.
	best := time.Hour
	for range 3 {
		start := time.Now()
		out, errOut, code := run(t, root, nil, "check", "--diff", "HEAD")
		best = min(best, time.Since(start))
		if code != 1 || !strings.Contains(out, "pkg050/file2500.go:81:") || !strings.Contains(out, "1 finding(s)") {
			t.Fatalf("exit %d, want 1 with the one new finding\n%s%s", code, out, errOut)
		}
	}
	t.Logf("3dl check --diff HEAD on %d files: %v (best of 3)", files, best)
	if best > budget {
		t.Errorf("diff mode took %v, budget %v (N3)", best, budget)
	}
}
