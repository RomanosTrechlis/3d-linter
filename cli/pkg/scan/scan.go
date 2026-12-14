// Package scan walks a source tree and extracts word-level tokens from
// identifiers and prose (F4). Language-agnostic regex extraction; in code,
// declaration awareness (F8, decl.go) drops names that are only referenced.
package scan

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

// Model is the parsed source tree every Rule Pack consumes (spec §6).
type Model struct {
	Root  string
	Files []File // empty when Stream handed the files out one by one
	// Languages is the scan.Language of every file the walk visits, including
	// files diff-only mode skips reading (non-empty languages only).
	Languages map[string]bool
}

// File is one scanned file with its tokens and inline suppressions.
type File struct {
	Path   string // slash-separated, relative to Root
	Tokens []Token
	Allows []Allow
}

// Token is one matchable unit: a sub-word of a split identifier
// ("getUserName" → get, User, Name) or a whole separator-joined identifier
// with separators collapsed ("black_list" → key "blacklist") so compound
// avoid terms match too.
type Token struct {
	Text   string // as written in the source
	Key    string // lowercased, separators removed — what matching runs on
	Line   int    // 1-based
	Col    int    // 1-based byte column
	Parent string // for identifier sub-words: the whole identifier's key ("" otherwise)
	// Affixed: a `_` or `$` touches the word in the source, so it is part of a
	// longer name than Text shows (lambda_, $class). Single-word tokens only.
	Affixed bool
}

// Allow is one inline suppression: `3dl:allow word -- reason` (F7).
// Reason is mandatory; an Allow with an empty Reason never suppresses.
type Allow struct {
	Word   string
	Reason string
	Line   int
}

// Options controls extraction.
type Options struct {
	Strings bool                  // scan string literal contents too (opt-in per F4)
	Only    func(rel string) bool // when set, scan only the slash paths it accepts (diff-only mode)
	// Declarations drops names that code only references (F8, decl.go). The
	// CLI always sets it; tests of the token model leave it off.
	Declarations bool
}

var skipDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true,
	"node_modules": true, "vendor": true, "testdata": true,
	"dist": true, "build": true, "target": true, "__pycache__": true,
	".svelte-kit": true, ".next": true, ".nuxt": true, // framework build output
	".venv": true, "venv": true, ".tox": true, // Python environments: third-party code
}

// SkipDir reports whether a directory name is never scanned (also used by
// glossary discovery so both walks agree).
func SkipDir(name string) bool { return skipDirs[name] }

// IsChangelog reports whether the slash path rel names a changelog file.
// Changelogs record the past and legitimately name avoid words, so they are
// never scanned. Code with such a name (history.go) is not a changelog.
// shortcut: fragment folders (changelog.d/) are still scanned, add them on real
// demand.
func IsChangelog(rel string) bool {
	name := path.Base(rel)
	ext := path.Ext(name)
	switch strings.ToLower(ext) {
	case "", ".md", ".markdown", ".rst", ".txt", ".adoc":
	default:
		return false
	}
	switch strings.ToUpper(strings.TrimSuffix(name, ext)) {
	case "CHANGELOG", "CHANGES", "HISTORY", "NEWS", "RELEASES", "RELEASE-NOTES", "RELEASE_NOTES":
		return true
	}
	return false
}

var skipExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".ico": true,
	".pdf": true, ".zip": true, ".gz": true, ".tar": true, ".jar": true,
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".a": true,
	".woff": true, ".woff2": true, ".ttf": true, ".eot": true,
	".svg": true, ".map": true, ".lock": true,
}

var skipNames = map[string]bool{
	"go.sum": true, "package-lock.json": true, "yarn.lock": true,
	"pnpm-lock.yaml": true, "composer.lock": true, "Cargo.lock": true,
}

// prose files are scanned whole; everything else gets string literals masked
// unless Options.Strings is set.
var proseExts = map[string]bool{
	".md": true, ".markdown": true, ".mdx": true, ".txt": true,
	".rst": true, ".adoc": true,
}

const maxFileSize = 1 << 20 // 1 MiB — bigger files are generated, not written

// Readable reports whether a file with this Lstat info is ever read: regular
// files up to the size limit. Symlinks are not followed (like symlinked
// directories): a link can escape the root, scan a file twice, or point at a
// device or FIFO that never stops reading. Diff-only mode uses it too, so both
// read the same files.
func Readable(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Size() <= maxFileSize
}

// IsGlossary reports whether name is a glossary file: .glossary.yml, or any
// *.glossary.yml as Contextive names them (F3). Glossary files are never
// scanned: they list the avoided words by definition.
func IsGlossary(name string) bool {
	return strings.HasSuffix(name, ".glossary.yml") || strings.HasSuffix(name, ".glossary.yaml")
}

// Walk scans the tree rooted at root and returns the Model.
func Walk(root string, opt Options) (*Model, error) {
	m, _, err := Stream(root, opt, -1, nil)
	return m, err
}

// Stream is Walk for large trees: when more than above files are to be read,
// each scanned file is handed to each instead of kept in Model.Files, so the
// tokens of the whole tree are never held at once. each runs concurrently and
// in no set order. streamed reports which way the files went.
func Stream(root string, opt Options, above int, each func(File)) (m *Model, streamed bool, err error) {
	m = &Model{Root: root, Languages: map[string]bool{}}
	type entry struct{ path, rel string }
	var todo []entry // in walk order, so Model.Files keeps a stable order (N1)
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err // a missing root is a real error, not a skippable file
			}
			return nil // unreadable entries (sockets, locks) are not repo content
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && SkipDir(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if skipNames[name] || skipExts[strings.ToLower(filepath.Ext(name))] ||
			IsGlossary(name) || IsChangelog(name) || strings.Contains(name, ".min.") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if l := Language(rel); l != "" {
			m.Languages[l] = true // before Only: unchanged files still count
		}
		if opt.Only != nil && !opt.Only(rel) {
			return nil
		}
		info, err := d.Info() // Lstat: a symlink reports as a symlink
		if err != nil || !Readable(info) {
			return nil
		}
		todo = append(todo, entry{path, rel})
		return nil
	})
	if err != nil {
		return m, false, err
	}
	streamed = each != nil && len(todo) > above
	var files []File
	if !streamed {
		files = make([]File, len(todo))
	}
	// Reading and tokenizing is the cost: spread it over every CPU. Each worker
	// writes only its own slots, so files needs no lock.
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(todo)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := int(next.Add(1) - 1); i < len(todo); i = int(next.Add(1) - 1) {
				data, err := os.ReadFile(todo[i].path)
				if err != nil {
					continue // special or unreadable file — skip, don't abort the scan
				}
				if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
					continue // binary
				}
				f := scanFile(todo[i].rel, data, opt)
				if len(f.Tokens) == 0 && len(f.Allows) == 0 {
					continue
				}
				if streamed {
					each(f)
				} else {
					files[i] = f
				}
			}
		}()
	}
	wg.Wait()
	for _, f := range files {
		if f.Path != "" {
			m.Files = append(m.Files, f)
		}
	}
	return m, streamed, nil
}

var (
	// The reason may not start with "-" or ">": in `<!-- 3dl:allow x -->` and
	// `--->` the dashes belong to the comment closer, and "->" is not a reason.
	allowRe   = regexp.MustCompile(`(?i)3dl:allow\s+([\p{L}\p{N}_-]+)(?:\s+--+([^->].*))?`)
	allowAtRe = regexp.MustCompile(`(?i)3dl:allow`)
)

func scanFile(rel string, data []byte, opt Options) File {
	mask := !opt.Strings && !proseExts[strings.ToLower(filepath.Ext(rel))]
	lines := strings.Split(string(data), "\n")
	mk := masker{lang: Language(rel)}
	f := scanLines(rel, lines, &mk, mask)
	if mk.open != 0 {
		// A literal still open at end of file is likelier a misread opener than
		// a real one: mask line by line instead of hiding every later line.
		f = scanLines(rel, lines, &masker{}, mask)
	}
	if opt.Declarations {
		if refs, ok := references(rel, data); ok {
			f.Tokens = dropRefs(f.Tokens, refs)
		}
	}
	return f
}

func scanLines(rel string, lines []string, mk *masker, mask bool) File {
	f := File{Path: rel}
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		ln := i + 1

		// Suppression directives are recorded, then masked so their own text
		// (the allowed word, the reason) is not tokenized.
		// Each directive is matched only up to the next one, so a greedy reason
		// cannot swallow a second directive on the same line. Masking goes
		// through one byte copy: rebuilding the line per directive was quadratic.
		if starts := allowAtRe.FindAllStringIndex(line, -1); starts != nil {
			b := []byte(line)
			for j, s := range starts {
				end := len(line)
				if j+1 < len(starts) {
					end = starts[j+1][0]
				}
				seg := line[s[0]:end]
				m := allowRe.FindStringSubmatchIndex(seg)
				if m == nil {
					continue
				}
				a := Allow{Word: seg[m[2]:m[3]], Line: ln}
				if m[4] >= 0 {
					a.Reason = cleanReason(seg[m[4]:m[5]], j+1 < len(starts))
				}
				f.Allows = append(f.Allows, a)
				for k := s[0]; k < s[0]+m[1]; k++ {
					b[k] = ' '
				}
			}
			line = string(b)
		}

		if mask {
			line = mk.line(line)
		}
		f.Tokens = appendTokens(f.Tokens, line, ln)
	}
	return f
}

// cleanReason trims comment closers so `/* 3dl:allow x -- why */` keeps "why".
// When another directive follows on the line, the reason also ends in that
// directive's comment opener (`-- why */ /* 3dl:allow y`); only then is it
// trimmed, so a lone reason ending in "//" or "#" keeps it.
func cleanReason(s string, followed bool) string {
	s = strings.TrimSpace(s)
	if followed {
		// One opener only: "ported from C# //" must keep its "#".
		for _, suf := range []string{"/*", "<!--", "{#", "//", "#", "--"} {
			if strings.HasSuffix(s, suf) {
				s = strings.TrimSpace(strings.TrimSuffix(s, suf))
				break
			}
		}
	}
	for _, suf := range []string{"*/", "-->", "#}"} {
		s = strings.TrimSpace(strings.TrimSuffix(s, suf))
	}
	return s
}

// isWordByte: any non-ASCII byte is part of a multi-byte rune, which in prose is
// far more often a letter (café's) than punctuation.
func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

func tokenize(line string, ln int) []Token { return appendTokens(nil, line, ln) }

// appendTokens is tokenize appending to out, so a file's tokens share one slice.
func appendTokens(out []Token, line string, ln int) []Token {
	var words []span
	for start, end := nextRaw(line, 0); start >= 0; start, end = nextRaw(line, end) {
		raw := line[start:end]
		words = appendWords(words[:0], raw)
		if len(words) == 1 {
			affixed := start > 0 && isAffix(line[start-1]) || end < len(line) && isAffix(line[end])
			out = append(out, Token{Text: raw, Key: Key(raw), Line: ln, Col: start + 1, Affixed: affixed})
			continue
		}
		compound := Key(raw)
		for _, w := range words {
			out = append(out, Token{
				Text: raw[w.start:w.end], Key: Key(raw[w.start:w.end]),
				Line: ln, Col: start + w.start + 1, Parent: compound,
			})
		}
		// The compound form catches multi-word avoid terms in identifiers:
		// avoid "blacklist" must match `black_list` and `blackList`.
		out = append(out, Token{Text: raw, Key: compound, Line: ln, Col: start + 1})
	}
	return out
}

// Words splits s into the words the scanner reads in it, identifiers split.
func Words(s string) []string {
	var out []string
	for start, end := nextRaw(s, 0); start >= 0; start, end = nextRaw(s, end) {
		raw := s[start:end]
		for _, w := range splitWords(raw) {
			out = append(out, raw[w.start:w.end])
		}
	}
	return out
}

// nextRaw finds the first raw identifier in s at or after byte i and returns
// its byte span, or -1, -1. A raw identifier is a letter, then letters, marks
// and digits, then any number of -/_ separators each followed by at least one
// of those: \p{L}[\p{L}\p{M}\p{N}]*(?:[-_][\p{L}\p{M}\p{N}]+)*. Letters,
// marks and digits in any script: a Greek or accented glossary term must be
// matchable, and a missed term is a silent false negative. Hand-written: the
// regexp was half the scan's CPU.
func nextRaw(s string, i int) (start, end int) {
	start = -1
	for i < len(s) && start < 0 {
		r, w := decode(s, i)
		if isLetter(r) {
			start = i
		}
		i += w
	}
	if start < 0 {
		return -1, -1
	}
	for {
		i = skipWordRunes(s, i)
		if i+1 < len(s) && (s[i] == '-' || s[i] == '_') {
			if j := skipWordRunes(s, i+1); j > i+1 {
				i = j
				continue
			}
		}
		return start, i
	}
}

// skipWordRunes advances i past letters, marks and digits.
func skipWordRunes(s string, i int) int {
	for i < len(s) {
		r, w := decode(s, i)
		if !isLetter(r) && !(r >= utf8.RuneSelf && (unicode.IsMark(r) || unicode.IsNumber(r))) && !(r >= '0' && r <= '9') {
			return i
		}
		i += w
	}
	return i
}

// decode reads the rune at s[i]; invalid UTF-8 reads as one RuneError byte,
// as in package regexp.
func decode(s string, i int) (rune, int) {
	if c := s[i]; c < utf8.RuneSelf {
		return rune(c), 1
	}
	return utf8.DecodeRuneInString(s[i:])
}

func isLetter(r rune) bool {
	if r < utf8.RuneSelf {
		return r|0x20 >= 'a' && r|0x20 <= 'z'
	}
	return unicode.IsLetter(r)
}

// isAffix: the identifier characters nextRaw leaves off a word's ends.
func isAffix(c byte) bool { return c == '_' || c == '$' }

// Key normalizes a term or token for matching: lowercase, separators removed.
// Go lowercases Σ to σ even at a word end, so ς is folded to σ too — otherwise
// "ΧΡΉΣΤΗΣ" and "χρήστης" would never meet.
func Key(s string) string {
	if plainKey(s) {
		return s // already a key: skip the allocations
	}
	s = strings.ToLower(s)
	return keyReplacer.Replace(s)
}

// Built once: Key runs for every token, and building a Replacer per call
// dominated scan time.
var keyReplacer = strings.NewReplacer("-", "", "_", "", " ", "", "ς", "σ")

// plainKey reports whether s is ASCII with no upper case or separators.
func plainKey(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= utf8.RuneSelf || c >= 'A' && c <= 'Z' || c == '-' || c == '_' || c == ' ' {
			return false
		}
	}
	return true
}

type span struct{ start, end int }

// splitWords splits an identifier on -/_ separators and camelCase boundaries
// (getUserName → get, User, Name; HTTPServer → HTTP, Server).
func splitWords(s string) []span { return appendWords(nil, s) }

// appendWords is splitWords appending to out, so the tokenizer reuses one buffer.
func appendWords(out []span, s string) []span {
	start := 0
	flush := func(end int) {
		if end > start {
			out = append(out, span{start, end})
		}
	}
	var prev rune
	for i, r := range s { // i is a byte offset, so spans stay byte-based
		if r == '-' || r == '_' {
			flush(i)
			start = i + 1
			continue
		}
		if i > start && unicode.IsUpper(r) {
			next, _ := utf8.DecodeRuneInString(s[i+utf8.RuneLen(r):])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && unicode.IsLower(next)) {
				flush(i)
				start = i
			}
		}
		prev = r
	}
	flush(len(s))
	return out
}
