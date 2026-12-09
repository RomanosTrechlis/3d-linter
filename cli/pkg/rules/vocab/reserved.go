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

// ReservedWarnings returns one warning per avoid word that is a reserved word
// of a language present in the repo (langs, as in scan.Model.Languages), sorted.
// The word is never flagged as a bare token in that language's files, so the
// glossary author should know the avoid word does nothing there.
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
			// The words the avoid word matches, so avoid "Switch" and "for each"
			// are caught too — the same expansion Check's index uses.
			vk := plurals(scan.Key(w))
			var names, exts []string
			for _, l := range present {
				if slices.ContainsFunc(scan.ReservedWords(l), func(r string) bool { return slices.Contains(vk, scan.Key(r)) }) {
					names = append(names, languageNames[l])
					exts = append(exts, scan.Extensions(l)...)
				}
			}
			if len(names) > 0 {
				slices.Sort(exts)
				out = append(out, fmt.Sprintf("avoid %q is a %s reserved word — it is not flagged in %s files",
					w, strings.Join(names, "/"), strings.Join(exts, ", ")))
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
