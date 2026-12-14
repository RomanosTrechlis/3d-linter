// Package vocab is Rule Pack #1 (spec §6): glossary load, avoid-list
// matching with trivial plural/casing variants, scopes, suppressions.
package vocab

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"gopkg.in/yaml.v3"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// Scope is a set of include/exclude globs (doublestar syntax, e.g. "docs/**"),
// relative to the directory holding the glossary.
type Scope struct {
	Include []string `yaml:"include"`
	Exclude []string `yaml:"exclude"`
}

// Match reports whether rel (slash path relative to the glossary dir) is in scope.
func (s *Scope) Match(rel string) bool {
	if s == nil {
		return true
	}
	if len(s.Include) > 0 && !anyMatch(s.Include, rel) {
		return false
	}
	return !anyMatch(s.Exclude, rel)
}

func anyMatch(patterns []string, rel string) bool {
	for _, p := range patterns {
		if ok, _ := doublestar.Match(p, rel); ok {
			return true
		}
	}
	return false
}

// Term is one canonical concept (see .glossary.yml).
type Term struct {
	Use        string   `yaml:"use"`
	Avoid      []string `yaml:"avoid"`
	Allow      []string `yaml:"allow"` // allowed phrases, never flagged (#39)
	Definition string   `yaml:"definition"`
	Reason     string   `yaml:"reason"`
	Scope      *Scope   `yaml:"scope"`
}

// Glossary is the versioned YAML file defining Terms — the single source of
// truth (F1). A repo may hold several; the nearest ancestor owns a file (F2).
type Glossary struct {
	Scope Scope  `yaml:"scope"`
	Terms []Term `yaml:"terms"`

	Dir      string   `yaml:"-"` // slash dir relative to scan root ("" = root)
	Path     string   `yaml:"-"` // for error messages
	Warnings []string `yaml:"-"` // non-fatal glossary problems, shown by the CLI on stderr
}

// Load reads one glossary file. dir is its directory relative to the scan root.
func Load(path, dir string) (*Glossary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	g := &Glossary{Dir: dir, Path: path}
	var probe struct {
		Contexts, Imports yaml.Node
	}
	_ = yaml.Unmarshal(data, &probe) // a malformed file fails in the strict decode below
	if probe.Contexts.Kind != 0 || probe.Imports.Kind != 0 {
		if err := loadContextive(data, g); err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
	} else {
		dec := yaml.NewDecoder(strings.NewReader(string(data)))
		dec.KnownFields(true)
		if err := dec.Decode(g); err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
	}
	index := avoidIndex(g.Terms)
	for i, t := range g.Terms {
		if strings.TrimSpace(t.Use) == "" {
			return nil, fmt.Errorf("%s: terms[%d] is missing `use` (`name` in a Contextive glossary)", path, i)
		}
		for _, w := range t.Avoid {
			k := scan.Key(w)
			if k == "" {
				return nil, fmt.Errorf("%s: terms[%d] (%s) has an empty avoid word", path, i, t.Use)
			}
			if strings.HasSuffix(k, "s") && !strings.HasSuffix(k, "ss") {
				g.Warnings = append(g.Warnings, fmt.Sprintf(
					"%s: avoid %q ends in \"s\" and matches only that exact form — if it is a plural, list the singular (plurals match automatically)", path, w))
			}
			if len(strings.Fields(w)) > 1 {
				g.Warnings = append(g.Warnings, fmt.Sprintf(
					"%s: avoid %q has several words — it matches joined identifiers (%s, %s) but not the separate words in prose",
					path, w, strings.Join(strings.Fields(w), "_"), k))
			}
		}
		for _, a := range t.Allow {
			if problem := phraseProblem(a, &g.Terms[i], index); problem != "" {
				g.Warnings = append(g.Warnings, fmt.Sprintf("%s: use %q: allow %q %s", path, t.Use, a, problem))
			}
		}
	}
	return g, nil
}

// contextiveFile is Contextive's glossary format (F3): contexts of terms keyed
// by `name`. Our keys (avoid, allow, reason, scope) may be added to its terms;
// Contextive's own keys are read and ignored, except definition.
type contextiveFile struct {
	Imports  []string `yaml:"imports"`
	Contexts []struct {
		Name                  string         `yaml:"name"`
		DomainVisionStatement string         `yaml:"domainVisionStatement"`
		Meta                  map[string]any `yaml:"meta"`
		Paths                 []string       `yaml:"paths"`
		Terms                 []struct {
			Name       string         `yaml:"name"`
			Definition string         `yaml:"definition"`
			Examples   []string       `yaml:"examples"`
			Aliases    []string       `yaml:"aliases"`
			Meta       map[string]any `yaml:"meta"`
			Avoid      []string       `yaml:"avoid"`
			Allow      []string       `yaml:"allow"`
			Reason     string         `yaml:"reason"`
			Scope      *Scope         `yaml:"scope"`
		} `yaml:"terms"`
	} `yaml:"contexts"`
}

// loadContextive fills g's Terms from a Contextive glossary. Aliases stay
// allowed: Contextive means words used interchangeably, not words to avoid.
func loadContextive(data []byte, g *Glossary) error {
	var f contextiveFile
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true) // a misspelt avoid must fail, not silently gate nothing
	if err := dec.Decode(&f); err != nil {
		return err
	}
	if len(f.Imports) > 0 {
		g.Warnings = append(g.Warnings, fmt.Sprintf(
			"%s: imports are not followed — 3dl reads only the glossaries in the repo, each for its own folder", g.Path))
	}
	avoids := 0
	for _, c := range f.Contexts {
		if len(c.Paths) > 0 {
			g.Warnings = append(g.Warnings, fmt.Sprintf(
				"%s: context %q: paths are ignored — the glossary applies to its own folder; use scope to narrow it", g.Path, c.Name))
		}
		for _, t := range c.Terms {
			g.Terms = append(g.Terms, Term{Use: t.Name, Avoid: t.Avoid, Allow: t.Allow,
				Definition: t.Definition, Reason: t.Reason, Scope: t.Scope})
			avoids += len(t.Avoid)
		}
	}
	if avoids == 0 {
		g.Warnings = append(g.Warnings, fmt.Sprintf(
			"%s: Contextive glossary with no avoid words, so it flags nothing — add `avoid: [...]` to a term", g.Path))
	}
	return nil
}

// phraseProblem says why an allowed phrase of t cannot do what it says, or "".
func phraseProblem(phrase string, t *Term, index map[string]hit) string {
	words := scan.Words(phrase)
	var live bool   // some run of the words is matched as t's own avoid word
	var first *Term // the earlier Term that took one of t's avoid words
	for i := range words {
		for j := i + 1; j <= len(words); j++ {
			k := scan.Key(strings.Join(words[i:j], ""))
			for _, w := range t.Avoid {
				if !slices.Contains(plurals(scan.Key(w)), k) {
					continue
				}
				if owner := index[k].term; owner == t {
					live = true
				} else {
					first = owner
				}
			}
		}
	}
	switch {
	case !live && first == nil:
		return "contains none of its avoid words"
	case !live:
		return fmt.Sprintf("does nothing: %q lists the same avoid word first; move the phrase there", first.Use)
	}
	key := scan.Key(strings.Join(words, ""))
	for _, w := range t.Avoid {
		if slices.Contains(variants(scan.Key(w)), key) {
			return fmt.Sprintf("is the avoid word %q itself, so every occurrence is allowed", w)
		}
	}
	return ""
}

// Discover finds every .glossary.yml under root, skipping the same
// directories the scanner skips.
func Discover(root string) ([]*Glossary, error) {
	var gs []*Glossary
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil // unreadable entries are not repo content
		}
		if d.IsDir() {
			if path != root && scan.SkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !scan.IsGlossary(d.Name()) {
			return nil
		}
		// Unlike scanned files, a symlinked glossary is followed: a monorepo may
		// share one glossary. A FIFO or device would block the read, so only a
		// regular target is loaded; a broken link still fails in Load.
		if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(rel)
		if dir == "." {
			dir = ""
		}
		g, err := Load(path, dir)
		if err != nil {
			return err
		}
		gs = append(gs, g)
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Deepest first, so the nearest ancestor wins when assigning files.
	sort.SliceStable(gs, func(i, j int) bool { return len(gs[i].Dir) > len(gs[j].Dir) })
	seen := map[string]string{}
	for _, g := range gs {
		// Only the first would own the folder's files; the other would be dead.
		if other, ok := seen[g.Dir]; ok {
			return nil, fmt.Errorf("two glossaries in one folder: %s and %s — keep one per folder", other, g.Path)
		}
		seen[g.Dir] = g.Path
	}
	return gs, nil
}

type hit struct {
	term  *Term
	avoid string
	allow phrases
}

// groupKey keys a file's Finding: its Term and the avoid word that matched.
type groupKey struct {
	term  *Term
	avoid string
}

// phrases are one Term's allowed phrases.
type phrases struct {
	keys  map[string]bool
	words int // length of the longest, in words
	size  int // length of the longest key, in bytes
}

func allowedPhrases(t *Term) phrases {
	p := phrases{keys: map[string]bool{}}
	for _, a := range t.Allow {
		words := scan.Words(a)
		key := scan.Key(strings.Join(words, ""))
		p.keys[key] = true
		p.words, p.size = max(p.words, len(words)), max(p.size, len(key))
	}
	return p
}

// covers reports whether toks[i] sits in one of the allowed phrases.
func (p phrases) covers(toks []scan.Token, i int) bool {
	if partOfRun(p.keys, toks, i, 1, p.words) {
		return true
	}
	// A name longer than any phrase or its plural cannot be part of one, and
	// walking to its end for every hit in it would be quadratic.
	if len(toks[i].Parent) > p.size+2 {
		return false
	}
	// Again with each hyphenated or camelCase name as one word
	// ("callback-based API", "callback URLs"): its whole token follows its
	// sub-words. Collect the words joined to this one, p.words-1 each side.
	j := i
	for toks[j].Parent != "" {
		j++
	}
	named := wholeName(toks, j)
	var buf [16]scan.Token // enough for any real phrase, off the heap
	units := buf[:0]
	for k, last := j-1, j; k >= 0 && len(units) < p.words-1; k-- {
		if toks[k].Parent != "" {
			continue
		}
		if !adjacent(&toks[k], &toks[last]) {
			break
		}
		units, last, named = append(units, toks[k]), k, named || wholeName(toks, k)
	}
	slices.Reverse(units)
	at := len(units)
	units = append(units, toks[j])
	for k, last := j+1, j; k < len(toks) && len(units) < at+p.words; k++ {
		if toks[k].Parent != "" {
			continue
		}
		if !adjacent(&toks[last], &toks[k]) {
			break
		}
		units, last, named = append(units, toks[k]), k, named || wholeName(toks, k)
	}
	// Without such a name among them, the pass above has seen it all.
	return named && partOfRun(p.keys, units, at, 1, p.words)
}

// wholeName reports whether toks[k] is the whole token of the sub-words before it.
func wholeName(toks []scan.Token, k int) bool {
	return toks[k].Parent == "" && k > 0 && toks[k-1].Parent != ""
}

// avoidIndex maps every form of every avoid word to the first Term listing it.
func avoidIndex(terms []Term) map[string]hit {
	m := map[string]hit{}
	for i := range terms {
		t := &terms[i]
		allow := allowedPhrases(t)
		for _, w := range t.Avoid {
			for _, v := range plurals(scan.Key(w)) {
				if _, dup := m[v]; !dup {
					m[v] = hit{term: t, avoid: w, allow: allow}
				}
			}
		}
	}
	return m
}

// Pack implements engine.Pack for the vocabulary rules.
type Pack struct {
	glossaries []*Glossary
	matchers   []map[string]hit  // parallel to glossaries
	useKeys    []map[string]bool // parallel: normalized canonical `use` terms
}

// New builds the pack, pre-compiling one variant→term index per glossary.
func New(gs []*Glossary) *Pack {
	p := &Pack{glossaries: gs}
	for _, g := range gs {
		uk := map[string]bool{}
		for _, t := range g.Terms {
			uk[scan.Key(t.Use)] = true
		}
		p.matchers = append(p.matchers, avoidIndex(g.Terms))
		p.useKeys = append(p.useKeys, uk)
	}
	return p
}

// Name implements engine.Pack.
func (p *Pack) Name() string { return "vocab" }

// Check implements engine.Pack.
func (p *Pack) Check(m *scan.Model) (findings, suppressed []engine.Finding) {
	for _, f := range m.Files {
		fs, ss := p.CheckFile(f)
		findings = append(findings, fs...)
		suppressed = append(suppressed, ss...)
	}
	return findings, suppressed
}

// CheckFile implements engine.FilePack: a file's Findings never depend on
// another file. Safe for concurrent use: it only reads the pack.
func (p *Pack) CheckFile(f scan.File) (findings, suppressed []engine.Finding) {
	gi := p.owner(f.Path)
	if gi < 0 {
		return nil, nil
	}
	g, matcher := p.glossaries[gi], p.matchers[gi]
	rel := relTo(g.Dir, f.Path)
	if !g.Scope.Match(rel) {
		return nil, nil
	}
	lang := scan.Language(f.Path)
	// This file's Findings, by avoid word: index into findings / suppressed.
	active, allowed := map[groupKey]int{}, map[groupKey]int{}
	for i, tok := range f.Tokens {
		h, ok := matcher[tok.Key]
		if !ok || !h.term.Scope.Match(rel) {
			continue
		}
		// A bare reserved word is syntax, not vocabulary; sub-words of an
		// identifier (switchMode) and affixed names (lambda_) stay Findings.
		if tok.Parent == "" && !tok.Affixed && scan.IsReserved(lang, tok.Text) {
			continue
		}
		if p.partOfUseTerm(gi, f.Tokens, i) || h.allow.words > 0 && h.allow.covers(f.Tokens, i) {
			continue
		}
		fd := engine.Finding{
			File: f.Path, Use: h.term.Use, Reason: h.term.Reason,
			Rule: p.Name(),
		}
		if fd.Reason == "" {
			fd.Reason = h.term.Definition
		}
		loc := engine.Location{Line: tok.Line, Col: tok.Col, Match: tok.Text}
		k := groupKey{h.term, h.avoid}
		switch allow := allowFor(f.Allows, tok); {
		case allow != nil && allow.Reason != "":
			loc.Justification = allow.Reason
			suppressed = merge(suppressed, allowed, k, fd, loc)
		case allow != nil:
			loc.Note = "suppression ignored — a reason is required: 3dl:allow " + allow.Word + " -- why"
			findings = merge(findings, active, k, fd, loc)
		default:
			findings = merge(findings, active, k, fd, loc)
		}
	}
	for _, fs := range [][]engine.Finding{findings, suppressed} {
		for i := range fs {
			finish(&fs[i])
		}
	}
	return findings, suppressed
}

// merge adds one occurrence to the Finding fs already holds for its avoid word,
// or appends fd as a new one.
func merge(fs []engine.Finding, index map[groupKey]int, k groupKey, fd engine.Finding, loc engine.Location) []engine.Finding {
	i, ok := index[k]
	if !ok {
		i = len(fs)
		index[k] = i
		fs = append(fs, fd)
	}
	fs[i].Locations = append(fs[i].Locations, loc)
	return fs
}

// finish orders a Finding's locations and derives its own fields from them. A
// sub-word and its whole identifier (user, userS) start at the same column and
// are one occurrence: the longer match stays.
func finish(f *engine.Finding) {
	slices.SortStableFunc(f.Locations, func(a, b engine.Location) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Col, b.Col), cmp.Compare(len(b.Match), len(a.Match)))
	})
	f.Locations = slices.CompactFunc(f.Locations, func(a, b engine.Location) bool {
		return a.Line == b.Line && a.Col == b.Col
	})
	f.FromLocations()
}

// owner returns the index of the nearest-ancestor glossary for path (F2), or
// -1. The nearest ancestor owns the file outright — its scope decides
// inclusion; there is no fall-through to a higher glossary.
func (p *Pack) owner(path string) int {
	for i, g := range p.glossaries {
		if g.Dir == "" || strings.HasPrefix(path, g.Dir+"/") {
			return i
		}
	}
	return -1
}

func relTo(dir, path string) string {
	if dir == "" {
		return path
	}
	return strings.TrimPrefix(path, dir+"/")
}

// partOfUseTerm reports whether the token sits inside one of this glossary's
// canonical `use` terms, so canonical usage is never flagged: with
// `use: vice mark` + `avoid: [mark]`, both `viceMark` and prose "vice mark"
// pass while a bare "mark" still fails.
// ponytail: exact identifier + adjacent word pairs only; 3+-word prose terms
// wait for real demand.
func (p *Pack) partOfUseTerm(gi int, toks []scan.Token, i int) bool {
	return partOfRun(p.useKeys[gi], toks, i, 2, 2)
}

// partOfRun reports whether toks[i] sits in a whole identifier, or in a run of
// minWords to maxWords adjacent words, whose joined key is one of keys (or a
// singular or plural of one).
// shortcut: a wrap joins the last token of line N with the first of line N+1
// (no identifier sub-words). Only a line with no tokens breaks the run (blank,
// bare code fence, table separator row); punctuation, list and table markers
// and sentence ends do not. In code, a single-word identifier has no Parent
// either, so `return transport` above `adapter = …` joins too. Upgrade when a
// real Finding is lost this way.
func partOfRun(keys map[string]bool, toks []scan.Token, i, minWords, maxWords int) bool {
	// The whole identifier is the term (addViceMark is handled below).
	if parent := toks[i].Parent; parent != "" && keys[parent] {
		return true
	}
	first := i
	for first > 0 && i-first+1 < maxWords && adjacent(&toks[first-1], &toks[first]) {
		first--
	}
	// Leftmost start first: most use Terms flag their last word.
	for a := first; a <= i; a++ {
		joined := ""
		for b := a; b < len(toks) && b-a < maxWords && (b == a || adjacent(&toks[b-1], &toks[b])); b++ {
			joined += toks[b].Key
			if b < i || b-a+1 < minWords {
				continue
			}
			for _, v := range variants(joined) {
				if keys[v] {
					return true
				}
			}
		}
	}
	return false
}

// adjacent reports whether next is the word right after tok: in the same
// identifier (gap 0–1 across a case/-/_ boundary), on the same prose line
// (gap 1, the space), or prose wrapped onto the very next line.
func adjacent(tok, next *scan.Token) bool {
	switch next.Line - tok.Line {
	case 0:
		gap := next.Col - (tok.Col + len(tok.Text))
		return tok.Parent == next.Parent && gap >= 0 && gap <= 1
	case 1:
		return tok.Parent == "" && next.Parent == ""
	}
	return false
}

// allowFor returns the first suppression on the token's line that names it.
func allowFor(allows []scan.Allow, tok scan.Token) *scan.Allow {
	for i := range allows {
		a := &allows[i]
		if a.Line != tok.Line {
			continue
		}
		if slices.Contains(variants(scan.Key(a.Word)), tok.Key) {
			return a
		}
	}
	return nil
}

// plurals expands an avoid word to itself plus its trivial plural forms
// (F5: `user` also matches `users` — nothing fancier, precision over recall).
// It never singularizes: `avoid: [news]` must not start matching `new`.
// ponytail: s/es/ies only (English); stemming is explicitly out of scope forever.
func plurals(k string) []string {
	set := []string{k, k + "s"}
	if sibilant(k) {
		set = append(set, k+"es") // box → boxes, but never tim → times
	}
	if strings.HasSuffix(k, "y") {
		set = append(set, k[:len(k)-1]+"ies")
	}
	return set
}

// variants is plurals plus the singular forms. It is only for comparisons
// where being lenient is safe — suppression names and canonical use-term
// protection — never for building the avoid index.
func variants(k string) []string {
	set := plurals(k)
	if strings.HasSuffix(k, "ies") {
		set = append(set, k[:len(k)-3]+"y")
	}
	if strings.HasSuffix(k, "es") && sibilant(k[:len(k)-2]) {
		set = append(set, k[:len(k)-2])
	}
	if strings.HasSuffix(k, "s") && !strings.HasSuffix(k, "ss") {
		set = append(set, k[:len(k)-1])
	}
	return set
}

// sibilant reports whether a word forms its plural with "es".
func sibilant(k string) bool {
	return strings.HasSuffix(k, "s") || strings.HasSuffix(k, "x") || strings.HasSuffix(k, "z") ||
		strings.HasSuffix(k, "ch") || strings.HasSuffix(k, "sh")
}
