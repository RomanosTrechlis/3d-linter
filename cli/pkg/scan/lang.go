package scan

import (
	"path/filepath"
	"strings"
)

// Language returns the programming language of a file, judged by its
// extension alone; "" for prose and anything unrecognized. Reserved-word
// exemptions (#31) and multi-line string masking (#32) key on it.
// TypeScript shares JavaScript's entry: one reserved-word list covers both.
func Language(path string) string {
	return langByExt[strings.ToLower(filepath.Ext(path))]
}

var langByExt = map[string]string{
	".go": "go",
	".js": "javascript", ".jsx": "javascript", ".mjs": "javascript", ".cjs": "javascript",
	".ts": "javascript", ".tsx": "javascript",
	".py":   "python",
	".java": "java",
	".cs":   "csharp",
}
