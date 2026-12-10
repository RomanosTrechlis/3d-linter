package vocab

import (
	"fmt"
	"slices"
	"strings"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

var languageNames = map[string]string{
	"go": "Go", "javascript": "JavaScript", "python": "Python", "java": "Java", "csharp": "C#",
}

// ReservedWarnings returns one warning per reserved word that an avoid word
// would match in a language present in the repo (langs, as in
// scan.Model.Languages), sorted. Such a word is never flagged as a bare token in
// that language's files. It is named exactly, since it may be another form of
// the avoid word: avoid "param" exempts `params`, while `param` stays flagged.
func (g *Glossary) ReservedWarnings(langs map[string]bool) []string {
	present := make([]string, 0, len(langs))
	for l, ok := range langs {
		if ok {
			present = append(present, l)
		}
	}
	slices.Sort(present)
	var out []string
	for _, t := range g.Terms {
		for _, w := range t.Avoid {
			// The same expansion Check's index uses.
			vk := plurals(scan.Key(w))
			exempt := map[string][]string{} // reserved word → languages reserving it
			for _, l := range present {
				for _, r := range scan.ReservedWords(l) {
					if slices.Contains(vk, scan.Key(r)) {
						exempt[r] = append(exempt[r], l)
					}
				}
			}
			for r, ls := range exempt {
				var names, exts []string
				for _, l := range ls {
					names = append(names, languageNames[l])
					exts = append(exts, scan.Extensions(l)...)
				}
				slices.Sort(exts)
				subject := fmt.Sprintf("avoid %q", w)
				if r != w {
					subject = fmt.Sprintf("%q (a form of avoid %q)", r, w)
				}
				out = append(out, fmt.Sprintf("%s is a %s reserved word — it is not flagged in %s files",
					subject, strings.Join(names, "/"), strings.Join(exts, ", ")))
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
