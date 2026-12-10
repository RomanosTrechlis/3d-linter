package vocab

import (
	"fmt"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

// BenchmarkCheck matches a pre-tokenized model, so it measures the rule pack
// alone: nearest-glossary lookup, scopes, use-term protection, suppressions.
func BenchmarkCheck(b *testing.B) {
	benchCheck(b, nil, nil)
}

// BenchmarkCheckAllow is the worst case for allowed phrases: every avoid hit
// has phrases to try, none of them matches, and some sit next to a hyphenated
// name.
func BenchmarkCheckAllow(b *testing.B) {
	benchCheck(b,
		[]string{"user agent", "power user account", "end-user license"},
		[]string{"blacklist entry", "IP blacklist"})
}

func benchCheck(b *testing.B, userPhrases, listPhrases []string) {
	gs := []*Glossary{
		{Dir: "pkg001", Terms: []Term{{Use: "practitioner", Avoid: []string{"user", "client"}}}},
		{Terms: []Term{
			{Use: "practitioner", Avoid: []string{"user", "customer"}, Allow: userPhrases},
			{Use: "denylist", Avoid: []string{"blacklist"}, Allow: listPhrases},
			{Use: "vice mark", Avoid: []string{"mark"}},
		}, Scope: Scope{Exclude: []string{"**/generated/**"}}},
	}
	p := New(gs)
	m := &scan.Model{}
	for i := range 1000 {
		f := scan.File{Path: fmt.Sprintf("pkg%03d/file%04d.go", i/50, i)}
		for ln := 1; ln <= 80; ln++ {
			f.Tokens = append(f.Tokens,
				scan.Token{Text: "get", Key: "get", Line: ln, Col: 6, Parent: "getaccountname"},
				scan.Token{Text: "Account", Key: "account", Line: ln, Col: 9, Parent: "getaccountname"},
				scan.Token{Text: "Name", Key: "name", Line: ln, Col: 16, Parent: "getaccountname"},
				scan.Token{Text: "getAccountName", Key: "getaccountname", Line: ln, Col: 6},
				scan.Token{Text: "returns", Key: "returns", Line: ln, Col: 24},
			)
			// Real code is mostly clean: one line in ten hits an avoid word,
			// covering a plain match, a use-term exemption and a suppression.
			if ln%10 == 0 {
				f.Tokens = append(f.Tokens,
					scan.Token{Text: "user", Key: "user", Line: ln, Col: 40},
					scan.Token{Text: "vice", Key: "vice", Line: ln, Col: 45},
					scan.Token{Text: "mark", Key: "mark", Line: ln, Col: 50},
					scan.Token{Text: "black_list", Key: "blacklist", Line: ln, Col: 55},
				)
				f.Allows = append(f.Allows, scan.Allow{Word: "user", Reason: "legacy field", Line: ln})
				if userPhrases != nil { // a hit right before a hyphenated name
					f.Tokens = append(f.Tokens,
						scan.Token{Text: "user", Key: "user", Line: ln, Col: 70},
						scan.Token{Text: "by", Key: "by", Line: ln, Col: 75, Parent: "byid"},
						scan.Token{Text: "id", Key: "id", Line: ln, Col: 78, Parent: "byid"},
						scan.Token{Text: "by-id", Key: "byid", Line: ln, Col: 75})
				}
			}
		}
		m.Files = append(m.Files, f)
	}
	for b.Loop() {
		p.Check(m)
	}
}
