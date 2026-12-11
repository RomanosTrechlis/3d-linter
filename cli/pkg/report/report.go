// Package report renders engine Results — rule-pack-agnostic (spec §6).
// Formats: text, json, sarif (F10) and github workflow-command annotations
// (resolves spec open item 3 without the code-scanning upload dependency).
package report

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
)

// Formats lists the supported --format values.
var Formats = []string{"text", "json", "sarif", "github"}

// Render writes res to w in the given format.
func Render(w io.Writer, format string, res engine.Result) error {
	switch format {
	case "text":
		return text(w, res)
	case "json":
		return jsonOut(w, res)
	case "sarif":
		return sarif(w, res)
	case "github":
		return github(w, res)
	default:
		return fmt.Errorf("unknown format %q (want %s)", format, strings.Join(Formats, "|"))
	}
}

func summary(res engine.Result) string {
	s := fmt.Sprintf("%d finding(s)", len(res.Findings))
	if n := len(res.Suppressed); n > 0 {
		s += fmt.Sprintf(", %d suppressed", n)
	}
	return s
}

// maxListed bounds the other lines a Finding's "(also …)" list names.
const maxListed = 10

// grouped renders a Finding once: its message, with the anchor line's note and then
// each other line's, and the list of the lines besides the anchor's, each once.
// item formats one listed line, whose first occurrence is Locations[i]; esc
// escapes the text 3dl did not write.
func grouped(f engine.Finding, item func(line, i int) string, esc func(string) string) (msg, also string) {
	if len(f.Locations) > 0 {
		f.Note = "" // a copy: f.Note may be another line's
		for _, l := range f.Locations {
			if l.Line == f.Line {
				f.Note = cmp.Or(f.Note, l.Note)
			}
		}
	}
	msg = f.MessageWith(esc)
	var items []string
	last, noted, others := f.Line, f.Line, 0
	for i, l := range f.Locations { // sorted by line
		if l.Line != last {
			last = l.Line
			if others++; others <= maxListed {
				items = append(items, item(l.Line, i))
			}
		}
		if l.Note != "" && l.Line != noted {
			noted = l.Line
			msg += fmt.Sprintf(" [line %d: %s]", l.Line, esc(l.Note))
		}
	}
	if others > maxListed {
		items = append(items, "…")
	}
	if others > 0 {
		also = " (also " + strings.Join(items, ", ") + ")"
	}
	return msg, also
}

func lineNumber(line, _ int) string { return strconv.Itoa(line) }

func verbatim(s string) string { return s }

func text(w io.Writer, res engine.Result) error {
	for _, f := range res.Findings {
		msg, also := grouped(f, lineNumber, verbatim)
		fmt.Fprintf(w, "%s:%d:%d: %s [%s]%s\n", f.File, f.Line, f.Col, msg, f.Rule, also)
	}
	if len(res.Findings) == 0 {
		fmt.Fprint(w, "No findings.")
		if n := len(res.Suppressed); n > 0 {
			fmt.Fprintf(w, " (%d suppressed)", n)
		}
		fmt.Fprintln(w)
		return nil
	}
	fmt.Fprintln(w, summary(res))
	return nil
}

func jsonOut(w io.Writer, res engine.Result) error {
	out := struct {
		engine.Result
		Counts map[string]int `json:"counts"`
	}{res, map[string]int{"findings": len(res.Findings), "suppressed": len(res.Suppressed)}}
	if out.Findings == nil {
		out.Findings = []engine.Finding{}
	}
	if out.Suppressed == nil {
		out.Suppressed = []engine.Finding{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// --- SARIF 2.1.0 (minimal) ---

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}
type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}
type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}
type sarifDriver struct {
	Name           string      `json:"name"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}
type sarifRule struct {
	ID        string    `json:"id"`
	ShortDesc sarifText `json:"shortDescription"`
}
type sarifText struct {
	Text string `json:"text"`
}
type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   sarifText       `json:"message"`
	Locations []sarifLocation `json:"locations"`
	// Uncapped, though GitHub shows at most 100 per result.
	RelatedLocations []sarifLocation    `json:"relatedLocations,omitempty"`
	Suppressions     []sarifSuppression `json:"suppressions"` // [] if none: SARIF wants it on every result or no result
}
type sarifLocation struct {
	ID               int `json:"id,omitempty"` // what a message link points at
	PhysicalLocation struct {
		ArtifactLocation struct {
			URI string `json:"uri"`
		} `json:"artifactLocation"`
		Region struct {
			StartLine   int `json:"startLine"`
			StartColumn int `json:"startColumn"`
		} `json:"region"`
	} `json:"physicalLocation"`
	Message *sarifText `json:"message,omitempty"`
}
type sarifSuppression struct {
	Kind          string `json:"kind"`
	Justification string `json:"justification,omitempty"`
}

var ruleDescriptions = map[string]string{
	"vocab": "Domain vocabulary: term is on the glossary avoid list",
}

var braceEscaper = strings.NewReplacer(`{`, `{{`, `}`, `}}`)
var linkEscaper = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`, `{`, `{{`, `}`, `}}`)

// sarifEscape keeps text literal in a SARIF message string, where {0} is a
// placeholder (3.11.5) and [text](id) a link (3.11.6). \ [ ] need escaping only
// in link text, so text that cannot form a link keeps them as written.
func sarifEscape(s string) string {
	if strings.Contains(s, "](") {
		return linkEscaper.Replace(s)
	}
	return braceEscaper.Replace(s)
}

func sarifAt(path string, line, col int) sarifLocation {
	var loc sarifLocation
	// String percent-encodes, and prefixes ./ where a colon would read as a scheme.
	loc.PhysicalLocation.ArtifactLocation.URI = (&url.URL{Path: path}).String()
	loc.PhysicalLocation.Region.StartLine = line
	loc.PhysicalLocation.Region.StartColumn = col
	return loc
}

// suppressions is one entry per distinct reason, in location order.
func suppressions(f engine.Finding) []sarifSuppression {
	locs := f.Locations
	if len(locs) == 0 {
		locs = []engine.Location{{Justification: f.Justification}}
	}
	var out []sarifSuppression
	for _, l := range locs {
		s := sarifSuppression{Kind: "inSource", Justification: l.Justification}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func sarif(w io.Writer, res engine.Result) error {
	log := sarifLog{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs: []sarifRun{{
			Tool:    sarifTool{Driver: sarifDriver{Name: "3dl", InformationURI: "https://github.com/RomanosTrechlis/3d-linter", Rules: []sarifRule{}}},
			Results: []sarifResult{},
		}},
	}
	seen := map[string]bool{}
	addRule := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		desc := ruleDescriptions[id]
		if desc == "" {
			desc = id
		}
		log.Runs[0].Tool.Driver.Rules = append(log.Runs[0].Tool.Driver.Rules, sarifRule{ID: id, ShortDesc: sarifText{Text: desc}})
	}
	add := func(f engine.Finding, sup []sarifSuppression) {
		addRule(f.Rule)
		// Code scanning shows a related location only if the message links to
		// it; its id is its index in Locations.
		msg, also := grouped(f, func(line, i int) string { return fmt.Sprintf("[%d](%d)", line, i) }, sarifEscape)
		r := sarifResult{RuleID: f.Rule, Level: "error", Message: sarifText{Text: msg + also}, Suppressions: sup}
		r.Locations = []sarifLocation{sarifAt(f.File, f.Line, f.Col)}
		for i := 1; i < len(f.Locations); i++ {
			l := f.Locations[i]
			rel := sarifAt(f.File, l.Line, l.Col)
			rel.ID = i
			if l.Note != "" {
				rel.Message = &sarifText{Text: sarifEscape(l.Note)}
			}
			r.RelatedLocations = append(r.RelatedLocations, rel)
		}
		log.Runs[0].Results = append(log.Runs[0].Results, r)
	}
	for _, f := range res.Findings {
		add(f, []sarifSuppression{})
	}
	for _, f := range res.Suppressed {
		add(f, suppressions(f))
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(log)
}

// --- GitHub workflow commands ---

var propEscaper = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
var msgEscaper = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")

func github(w io.Writer, res engine.Result) error {
	for _, f := range res.Findings {
		msg, also := grouped(f, lineNumber, verbatim)
		fmt.Fprintf(w, "::error file=%s,line=%d,col=%d,title=3D-Linter (%s)::%s\n",
			propEscaper.Replace(f.File), f.Line, f.Col, propEscaper.Replace(f.Rule), msgEscaper.Replace(msg+also))
	}
	fmt.Fprintln(w, summary(res))
	return nil
}
