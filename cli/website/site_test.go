// Package website checks the static site in ../../website. The tests live here because that
// folder is deployed as-is.
//
// go test does not track files outside the module, so after editing website/ run
// go test -count=1 ./website/ or a cached pass is reported.
package website

import (
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const root = "../../website"

// The docs pages in sidebar order. A new page goes here and in every sidebar.
var docs = []struct{ file, label string }{
	{"docs/index.html", "Getting started"},
	{"docs/glossary.html", "Writing a glossary"},
	{"docs/matching.html", "How matching works"},
	{"docs/suppressions.html", "Suppressions and exceptions"},
	{"docs/cli.html", "CLI reference"},
	{"docs/output.html", "Output formats"},
	{"docs/ci.html", "CI integrations"},
	{"docs/faq.html", "FAQ and troubleshooting"},
}

func docFiles() []string {
	var out []string
	for _, d := range docs {
		out = append(out, d.file)
	}
	return out
}

func pages() []string { return append([]string{"index.html"}, docFiles()...) }

func TestPagesExist(t *testing.T) {
	files := siteFiles(t)
	for _, f := range append(pages(), "site.css") {
		if !files[f] {
			t.Errorf("website/%s is missing", f)
		}
	}
	for f := range files {
		if strings.HasSuffix(f, ".html") && !slices.Contains(pages(), f) {
			t.Errorf("website/%s is not in this test's page list, so nothing checks it", f)
		}
	}
}

func TestOneSharedStylesheet(t *testing.T) {
	eachPage(t, pages(), func(t *testing.T, page string, doc *node) {
		if len(doc.all("style")) != 0 {
			t.Error("has an inline <style>; the rules belong in site.css")
		}
		var got []string
		for _, l := range doc.all("link") {
			if l.attr["rel"] == "stylesheet" {
				got = append(got, l.attr["href"])
			}
		}
		want := "site.css"
		if strings.HasPrefix(page, "docs/") {
			want = "../site.css"
		}
		if !slices.Equal(got, []string{want}) {
			t.Errorf("stylesheet links = %q, want [%q]", got, want)
		}
	})
}

func TestHeaderAndFooterAreIdentical(t *testing.T) {
	home := load(t, "index.html")
	for _, tag := range []string{"header", "footer"} {
		want := canonical("index.html", one(t, home.all(tag), "<"+tag+"> on index.html"))
		t.Run(tag, func(t *testing.T) {
			eachPage(t, docFiles(), func(t *testing.T, page string, doc *node) {
				sameMarkup(t, canonical(page, one(t, doc.all(tag), "<"+tag+">")), want)
			})
		})
	}
}

// The sidebar is the <nav aria-label="Documentation"> of a docs page.
func sidebars(doc *node) []*node {
	return slices.DeleteFunc(doc.all("nav"), func(n *node) bool { return n.attr["aria-label"] != "Documentation" })
}

func TestDocsSidebar(t *testing.T) {
	var first string
	eachPage(t, docFiles(), func(t *testing.T, page string, doc *node) {
		side := one(t, sidebars(doc), `<nav aria-label="Documentation">`)

		var got, want []string
		for _, a := range side.all("a") {
			got = append(got, resolve(page, a.attr["href"])+" "+squash(strings.Join(blocks(a), " ")))
		}
		for _, d := range docs {
			want = append(want, d.file+" "+d.label)
		}
		if !slices.Equal(got, want) {
			t.Errorf("sidebar links\n got %q\nwant %q", got, want)
		}

		markup := canonical(page, side)
		if first == "" {
			first = markup
		}
		sameMarkup(t, markup, first)

		marked := doc.withAttr("aria-current")
		current := one(t, marked, "element with aria-current")
		if !slices.Contains(side.all("a"), current) {
			t.Fatalf("aria-current is on a <%s> outside the sidebar links", current.name)
		}
		if current.attr["aria-current"] != "page" || resolve(page, current.attr["href"]) != page {
			t.Errorf(`aria-current=%q on href=%q, want "page" on the link to this page`,
				current.attr["aria-current"], current.attr["href"])
		}
	})
}

func TestLandingHasNoSidebar(t *testing.T) {
	home := load(t, "index.html")
	if len(sidebars(home)) != 0 || len(home.withAttr("aria-current")) != 0 {
		t.Error("index.html is the landing page: no docs sidebar and no aria-current")
	}
	for _, a := range home.all("a") {
		if resolve("index.html", a.attr["href"]) == "docs/index.html" {
			return
		}
	}
	t.Error("index.html has no link to docs/index.html")
}

func TestPreviousAndNextFollowTheSidebar(t *testing.T) {
	files := docFiles()
	eachPage(t, files, func(t *testing.T, page string, doc *node) {
		i := slices.Index(files, page)
		for rel, j := range map[string]int{"prev": i - 1, "next": i + 1} {
			var got, want []string
			for _, a := range doc.all("a") {
				if a.attr["rel"] == rel {
					got = append(got, resolve(page, a.attr["href"]))
				}
			}
			if j >= 0 && j < len(files) {
				want = []string{files[j]}
			}
			if !slices.Equal(got, want) {
				t.Errorf(`<a rel=%q> = %q, want %q`, rel, got, want)
			}
		}
	})
}

func TestEveryPageHasHeadAndLandmarks(t *testing.T) {
	titles, descriptions := map[string]string{}, map[string]string{}
	eachPage(t, pages(), func(t *testing.T, page string, doc *node) {
		unique := func(seen map[string]string, what, value string) {
			if value == "" {
				t.Errorf("empty %s", what)
			} else if other, ok := seen[value]; ok {
				t.Errorf("%s %q is also on %s", what, value, other)
			}
			seen[value] = page
		}
		unique(titles, "<title>", squash(strings.Join(blocks(one(t, doc.all("title"), "<title>")), " ")))
		var description []*node
		for _, m := range doc.all("meta") {
			if m.attr["name"] == "description" {
				description = append(description, m)
			}
		}
		unique(descriptions, "meta description", squash(one(t, description, "meta description").attr["content"]))

		if !slices.ContainsFunc(doc.all("script"), func(s *node) bool {
			_, deferred := s.attr["defer"]
			return deferred && s.attr["src"] == "https://analytics.guildmark.cloud/script.js" &&
				s.attr["data-website-id"] == "54c483d2-8178-457a-af19-62ff40f598da"
		}) {
			t.Error("the Umami analytics tag is missing")
		}

		for _, tag := range []string{"header", "footer", "main"} {
			one(t, doc.all(tag), "<"+tag+">")
		}
		if len(doc.all("nav")) == 0 {
			t.Error("no <nav>")
		}

		links := one(t, doc.all("body"), "<body>").all("a")
		if len(links) == 0 {
			t.Fatal("no links, so no skip link")
		}
		id, isFragment := strings.CutPrefix(links[0].attr["href"], "#")
		main := one(t, doc.all("main"), "<main>")
		if !isFragment || id == "" || !slices.ContainsFunc(main.withAttr("id"), func(n *node) bool { return n.attr["id"] == id }) {
			t.Errorf("the first link must skip to the content: href=%q does not name <main> or an id in it", links[0].attr["href"])
		}
	})
}

func TestEveryRelativeLinkResolves(t *testing.T) {
	files := siteFiles(t)
	eachPage(t, pages(), func(t *testing.T, page string, doc *node) {
		for _, attr := range []string{"href", "src"} {
			for _, n := range doc.withAttr(attr) {
				ref := n.attr[attr]
				u, err := url.Parse(ref)
				if err != nil {
					t.Errorf("%s=%q: %v", attr, ref, err)
					continue
				}
				if u.Scheme != "" || u.Host != "" {
					continue
				}
				if strings.HasPrefix(u.Path, "/") {
					t.Errorf("%s=%q is root-absolute; opening the file locally breaks it", attr, ref)
					continue
				}
				target := page
				if u.Path != "" {
					target = path.Join(path.Dir(page), u.Path)
				}
				if !files[target] {
					t.Errorf("%s=%q: website/%s is not a file", attr, ref, target)
					continue
				}
				if u.Fragment == "" || !strings.HasSuffix(target, ".html") {
					continue
				}
				if !slices.ContainsFunc(load(t, target).withAttr("id"), func(n *node) bool { return n.attr["id"] == u.Fragment }) {
					t.Errorf("%s=%q: website/%s has no id %q", attr, ref, target, u.Fragment)
				}
			}
		}
	})
}

// The code scanning example runs the Action (#66). It is a workflow, so it cannot run here
// like the 3dl examples: instead its inputs are held to action.yml and its steps to each other.
func TestCodeScanningExampleUsesTheAction(t *testing.T) {
	main := one(t, load(t, "docs/ci.html").all("main"), "<main>")
	var pre *node
	inSection := false
	for _, n := range main.kids {
		if n.name == "h2" {
			inSection = squash(strings.Join(blocks(n), " ")) == "Upload SARIF to code scanning"
		}
		if inSection && n.name == "pre" && pre == nil {
			pre = n
		}
	}
	if pre == nil {
		t.Fatal("no <pre> under the code scanning heading")
	}
	text, err := preText(pre)
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct {
				Uses, Run, If string
				With          map[string]string
			}
		}
	}
	if err := yaml.Unmarshal([]byte(text), &workflow); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../github-action/action.yml")
	if err != nil {
		t.Fatal(err)
	}
	var action struct{ Inputs map[string]any }
	if err := yaml.Unmarshal(data, &action); err != nil {
		t.Fatal(err)
	}

	report, uploaded := "", false
	for _, job := range workflow.Jobs {
		for _, s := range job.Steps {
			if s.Run != "" {
				t.Errorf("runs %q by hand; the Action does that", s.Run)
			}
			if s.With["fetch-depth"] != "" {
				t.Error("sets fetch-depth; the Action handles a shallow checkout")
			}
			switch {
			case s.Uses == "RomanosTrechlis/3d-linter/github-action@v1":
				for input := range s.With {
					if _, ok := action.Inputs[input]; !ok {
						t.Errorf("action.yml has no input %q", input)
					}
				}
				if s.With["format"] != "sarif" {
					t.Errorf("format = %q, want sarif", s.With["format"])
				}
				report = s.With["output-file"]
			case strings.HasPrefix(s.Uses, "github/codeql-action/upload-sarif@"):
				uploaded = true
				if report == "" || s.With["sarif_file"] != report {
					t.Errorf("uploads %q, the Action before it writes %q", s.With["sarif_file"], report)
				}
				if !strings.Contains(s.If, "always()") && !strings.Contains(s.If, "!cancelled()") {
					t.Errorf("if = %q: the upload must also run when the gate fails", s.If)
				}
			}
		}
	}
	if !uploaded {
		t.Error("no upload-sarif step")
	}
}

// siteFiles lists website/ by exact name, so a link with the wrong case fails on every OS.
func siteFiles(t *testing.T) map[string]bool {
	t.Helper()
	// A cached pass would outlive a change to website/: tie the cache entry to the CI run.
	os.Getenv("GITHUB_RUN_ID")
	os.Getenv("GITHUB_RUN_ATTEMPT")
	files := map[string]bool{}
	err := fs.WalkDir(os.DirFS(filepath.FromSlash(root)), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[p] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// node is an element, or a run of text when name is empty.
type node struct {
	name, text string
	attr       map[string]string
	kids       []*node
}

// rawText matches the content of <script> and <style>, which is not markup.
var rawText = regexp.MustCompile(`(?is)(<(?:script|style)\b[^>]*>).*?(</(?:script|style)>)`)

// load parses a page with encoding/xml in its HTML mode, which needs well-formed markup.
func load(t *testing.T, page string) *node {
	t.Helper()
	siteFiles(t)
	html, err := os.ReadFile(filepath.Join(filepath.FromSlash(root), filepath.FromSlash(page)))
	if err != nil {
		t.Fatal(err)
	}
	d := xml.NewDecoder(strings.NewReader(rawText.ReplaceAllString(string(html), "$1$2")))
	d.Strict, d.AutoClose, d.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity
	stack := []*node{{}}
	for {
		token, err := d.Token()
		if err == io.EOF {
			return stack[0]
		}
		if err != nil {
			t.Fatalf("%s: %v", page, err)
		}
		parent := stack[len(stack)-1]
		switch token := token.(type) {
		case xml.StartElement:
			n := &node{name: token.Name.Local, attr: map[string]string{}}
			for _, a := range token.Attr {
				n.attr[a.Name.Local] = a.Value
			}
			parent.kids = append(parent.kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			parent.kids = append(parent.kids, &node{text: string(token)})
		}
	}
}

func (n *node) find(match func(*node) bool) []*node {
	var out []*node
	if match(n) {
		out = append(out, n)
	}
	for _, k := range n.kids {
		out = append(out, k.find(match)...)
	}
	return out
}

func (n *node) all(name string) []*node {
	return n.find(func(n *node) bool { return n.name == name })
}

func (n *node) withAttr(key string) []*node {
	return n.find(func(n *node) bool { _, ok := n.attr[key]; return ok })
}

func eachPage(t *testing.T, list []string, check func(t *testing.T, page string, doc *node)) {
	for _, page := range list {
		t.Run(page, func(t *testing.T) { check(t, page, load(t, page)) })
	}
}

func one(t *testing.T, nodes []*node, what string) *node {
	t.Helper()
	if len(nodes) != 1 {
		t.Fatalf("want exactly one %s, got %d", what, len(nodes))
	}
	return nodes[0]
}

// resolve turns a relative reference on page into a path from the site root. External and
// fragment-only references stay as written.
func resolve(page, ref string) string {
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
		return ref
	}
	target := path.Join(path.Dir(page), u.Path)
	if u.Fragment != "" {
		target += "#" + u.Fragment
	}
	return target
}

// canonical writes a subtree one tag or text per line, with references resolved and
// aria-current left out, so that two pages can be compared.
func canonical(page string, n *node) string {
	if n.name == "" {
		if s := squash(n.text); s != "" {
			return s + "\n"
		}
		return ""
	}
	var out strings.Builder
	out.WriteString("<" + n.name)
	for _, k := range slices.Sorted(maps.Keys(n.attr)) {
		v := n.attr[k]
		switch k {
		case "aria-current":
			continue
		case "href", "src":
			v = resolve(page, v)
		}
		fmt.Fprintf(&out, " %s=%q", k, v)
	}
	out.WriteString(">\n")
	for _, c := range n.kids {
		out.WriteString(canonical(page, c))
	}
	out.WriteString("</" + n.name + ">\n")
	return out.String()
}

func sameMarkup(t *testing.T, got, want string) {
	t.Helper()
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			t.Errorf("markup differs: got %q, want %q", g[i], w[i])
			return
		}
	}
	if len(g) != len(w) {
		t.Errorf("markup differs in length: %d lines, want %d", len(g), len(w))
	}
}

var blockElement = regexp.MustCompile(`^(address|article|aside|blockquote|body|caption|dd|details|div|dl|dt|figcaption|figure|footer|h[1-6]|header|li|main|nav|ol|p|pre|section|summary|table|tbody|td|tfoot|th|thead|tr|ul)$`)

// blocks is the visible text under n, one entry per block element, whitespace collapsed.
func blocks(n *node) []string {
	var out []string
	var text strings.Builder
	flush := func() {
		if s := squash(text.String()); s != "" {
			out = append(out, s)
		}
		text.Reset()
	}
	var walk func(*node)
	walk = func(n *node) {
		switch n.name {
		case "":
			text.WriteString(n.text)
			return
		case "script", "style", "svg":
			return
		case "br":
			text.WriteString(" ")
		}
		block := blockElement.MatchString(n.name)
		if block {
			flush()
		}
		for _, k := range n.kids {
			walk(k)
		}
		if block {
			flush()
		}
	}
	walk(n)
	flush()
	return out
}

func squash(s string) string { return strings.Join(strings.Fields(s), " ") }
