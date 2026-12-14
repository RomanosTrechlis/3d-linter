package e2e

import (
	"strings"
	"testing"
)

// Paths the coverage report (E2E_COVER_DIR) showed TestCLI never reached.
func TestCLIPaths(t *testing.T) {
	dirty := map[string]string{".glossary.yml": glossary, "a.go": "// the user\n"}
	cases := []cliCase{
		// Glossary features.
		{name: "glossary scope excludes a folder", files: map[string]string{
			".glossary.yml": "scope:\n  exclude: [\"gen/**\"]\n" + glossary,
			"gen/a.go":      "// user\n", "b.go": "// user\n"},
			args: []string{"check"}, code: 1, out: []string{"b.go:1:4:", "1 finding(s)"}, notOut: []string{"gen/a.go"}},
		{name: "glossary scope include limits the scan", files: map[string]string{
			".glossary.yml": "scope:\n  include: [\"src/**\"]\n" + glossary,
			"src/a.go":      "// user\n", "b.go": "// user\n"},
			args: []string{"check"}, code: 1, out: []string{"src/a.go:1:4:", "1 finding(s)"}, notOut: []string{"b.go"}},
		{name: "term scope excludes a folder", files: map[string]string{
			".glossary.yml": glossary + "    scope:\n      exclude: [\"auth/**\"]\n",
			"auth/a.go":     "// user\n", "b.go": "// user\n"},
			args: []string{"check"}, code: 1, out: []string{"b.go:1:4:", "1 finding(s)"}, notOut: []string{"auth/a.go"}},
		{name: "canonical use term is not flagged", files: map[string]string{
			".glossary.yml": "terms:\n  - use: vice mark\n    avoid: [mark]\n",
			"a.go":          "var viceMark = 1 // the vice mark\n// a mark\n"},
			args: []string{"check"}, code: 1, out: []string{"a.go:2:6:", "1 finding(s)"}},
		{name: "plural -ies form matches", files: map[string]string{
			".glossary.yml": "terms:\n  - use: record\n    avoid: [entry]\n", "a.go": "// entries\n"},
			args: []string{"check"}, code: 1, out: []string{`"entries"`}},
		{name: "suppression naming the plural covers the singular", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow users -- legacy API field\n"},
			args: []string{"check"}, out: []string{"No findings. (1 suppressed)"}},
		{name: "suppressions naming -ies and -es plurals cover the singular", files: map[string]string{
			".glossary.yml": "terms:\n  - use: record\n    avoid: [entry, box]\n",
			"a.go":          "type entry int // 3dl:allow entries -- legacy\ntype box int // 3dl:allow boxes -- legacy\n"},
			args: []string{"check"}, out: []string{"No findings. (2 suppressed)"}},
		{name: "a file no glossary owns is not checked", files: map[string]string{
			"svc/.glossary.yml": glossary, "svc/b.go": "// user\n", "a.go": "// user\n"},
			args: []string{"check"}, code: 1, out: []string{"svc/b.go:1:4:", "1 finding(s)"}},
		{name: "summary counts suppressed", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\n// user\n"},
			args: []string{"check"}, code: 1, out: []string{"1 finding(s), 1 suppressed"}},
		// GitHub code scanning ignores `suppressions` and opens an alert, so they are opt-in (#65).
		{name: "sarif leaves suppressed findings out", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\n"},
			args:   []string{"check", "--format", "sarif"},
			out:    []string{`"rules": []`, `"results": []`},
			notOut: []string{"inSource", "legacy API field"}},
		{name: "sarif keeps the active finding", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\n// user\n"},
			args: []string{"check", "--format", "sarif"}, code: 1,
			out:    []string{`"startLine": 2`, `"suppressions": []`},
			notOut: []string{`"startLine": 1`, "inSource", "legacy API field"}},
		{name: "audit sarif leaves suppressed findings out", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\n"},
			args: []string{"audit", "--format", "sarif"}, out: []string{`"results": []`}},
		{name: "check --sarif-suppressed keeps them", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\n// user\n"},
			args: []string{"check", "--format", "sarif", "--sarif-suppressed"}, code: 1,
			out: []string{`"startLine": 1`, `"startLine": 2`, `"kind": "inSource"`, `"justification": "legacy API field"`}},
		{name: "audit --sarif-suppressed keeps them", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\n"},
			args: []string{"audit", "--format", "sarif", "--sarif-suppressed"},
			out:  []string{`"kind": "inSource"`, `"justification": "legacy API field"`}},
		{name: "json still carries suppressed findings", files: map[string]string{".glossary.yml": glossary,
			"a.go": "type user int // 3dl:allow user -- legacy API field\n"},
			args: []string{"check", "--format", "json"}, out: []string{`"suppress_reason": "legacy API field"`, `"suppressed": 1`}},
		{name: "json on a clean tree has empty arrays", files: map[string]string{".glossary.yml": glossary, "a.go": "// ok\n"},
			args: []string{"check", "--format", "json"}, out: []string{`"findings": [],`, `"suppressed": []`}},

		// Scanner heuristics.
		{name: "apostrophe does not open a string", files: map[string]string{".glossary.yml": glossary,
			"a.go": "// don't call the user\n"}, args: []string{"check"}, code: 1, out: []string{"a.go:1:19:"}},
		{name: "escaped quote stays inside the string", files: map[string]string{".glossary.yml": glossary,
			"a.go": "x := \"a\\\" user\"\n"}, args: []string{"check"}, out: []string{"No findings."}},
		{name: "binary files are skipped", files: map[string]string{".glossary.yml": glossary,
			"a.dat": "user\x00\n"}, args: []string{"check"}, out: []string{"No findings."}},

		{name: "files over 1 MiB are skipped", files: map[string]string{".glossary.yml": glossary,
			"big.txt": strings.Repeat("a", 1100000) + " user\n"}, args: []string{"check"}, out: []string{"No findings."}},

		// Errors exit 2 with a message on stderr.
		{name: "missing path", files: dirty, args: []string{"check", "nope"}, code: 2, errOut: []string{"nope"}},
		{name: "missing --glossary file", files: dirty, args: []string{"check", "--glossary", "nope.yml"},
			code: 2, errOut: []string{"nope.yml"}},
		{name: "term without use", files: map[string]string{".glossary.yml": "terms:\n  - avoid: [user]\n"},
			args: []string{"check"}, code: 2, errOut: []string{"terms[0] is missing `use`"}},
		{name: "audit on a missing path", files: dirty, args: []string{"audit", "nope"}, code: 2, errOut: []string{"nope"}},
		{name: "audit with an unknown format", files: dirty, args: []string{"audit", "--format", "xml"},
			code: 2, errOut: []string{`unknown format "xml"`}},
		{name: "init over a file", files: map[string]string{"x": ""}, args: []string{"init", "x"},
			code: 2, errOut: []string{"mkdir x"}},

		// Diff-only mode against real git.
		{name: "diff ignores deleted lines", files: map[string]string{".glossary.yml": glossary, "a.go": "// user\n// gone\n"},
			change: map[string]string{"a.go": "// user\n"}, args: []string{"check", "--diff", "HEAD"}, out: []string{"No findings."}},
		{name: "diff with a deleted file", files: map[string]string{".glossary.yml": glossary, "gone.go": "// user\n", "a.go": "// ok\n"},
			change: map[string]string{"a.go": "// ok\n// user\n"}, remove: []string{"gone.go"},
			args: []string{"check", "--diff", "HEAD"}, code: 1, out: []string{"a.go:2:", "1 finding(s)"}},
		{name: "diff on a quoted path", posix: true, files: map[string]string{".glossary.yml": glossary, `q"a.go`: "// ok\n"},
			change: map[string]string{`q"a.go`: "// ok\n// user\n"}, args: []string{"check", "--diff", "HEAD"},
			code: 1, out: []string{`q"a.go:2:`}},
		{name: "diff counts the last line of an untracked file without a newline", files: map[string]string{".glossary.yml": glossary},
			change: map[string]string{"new.go": "// ok\n// user"}, args: []string{"check", "--diff", "HEAD"},
			code: 1, out: []string{"new.go:2:"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { runCase(t, c) })
	}
}
