// Package engine runs Rule Packs over a scan model and merges their Findings
// (spec §6 — the pivot). The Rule Pack abstraction is deliberately one
// interface; vocabulary is the only pack in v0.
package engine

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/diff"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// Finding is one avoid word of a Term in one file (see .glossary.yml): where it
// occurs, the canonical Term, the reason.
type Finding struct {
	File          string `json:"file"`
	Line          int    `json:"line"`
	Col           int    `json:"col"`
	Match         string `json:"match"`
	Use           string `json:"use"`
	Reason        string `json:"reason,omitempty"`
	Rule          string `json:"rule"`
	Note          string `json:"note,omitempty"`
	Justification string `json:"suppress_reason,omitempty"` // set on suppressed Findings
	// Locations are every occurrence the Finding covers, by line then column.
	// File/Line/Col/Match are the anchor: Locations[0].
	Locations []Location `json:"locations"`
}

// Location is one occurrence of a Finding's avoid word.
type Location struct {
	Line          int    `json:"line"`
	Col           int    `json:"col"`
	Match         string `json:"match"`
	Note          string `json:"note,omitempty"`
	Justification string `json:"suppress_reason,omitempty"`
}

// FromLocations sets the Finding's own fields from Locations, which must be
// sorted and non-empty: the anchor is the first, with its Justification, and
// the Note is the first one any of them has.
func (f *Finding) FromLocations() {
	a := f.Locations[0]
	f.Line, f.Col, f.Match, f.Justification, f.Note = a.Line, a.Col, a.Match, a.Justification, ""
	for _, l := range f.Locations {
		if f.Note == "" {
			f.Note = l.Note
		}
	}
}

// Message renders the human-readable message for a Finding.
func (f Finding) Message() string {
	return f.MessageWith(func(s string) string { return s })
}

// MessageWith is Message with esc applied to each part taken from the glossary,
// the file or a note, after quoting.
func (f Finding) MessageWith(esc func(string) string) string {
	msg := fmt.Sprintf("%s is on the avoid list — use %s", esc(strconv.Quote(f.Match)), esc(strconv.Quote(f.Use)))
	if f.Reason != "" {
		msg += ": " + esc(f.Reason)
	}
	if f.Note != "" {
		msg += " [" + esc(f.Note) + "]"
	}
	return msg
}

// Pack is one family of deterministic checks (see "rule pack" in .glossary.yml).
// Packs return active and suppressed Findings; diff filtering is applied by
// the engine so every pack gets it for free. Every Finding must carry its
// Locations: diff mode narrows them and drops a Finding left with none.
type Pack interface {
	Name() string
	Check(m *scan.Model) (findings, suppressed []Finding)
}

// Result is a deterministic, sorted run outcome (N1).
type Result struct {
	Findings   []Finding `json:"findings"`
	Suppressed []Finding `json:"suppressed"`
}

// Run executes all packs and, when changed is non-nil, keeps only the locations
// on added/modified lines (F6 diff-only mode).
func Run(m *scan.Model, changed diff.LineSet, packs []Pack) Result {
	var res Result
	for _, p := range packs {
		f, s := p.Check(m)
		res.Findings = append(res.Findings, filter(f, changed)...)
		res.Suppressed = append(res.Suppressed, filter(s, changed)...)
	}
	sortFindings(res.Findings)
	sortFindings(res.Suppressed)
	return res
}

func filter(fs []Finding, changed diff.LineSet) []Finding {
	if changed == nil {
		return fs
	}
	var out []Finding
	for _, f := range fs {
		var locs []Location // a new slice: the pack's stays as it was
		for _, l := range f.Locations {
			if changed[f.File][l.Line] {
				locs = append(locs, l)
			}
		}
		if len(locs) == 0 {
			continue
		}
		// shortcut: a new line reusing a name the file already had is still a
		// Finding (forced reuse); F8 (declaration-aware scanning) is the upgrade.
		f.Locations = locs
		f.FromLocations()
		out = append(out, f)
	}
	return out
}

func sortFindings(fs []Finding) {
	sort.Slice(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Col != b.Col {
			return a.Col < b.Col
		}
		if a.Match != b.Match {
			return a.Match < b.Match
		}
		return a.Use < b.Use
	})
}
