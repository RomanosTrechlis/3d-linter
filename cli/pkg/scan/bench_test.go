package scan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// benchSource is a plausible source file: camelCase and snake_case identifiers,
// comments, string literals and a suppression, so every tokenizer path runs.
func benchSource(i int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "// Package svc%d handles the user profile and billing flows.\npackage svc%d\n\n", i, i)
	for j := range 20 {
		fmt.Fprintf(&b, "// getUserName%d returns the display name for an end_user record.\n", j)
		fmt.Fprintf(&b, "func getUserName%d(ctx context.Context, userID string) (string, error) {\n", j)
		fmt.Fprintf(&b, "\tlog.Printf(\"looking up user %%s in HTTPServer cache\", userID)\n")
		fmt.Fprintf(&b, "\treturn black_list[userID], nil // 3dl:allow user -- legacy field\n}\n\n")
	}
	return b.String()
}

// writeBenchTree writes n source files spread over n/50 directories.
func writeBenchTree(b *testing.B, n int) string {
	b.Helper()
	root := b.TempDir()
	for i := range n {
		p := filepath.Join(root, fmt.Sprintf("pkg%03d", i/50), fmt.Sprintf("file%04d.go", i))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(benchSource(i)), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	return root
}

// BenchmarkWalk is a full audit's scan: walk, read and tokenize every file.
func BenchmarkWalk(b *testing.B) {
	root := writeBenchTree(b, 1000)
	b.ResetTimer()
	for range b.N {
		if _, err := Walk(root, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkWalkOnly is diff-only mode: walk everything, read one file.
func BenchmarkWalkOnly(b *testing.B) {
	root := writeBenchTree(b, 1000)
	only := func(rel string) bool { return rel == "pkg010/file0500.go" }
	b.ResetTimer()
	for range b.N {
		if _, err := Walk(root, Options{Only: only}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkScanFile is tokenizing alone, without the filesystem.
func BenchmarkScanFile(b *testing.B) {
	data := []byte(benchSource(0))
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for range b.N {
		scanFile("svc/a.go", data, Options{})
	}
}
