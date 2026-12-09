package scan

import "testing"

func TestLanguage(t *testing.T) {
	for path, want := range map[string]string{
		"main.go": "go", "a/b/App.TSX": "javascript", "x.mjs": "javascript",
		"tools/gen.py": "python", "Svc.java": "java", "Repo.cs": "csharp",
		"README.md": "", "Makefile": "", "go.mod": "", "a.go/notes.txt": "",
	} {
		if got := Language(path); got != want {
			t.Errorf("Language(%q) = %q, want %q", path, got, want)
		}
	}
}
