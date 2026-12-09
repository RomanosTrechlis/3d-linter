package scan

// masker blanks the contents of string literals, one line at a time, keeping
// byte columns. A literal that spans lines (Go raw string, JavaScript template
// literal, Java text block, C# verbatim or raw string, Python triple-quoted
// string) is carried to the next line, so its text is masked on every line.
// A quote directly after a letter/digit is treated as an apostrophe (don't,
// user's), not an opener. The zero value, lang "", masks single lines only.
//
// shortcut: lexing is by file extension and per line, not a parse. A misread
// opener (a regex literal holding a backtick, nested template literals) hides
// Findings until a later quote closes it; only one still open at end of file
// falls back to line-local masking (scanFile). Per-language accuracy is F8
// (tree-sitter), not more regex.
type masker struct {
	lang  string
	open  byte // quote byte of the literal spanning lines; 0 when none is open
	n     int  // length of its closer, in bytes
	esc   bool // a backslash escapes the next byte
	verb  bool // C# verbatim: a doubled quote is an escaped quote
	doc   bool // Python docstring: followed to its end but left scanned
	block bool // inside a /* */ comment
}

func (m *masker) cstyle() bool {
	return m.lang == "go" || m.lang == "javascript" || m.lang == "java" || m.lang == "csharp"
}

// line returns s with string contents blanked. It allocates only when it
// blanks something.
func (m *masker) line(s string) string {
	var b []byte
	blank := func(i int) {
		if s[i] == ' ' {
			return
		}
		if b == nil {
			b = []byte(s)
		}
		b[i] = ' '
	}
	var q byte       // single-line quote in progress
	local := m.block // inside a comment: no literal may span lines from here
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case m.open != 0: // inside a literal spanning lines
			switch {
			case c == '\\' && m.esc:
				if !m.doc {
					blank(i)
				}
				if i+1 < len(s) {
					i++
					if !m.doc {
						blank(i)
					}
				}
			case c == m.open && m.verb && i+1 < len(s) && s[i+1] == c:
				blank(i)
				blank(i + 1)
				i++
			case c == m.open:
				// The run of quotes is taken whole: counting it again from each
				// of its bytes is quadratic.
				r := 1
				if m.n > 1 {
					r = run(s, i, c)
				}
				if r >= m.n {
					m.open, m.doc = 0, false
				} else if !m.doc {
					for j := i; j < i+r; j++ {
						blank(j)
					}
				}
				i += r - 1
			case !m.doc:
				blank(i)
			}
		case m.block && c == '*' && i+1 < len(s) && s[i+1] == '/':
			m.block, local, q = false, false, 0
			i++
		case q != 0:
			if c == '\\' && q != '`' {
				blank(i)
				if i+1 < len(s) {
					blank(i + 1)
					i++
				}
			} else if c == q {
				q = 0
			} else {
				blank(i)
			}
		case !local && m.comment(s, i):
			local = true // the rest of the line is a comment; its quotes close with the line
		case !local && m.cstyle() && c == '/' && i+1 < len(s) && s[i+1] == '*':
			m.block, local = true, true
			i++
		case !local && m.start(s, i):
			i += m.n - 1
		// Python has no bare apostrophes in code: a quote after a letter ends a
		// string prefix (b'"', f'#').
		case c == '"' || c == '`' || (c == '\'' && (i == 0 || !isWordByte(s[i-1]) || m.lang == "python" && !local)):
			q = c
		}
	}
	if b == nil {
		return s
	}
	return string(b)
}

// run is the number of consecutive c bytes at s[i:].
func run(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

// comment reports whether a line comment starts at s[i].
func (m *masker) comment(s string, i int) bool {
	switch m.lang {
	case "python":
		return s[i] == '#'
	case "go", "javascript", "java", "csharp":
		return s[i] == '/' && i+1 < len(s) && s[i+1] == '/'
	}
	return false
}

// start opens a literal that may span lines when s[i] begins one, setting
// open, n (the opener's length, which is also its closer's) and the escape rules.
func (m *masker) start(s string, i int) bool {
	c := s[i]
	switch m.lang {
	case "go":
		if c == '`' {
			m.open, m.n, m.esc, m.verb = c, 1, false, false
			return true
		}
	case "javascript":
		if c == '`' {
			m.open, m.n, m.esc, m.verb = c, 1, true, false
			return true
		}
	case "java":
		if c == '"' && run(s, i, c) >= 3 {
			m.open, m.n, m.esc, m.verb = c, 3, true, false
			return true
		}
	case "csharp":
		if c != '"' {
			return false
		}
		if j := i - 1; j >= 0 && (s[j] == '@' || s[j] == '$' && j > 0 && s[j-1] == '@') { // @"  $@"  @$"
			m.open, m.n, m.esc, m.verb = c, 1, false, true
			return true
		}
		if r := run(s, i, c); r >= 3 {
			m.open, m.n, m.esc, m.verb = c, r, false, false
			return true
		}
	case "python":
		if (c == '"' || c == '\'') && run(s, i, c) >= 3 {
			m.open, m.n, m.esc, m.verb = c, 3, true, false
			m.doc = docOpener(s, i)
			return true
		}
	}
	return false
}

// docOpener reports whether only indentation (and a string prefix such as r)
// comes before s[i] on its line: such a literal is a docstring. A UTF-8 byte
// order mark counts as indentation.
func docOpener(s string, i int) bool {
	for p := 0; p < 2 && i > 0 && isStrPrefix(s[i-1]); p++ {
		i--
	}
	// Right to left, so each opener walks only the spaces just before it.
	for i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
		i--
	}
	return i == 0 || s[:i] == "\ufeff"
}

func isStrPrefix(c byte) bool {
	switch c {
	case 'r', 'R', 'u', 'U', 'b', 'B', 'f', 'F':
		return true
	}
	return false
}
