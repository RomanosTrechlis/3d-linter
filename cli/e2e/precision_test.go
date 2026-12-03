package e2e

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/precision/baseline.json from this run")

// Pinned so the baseline only moves when 3dl or a glossary changes.
var precisionRepos = []struct{ name, url, commit string }{
	{"cobra", "https://github.com/spf13/cobra", "adbc8813901bba65827259daa8e22ff94ec1f30e"},      // Go
	{"zustand", "https://github.com/pmndrs/zustand", "e76346b36c1e29e4de747996748fda3b22cda6d9"}, // TypeScript
	{"requests", "https://github.com/psf/requests", "3c7baaa05ab4aa49cc819ce3a819d260de19c157"},  // Python
	{"book", "https://github.com/rust-lang/book", "c976903459e37407cfa6964530ea3469957b3549"},    // docs-heavy (Markdown)
}

type precisionSummary struct {
	Commit string         `json:"commit"`
	Total  int            `json:"total"`
	Terms  map[string]int `json:"terms"` // canonical use → findings
}

// TestPrecision measures N2 on real code: it clones each pinned repo, audits it
// with the glossary in testdata/precision/<name>.yml and compares the findings
// per repo and term with baseline.json. It needs the network and minutes, so it
// runs only with PRECISION=1 and never in CI.
func TestPrecision(t *testing.T) {
	if os.Getenv("PRECISION") != "1" {
		t.Skip("set PRECISION=1 to run the precision baseline (clones repos from GitHub)")
	}
	cache := os.Getenv("PRECISION_CACHE")
	if cache == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		cache = filepath.Join(dir, "3dl-precision")
	}
	baselinePath := filepath.Join("testdata", "precision", "baseline.json")
	got := map[string]precisionSummary{}
	for _, r := range precisionRepos {
		repo := filepath.Join(cache, r.name)
		checkout(t, repo, r.url, r.commit)
		glossaryPath, err := filepath.Abs(filepath.Join("testdata", "precision", r.name+".yml"))
		if err != nil {
			t.Fatal(err)
		}
		out, errOut, code := run(t, repo, nil, "audit", "--format", "json", "--glossary", glossaryPath)
		if code != 0 {
			t.Fatalf("%s: audit exit %d\n%s", r.name, code, errOut)
		}
		var res struct {
			Findings []struct {
				File  string `json:"file"`
				Line  int    `json:"line"`
				Col   int    `json:"col"`
				Match string `json:"match"`
				Use   string `json:"use"`
			} `json:"findings"`
		}
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		s := precisionSummary{Commit: r.commit, Total: len(res.Findings), Terms: map[string]int{}}
		// One line per finding with its source line, for reviewing false positives by eye.
		var review strings.Builder
		for _, f := range res.Findings {
			s.Terms[f.Use]++
			fmt.Fprintf(&review, "%s:%d:%d\t%s → %s\t%s\n", f.File, f.Line, f.Col, f.Match, f.Use,
				sourceLine(filepath.Join(repo, filepath.FromSlash(f.File)), f.Line))
		}
		got[r.name] = s
		reviewPath := filepath.Join(cache, r.name+".findings.tsv")
		if err := os.WriteFile(reviewPath, []byte(review.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%-9s %4d finding(s) %v — review: %s", r.name, s.Total, s.Terms, reviewPath)
	}

	if *update {
		b, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(baselinePath, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	var want map[string]precisionSummary
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	for _, r := range precisionRepos {
		g, w := got[r.name], want[r.name]
		if w.Commit != g.Commit {
			t.Errorf("%s: baseline is for commit %q, the pin is %q (run with -update)", r.name, w.Commit, g.Commit)
		}
		terms := map[string]bool{}
		for k := range g.Terms {
			terms[k] = true
		}
		for k := range w.Terms {
			terms[k] = true
		}
		keys := make([]string, 0, len(terms))
		for k := range terms {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if g.Terms[k] != w.Terms[k] {
				t.Errorf("%s: term %q: %d finding(s), baseline %d", r.name, k, g.Terms[k], w.Terms[k])
			}
		}
	}
}

// checkout leaves dir at commit, cloning only that commit on first use.
func checkout(t *testing.T, dir, url, commit string) {
	t.Helper()
	if out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output(); err == nil &&
		strings.TrimSpace(string(out)) == commit {
		return
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q")
	git(t, dir, "fetch", "-q", "--depth", "1", url, commit)
	git(t, dir, "checkout", "-q", "FETCH_HEAD")
}

func sourceLine(path string, n int) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 1<<20)
	for i := 1; sc.Scan(); i++ {
		if i == n {
			return strings.TrimSpace(sc.Text())
		}
	}
	return ""
}
