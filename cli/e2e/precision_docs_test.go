package e2e

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
)

// A reviewer needs every location of a grouped Finding to spot a mix of true and
// false positives: one line per location, all led by the anchor's file:line:col.
func TestReviewLinesListEveryLocation(t *testing.T) {
	findings := []engine.Finding{
		{File: "ch09.md", Line: 71, Col: 13, Match: "crash", Use: "panic", Locations: []engine.Location{
			{Line: 71, Col: 13, Match: "crash"},
			{Line: 584, Col: 54, Match: "Crash"},
			{Line: 584, Col: 70, Match: "crashes"},
		}},
		{File: "main.go", Line: 3, Col: 1, Match: "switch", Use: "flag", Locations: []engine.Location{
			{Line: 3, Col: 1, Match: "switch"},
		}},
	}
	got := reviewLines(findings, func(file string, line int) string { return fmt.Sprintf("src %s %d", file, line) })
	want := "ch09.md:71:13\t71:13\tcrash → panic\tsrc ch09.md 71\n" +
		"ch09.md:71:13\t584:54\tCrash → panic\tsrc ch09.md 584\n" +
		"ch09.md:71:13\t584:70\tcrashes → panic\tsrc ch09.md 584\n" +
		"main.go:3:1\t3:1\tswitch → flag\tsrc main.go 3\n"
	if got != want {
		t.Errorf("review file:\n%s\nwant:\n%s", got, want)
	}
}

// The reviewed tally in testdata/precision/README.md is judged by hand; this
// holds its numbers to baseline.json and to each other, without the network.
func TestPrecisionTallyMatchesBaseline(t *testing.T) {
	dir := filepath.Join("testdata", "precision")
	b, err := os.ReadFile(filepath.Join(dir, "baseline.json"))
	if err != nil {
		t.Fatal(err)
	}
	var baseline map[string]precisionSummary
	if err := json.Unmarshal(b, &baseline); err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}

	num := func(cell string) int {
		n, err := strconv.Atoi(strings.Trim(cell, "*"))
		if err != nil {
			t.Fatalf("tally: %q is not a number", cell)
		}
		return n
	}
	rate := regexp.MustCompile(`FP rate (\d+)%`) // the first one in the cell is the current rate
	seen := map[string]bool{}
	var sum, total [3]int // realistic Findings, TP, FP
	totalRows := 0
	for _, line := range strings.Split(string(readme), "\n") {
		// | Repo | Term (avoid) | Kind | Findings | TP | FP | FP cause |
		c := strings.Split(strings.TrimSpace(line), "|")
		if len(c) < 9 {
			continue
		}
		for i := range c {
			c[i] = strings.TrimSpace(c[i])
		}
		repo, kind := c[1], c[3]
		if repo == "**realistic total**" {
			totalRows++
			total = [3]int{num(c[4]), num(c[5]), num(c[6])}
			m := rate.FindStringSubmatch(c[7])
			if m == nil {
				t.Fatalf("realistic total: no \"FP rate N%%\" in %q", c[7])
			}
			if want := int(math.Round(100 * float64(total[2]) / float64(total[0]))); m[1] != strconv.Itoa(want) {
				t.Errorf("realistic total: FP rate %s%%, but %d of %d is %d%%", m[1], total[2], total[0], want)
			}
			continue
		}
		if _, ok := baseline[repo]; !ok {
			continue // the header, or another table
		}
		term, _, _ := strings.Cut(c[2], " (")
		n, tp, fp := num(c[4]), num(c[5]), num(c[6])
		seen[repo+"/"+term] = true
		if want := baseline[repo].Terms[term]; n != want {
			t.Errorf("%s %s: tally has %d Finding(s), baseline.json %d", repo, term, n, want)
		}
		if tp+fp != n {
			t.Errorf("%s %s: TP %d + FP %d is not %d Finding(s)", repo, term, tp, fp, n)
		}
		switch kind {
		case "realistic":
			sum[0], sum[1], sum[2] = sum[0]+n, sum[1]+tp, sum[2]+fp
		case "probe":
		default:
			t.Errorf("%s %s: kind %q, want realistic or probe", repo, term, kind)
		}
	}
	for repo, s := range baseline {
		for term := range s.Terms {
			if !seen[repo+"/"+term] {
				t.Errorf("%s %s: in baseline.json, no row in the tally", repo, term)
			}
		}
	}
	if totalRows != 1 {
		t.Fatalf("tally has %d realistic total rows, want 1", totalRows)
	}
	if total != sum {
		t.Errorf("realistic total (Findings, TP, FP) %v, the realistic rows add up to %v", total, sum)
	}
}
