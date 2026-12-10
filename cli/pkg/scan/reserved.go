package scan

import (
	"slices"
	"strings"
)

// reserved holds each language's hard reserved words: words that can never be
// identifiers. Contextual words (record, type, match, var, get, async) and
// builtins (error, list, string, nil, print) are left out on purpose: they are
// common identifiers, and teams own their avoid list. Spellings are exact —
// Go's `Switch` and Python's `none` are identifiers.
var reserved = map[string]map[string]bool{
	"go": words(`break default func interface select case defer go map struct chan else goto
		package switch const fallthrough if range type continue for import return var`),
	// TypeScript shares this list. Includes the strict-mode set (let, static,
	// yield, await, public…): modules and classes are always strict.
	"javascript": words(`break case catch class const continue debugger default delete do else enum
		export extends false finally for function if import in instanceof new null return super
		switch this throw true try typeof var void while with yield let static await implements
		interface package private protected public`),
	"python": words(`False None True and as assert async await break class continue def del elif else
		except finally for from global if import in is lambda nonlocal not or pass raise return try
		while with yield`),
	"java": words(`abstract assert boolean break byte case catch char class const continue default do
		double else enum extends final finally float for goto if implements import instanceof int
		interface long native new package private protected public return short static strictfp
		super switch synchronized this throw throws transient try void volatile while true false null`),
	// C#'s predefined type names (int, string, object…) are reserved words,
	// unlike Go's string or Java's String.
	"csharp": words(`bool byte char decimal double float int long object sbyte short string uint ulong
		ushort abstract as base break case catch checked class const continue default delegate do
		else enum event explicit extern false finally fixed for foreach goto if implicit in interface
		internal is lock namespace new null operator out override params private protected public
		readonly ref return sealed sizeof stackalloc static struct switch this throw true try typeof
		unchecked unsafe using virtual void volatile while`),
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// IsReserved reports whether text, compared case-sensitively as written, is a
// hard reserved word of lang (a Language value): a word that can never be an
// identifier. Contextual words (record, type, var) and builtins (error, list)
// are not reserved.
func IsReserved(lang, text string) bool {
	return reserved[lang][text]
}

// ReservedWords lists lang's reserved words, sorted; nil for an unknown language.
func ReservedWords(lang string) []string {
	var out []string
	for w := range reserved[lang] {
		out = append(out, w)
	}
	slices.Sort(out)
	return out
}

// Extensions lists the file extensions (".py") Language maps to lang, sorted.
func Extensions(lang string) []string {
	var out []string
	for ext, l := range langByExt {
		if l == lang {
			out = append(out, ext)
		}
	}
	slices.Sort(out)
	return out
}
