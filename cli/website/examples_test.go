package website

// Every example on the site is input plus outcome, and these tests prove it (#49):
//
//	<figure class="example" data-example="name">
//	  <p class="file-name">.glossary.yml</p>
//	  <pre data-file=".glossary.yml">…</pre>
//	  <p class="file-name">signup.go</p>
//	  <pre data-file="signup.go">…</pre>
//	  <p class="command">$ 3dl check .</p>
//	  <pre data-run="3dl check ." data-exit="1">…exact output…</pre>
//	  <p class="outcome">✗ fail · exit 1</p>
//	</figure>
//
// The files go into an empty temp dir, the command runs there with a 3dl built from this
// module, and stdout and stderr together must equal the data-run text, byte for byte.
// The <p> elements are what a reader sees, so they must say what the attributes say (#64).
// data-git on a file makes the dir a git repo (#60): "base" is committed and tagged base,
// "staged" is added after that commit, and a file without data-git stays uncommitted.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/diff"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/report"
)

var bin string // the 3dl under test, built once in TestMain

// TestMain builds 3dl here, not in cli/e2e: that package skips itself on GitHub Actions,
// and the site tests are what CI and the website deploy run.
func TestMain(m *testing.M) {
	// go test reuses a pass while the test binary is unchanged, and the linker drops unused
	// code: link what 3dl prints into it, so that a change there runs the examples again.
	runtime.KeepAlive([]any{engine.Run, report.Render, diff.Changed, diff.Staged})
	dir, err := os.MkdirTemp("", "3dl-site")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	bin = filepath.Join(dir, "3dl")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "../cmd/3dl").CombinedOutput(); err != nil {
		fmt.Printf("building 3dl: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type example struct {
	page, name   string
	files        map[string]string // written to the working tree last, uncommitted
	base, staged map[string]string // data-git: committed as base, added to the index
	args         []string          // after "3dl"
	exit         int
	output       string
}

// inGit says whether the example's dir is a git repo.
func (e example) inGit() bool { return len(e.base)+len(e.staged) > 0 }

func hasClass(n *node, class string) bool {
	return slices.Contains(strings.Fields(n.attr["class"]), class)
}

// pageExamples reads the examples under doc, and says what is wrong with the blocks that
// cannot be verified. Anything that looks like an example must be one, so that a typo does
// not leave it unchecked.
func pageExamples(page string, doc *node) (out []example, problems []error) {
	names := map[string]bool{}
	checked := map[*node]bool{}
	for _, fig := range doc.all("figure") {
		if !hasClass(fig, "example") {
			continue
		}
		checked[fig] = true
		for _, pre := range fig.all("pre") {
			checked[pre] = true
		}
		e, err := parseExample(page, fig)
		if err == nil && names[e.name] {
			err = errors.New("the name is used twice on this page")
		}
		names[e.name] = true
		if err != nil {
			problems = append(problems, fmt.Errorf("%s, example %q: %w", page, e.name, err))
			continue
		}
		out = append(out, e)
	}
	for _, attr := range []string{"data-example", "data-file", "data-git", "data-run", "data-exit"} {
		for _, n := range doc.withAttr(attr) {
			if !checked[n] {
				problems = append(problems, fmt.Errorf(`%s: <%s %s=%q> is not part of a <figure class="example"> or its <pre>, so nothing checks it`,
					page, n.name, attr, n.attr[attr]))
			}
		}
	}
	return out, problems
}

func parseExample(page string, fig *node) (example, error) {
	e := example{page: page, name: fig.attr["data-example"],
		files: map[string]string{}, base: map[string]string{}, staged: map[string]string{}}
	if e.name == "" {
		return e, errors.New("no data-example name")
	}
	runs := 0
	onBase, after := map[string]bool{}, map[string]bool{} // a file may be in each once
	for _, pre := range fig.all("pre") {
		file, isFile := pre.attr["data-file"]
		command, isRun := pre.attr["data-run"]
		if isFile == isRun {
			return e, errors.New("every <pre> needs data-file or data-run, one of the two")
		}
		git, hasGit := pre.attr["data-git"]
		if hasGit && !isFile {
			return e, errors.New("data-git belongs on a <pre data-file>")
		}
		text, err := preText(pre)
		if err != nil {
			return e, err
		}
		if isFile {
			files, seen := e.files, after
			switch {
			case !hasGit:
			case git == "base":
				files, seen = e.base, onBase
			case git == "staged":
				files = e.staged
			default:
				return e, fmt.Errorf(`data-git=%q is not "base" or "staged"`, git)
			}
			if seen[file] {
				return e, fmt.Errorf("file %q is there twice", file)
			}
			seen[file] = true
			if !filepath.IsLocal(file) {
				return e, fmt.Errorf("file %q is not a path inside the example", file)
			}
			files[file] = text
			continue
		}
		runs++
		// shortcut: split on spaces, with no shell; add quoting when an example needs it.
		args := strings.Fields(command)
		if len(args) == 0 || args[0] != "3dl" {
			return e, fmt.Errorf("data-run=%q must run 3dl", command)
		}
		if strings.ContainsAny(command, "\"'\\|&;<>$`*") {
			return e, fmt.Errorf("data-run=%q needs a shell, which the test does not use", command)
		}
		if e.exit, err = strconv.Atoi(pre.attr["data-exit"]); err != nil {
			return e, fmt.Errorf("data-exit=%q is not an exit code", pre.attr["data-exit"])
		}
		e.args, e.output = args[1:], text
	}
	if runs != 1 {
		return e, fmt.Errorf("want exactly one <pre data-run>, got %d", runs)
	}
	return e, checkLabels(fig, e)
}

// checkLabels holds the visible text to the attributes: a file name right before each
// data-file <pre>, the command right before the data-run one and the outcome right after it.
func checkLabels(fig *node, e example) error {
	used := map[*node]bool{}
	for _, parent := range fig.find(func(*node) bool { return true }) {
		kids := slices.DeleteFunc(slices.Clone(parent.kids), func(n *node) bool { return n.name == "" })
		for i, pre := range kids {
			if pre.name != "pre" {
				continue
			}
			check := func(j int, class, what, where, want string) error {
				if j < 0 || j >= len(kids) || !hasClass(kids[j], class) {
					return fmt.Errorf("no <p class=%q>%s</p> right %s its <pre>", class, want, where)
				}
				used[kids[j]] = true
				if got := squash(strings.Join(blocks(kids[j]), " ")); got != squash(want) {
					return fmt.Errorf("the %s says %q, the attributes say %q", what, got, want)
				}
				return nil
			}
			if file, ok := pre.attr["data-file"]; ok {
				if e.inGit() {
					file += map[string]string{"base": " (committed on base)", "staged": " (staged)", "": " (not committed)"}[pre.attr["data-git"]]
				}
				if err := check(i-1, "file-name", "file name", "before", file); err != nil {
					return err
				}
				continue
			}
			if err := check(i-1, "command", "command line", "before", "$ "+pre.attr["data-run"]); err != nil {
				return err
			}
			outcome := fmt.Sprintf("exit %d", e.exit)
			switch e.exit {
			case 0:
				outcome = "✓ pass · " + outcome
			case 1:
				outcome = "✗ fail · " + outcome
			}
			if err := check(i+1, "outcome", "outcome label", "after", outcome); err != nil {
				return err
			}
		}
	}
	for _, class := range []string{"file-name", "command", "outcome"} {
		for _, n := range fig.find(func(n *node) bool { return hasClass(n, class) }) {
			if !used[n] {
				return fmt.Errorf("<p class=%q> %q labels no <pre>", class, squash(strings.Join(blocks(n), " ")))
			}
		}
	}
	return nil
}

// preText is the text of a <pre> as a browser shows it: a newline right after the opening
// tag does not count. The last line always ends in a newline. Only <code> and <span> are
// allowed inside, so an unescaped "<" fails instead of dropping out of the text.
func preText(pre *node) (string, error) {
	var text strings.Builder
	for i, k := range pre.kids {
		if i == 0 && k.name == "" {
			text.WriteString(strings.TrimPrefix(k.text, "\n"))
			continue
		}
		for _, n := range k.find(func(*node) bool { return true }) {
			switch n.name {
			case "":
				text.WriteString(n.text)
			case "code", "span":
			default:
				return "", fmt.Errorf("<%s> inside a <pre>: write < as &lt;", n.name)
			}
		}
	}
	s := text.String()
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s, nil
}

// runExample returns what a terminal would show, and the exit code.
func runExample(t *testing.T, e example) (string, int) {
	t.Helper()
	dir := t.TempDir()
	env := gitEnv()
	write := func(files map[string]string) {
		for name, body := range files {
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = dir, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	write(e.base)
	if e.inGit() {
		git("init", "-q")
		git("add", "-A", "-f")
		git("-c", "user.name=3dl", "-c", "user.email=3dl@example.invalid", "commit", "-q", "--allow-empty", "-m", "base")
		git("tag", "base")
		write(e.staged)
		git("add", "-A", "-f")
	}
	write(e.files)
	var out bytes.Buffer
	cmd := exec.Command(bin, e.args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return out.String(), exit.ExitCode()
	case err != nil:
		t.Fatal(err)
	}
	return out.String(), 0
}

// gitEnv is the environment without the machine's git settings: no global or system config,
// ignore or attributes file, and no GIT_DIR or index from a hook that runs the tests.
func gitEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") })
	return append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_ATTR_NOSYSTEM=1", "XDG_CONFIG_HOME="+os.DevNull)
}

// drift is empty when the page says what 3dl did, and otherwise shows where they differ.
func drift(e example, output string, exit int) string {
	if output == e.output && exit == e.exit {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s, example %q: the page and `3dl %s` differ\n", e.page, e.name, strings.Join(e.args, " "))
	if exit != e.exit {
		fmt.Fprintf(&b, "exit code: expected %d, actual %d\n", e.exit, exit)
	}
	want, got := slices.Collect(strings.Lines(e.output)), slices.Collect(strings.Lines(output))
	line := func(lines []string, i int) string {
		if i >= len(lines) {
			return "(no line)"
		}
		return "|" + strings.TrimSuffix(lines[i], "\n") + "|"
	}
	for i := range max(len(want), len(got)) {
		if i >= len(want) || i >= len(got) || want[i] != got[i] {
			fmt.Fprintf(&b, "line %d\n  expected (page): %s\n  actual   (3dl):  %s\n", i+1, line(want, i), line(got, i))
		}
	}
	return b.String()
}

func verify(t *testing.T, e example) {
	t.Helper()
	output, exit := runExample(t, e)
	if d := drift(e, output, exit); d != "" {
		t.Error(d)
	}
}

func TestSiteExamples(t *testing.T) {
	var htmlFiles []string
	for f := range siteFiles(t) {
		if strings.HasSuffix(f, ".html") {
			htmlFiles = append(htmlFiles, f)
		}
	}
	slices.Sort(htmlFiles)
	eachPage(t, htmlFiles, func(t *testing.T, page string, doc *node) {
		examples, problems := pageExamples(page, doc)
		for _, p := range problems {
			t.Error(p)
		}
		for _, e := range examples {
			t.Run(e.name, func(t *testing.T) { verify(t, e) })
		}
	})
}

func TestHowItWorksIsAVerifiedExample(t *testing.T) {
	sections := load(t, "index.html").all("section")
	how := one(t, slices.DeleteFunc(sections, func(n *node) bool { return n.attr["id"] != "how" }), `<section id="how">`)
	if strings.Contains(strings.Join(blocks(how), " "), "signup.go:42") {
		t.Error(`the hand-written output "✗ signup.go:42 …" is still in the section; 3dl never prints it`)
	}
	examples, problems := pageExamples("index.html", how)
	for _, p := range problems {
		t.Error(p)
	}
	for _, e := range examples {
		if e.name != "how-it-works" {
			continue
		}
		if e.exit != 1 {
			t.Errorf("data-exit=%d: the card shows a pull request failing, which is exit code 1", e.exit)
		}
		verify(t, e)
		return
	}
	t.Error(`index.html: section "how" has no <figure class="example" data-example="how-it-works">`)
}

// The checker's own tests. load takes a path from website/, hence the way into testdata.
func fixture(t *testing.T, name string) ([]example, []error) {
	t.Helper()
	return pageExamples(name, load(t, "../cli/website/testdata/"+name))
}

func TestExampleThatMatchesPasses(t *testing.T) {
	examples, problems := fixture(t, "examples-ok.html")
	if len(problems) != 0 || len(examples) != 2 {
		t.Fatalf("got %d examples, want 2; problems: %v", len(examples), problems)
	}
	// The HTML escapes and highlighting are not part of the file.
	if got, want := examples[0].files["src/signup.go"], "package signup\n\n// <T> is a user & a \"name\".\ntype NewUser struct{}\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
	for _, e := range examples {
		t.Run(e.name, func(t *testing.T) { verify(t, e) })
	}
}

func TestExampleThatDriftsShowsADiff(t *testing.T) {
	examples, problems := fixture(t, "examples-drift.html")
	if len(problems) != 0 || len(examples) != 1 {
		t.Fatalf("got %d examples, want 1; problems: %v", len(examples), problems)
	}
	output, exit := runExample(t, examples[0])
	want := "examples-drift.html, example \"stale\": the page and `3dl check .` differ\n" +
		"exit code: expected 0, actual 1\n" +
		"line 1\n" +
		"  expected (page): |✗ a.go:1 introduces \"user\"|\n" +
		"  actual   (3dl):  |a.go:1:4: \"user\" is on the avoid list — use \"practitioner\" [vocab]|\n" +
		"line 2\n" +
		"  expected (page): (no line)\n" +
		"  actual   (3dl):  |1 finding(s)|\n"
	if got := drift(examples[0], output, exit); got != want {
		t.Errorf("diff:\n%s\nwant:\n%s", got, want)
	}
}

func TestBlocksThatCannotBeVerifiedAreRejected(t *testing.T) {
	examples, problems := fixture(t, "examples-bad.html")
	if len(examples) != 1 {
		t.Errorf("got %d examples, want only the first \"twice-named\"", len(examples))
	}
	want := []string{
		`"": no data-example name`,
		`"no-run": want exactly one <pre data-run>, got 0`,
		`"two-runs": want exactly one <pre data-run>, got 2`,
		`"other-program": data-run="rm -rf ." must run 3dl`,
		`"pipe": data-run="3dl check . | head" needs a shell`,
		`"no-exit": data-exit="" is not an exit code`,
		`"escapes": file "../a.go" is not a path inside the example`,
		`"same-file": file "a.go" is there twice`,
		`"plain-pre": every <pre> needs data-file or data-run`,
		`"unescaped": <T> inside a <pre>`,
		`"twice-named": the name is used twice`,
		`<figure data-example="class-typo"> is not part of`,
		`<pre data-run="3dl check"> is not part of`,
		`<pre data-exit="0"> is not part of`,
		`"unknown-git": data-git="commited" is not "base" or "staged"`,
		`"two-bases": file "a.go" is there twice`,
		`"two-afters": file "a.go" is there twice`,
		`"git-on-run": data-git belongs on a <pre data-file>`,
		`<pre data-git="staged"> is not part of`,
	}
	if len(problems) != len(want) {
		t.Errorf("got %d problems, want %d: %v", len(problems), len(want), problems)
	}
	for _, w := range want {
		if !slices.ContainsFunc(problems, func(p error) bool { return strings.Contains(p.Error(), w) }) {
			t.Errorf("no problem says %s", w)
		}
	}
}

func TestGitExamplesMatch(t *testing.T) {
	examples, problems := fixture(t, "examples-git.html")
	if len(problems) != 0 || len(examples) != 3 {
		t.Fatalf("got %d examples, want 3; problems: %v", len(examples), problems)
	}
	for _, e := range examples {
		t.Run(e.name, func(t *testing.T) { verify(t, e) })
	}
}

func TestGitExampleThatDriftsShowsADiff(t *testing.T) {
	examples, problems := fixture(t, "examples-git-drift.html")
	if len(problems) != 0 || len(examples) != 1 {
		t.Fatalf("got %d examples, want 1; problems: %v", len(examples), problems)
	}
	output, exit := runExample(t, examples[0])
	want := "examples-git-drift.html, example \"old-line\": the page and `3dl check --diff base` differ\n" +
		"line 1\n" +
		"  expected (page): |a.go:1:4: \"user\" is on the avoid list — use \"practitioner\" [vocab]|\n" +
		"  actual   (3dl):  |a.go:2:4: \"user\" is on the avoid list — use \"practitioner\" [vocab]|\n"
	if got := drift(examples[0], output, exit); got != want {
		t.Errorf("diff:\n%s\nwant:\n%s", got, want)
	}
}

// The harness reads no global or system git config, and is not led astray by a GIT_DIR that a
// hook running the tests would pass on.
func TestGitExamplesIgnoreTheMachinesGitSettings(t *testing.T) {
	home := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Reading either of these fails the commit or hides the files.
	write(".gitconfig", "[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = no-such-gpg\n")
	write(".config/git/ignore", "*.go\n")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_DIR", filepath.Join(home, "elsewhere"))

	examples, _ := fixture(t, "examples-git.html")
	if len(examples) == 0 {
		t.Fatal("no examples")
	}
	for _, e := range examples {
		t.Run(e.name, func(t *testing.T) { verify(t, e) })
	}
}

// Card 2 shows the diff gate: a full scan of its repo reports the old line too (#60).
func TestCard2ShowsTheDiffGate(t *testing.T) {
	doc := load(t, "index.html")
	if strings.Contains(strings.Join(blocks(doc), " "), "scans a whole folder") {
		t.Error(`the "scans a whole folder" sentence is still there`)
	}
	examples, problems := pageExamples("index.html", doc)
	for _, p := range problems {
		t.Error(p)
	}
	i := slices.IndexFunc(examples, func(e example) bool { return e.name == "how-it-works" })
	if i < 0 {
		t.Fatal("no how-it-works example")
	}
	e := examples[i]
	if got := strings.Join(e.args, " "); got != "check --diff base" {
		t.Fatalf("card 2 runs `3dl %s`, want `3dl check --diff base`", got)
	}
	if !strings.Contains(e.output, "1 finding(s)") {
		t.Errorf("want only the new line reported, got:\n%s", e.output)
	}
	full := e
	full.args = []string{"check"}
	if all, _ := runExample(t, full); !strings.Contains(all, "2 finding(s)") {
		t.Errorf("want an old flagged line that --diff leaves alone; a full scan says:\n%s", all)
	}
}

// The file name, command and outcome are real text, and must say what the attributes say (#64).
func TestVisibleTextMustMatchTheAttributes(t *testing.T) {
	examples, problems := fixture(t, "examples-labels.html")
	if len(examples) != 1 {
		t.Errorf("got %d examples, want only \"right\"", len(examples))
	}
	want := []string{
		`"wrong-command": the command line says "$ 3dl audit", the attributes say "$ 3dl check"`,
		`"wrong-name": the file name says "b.go", the attributes say "a.go"`,
		`"wrong-stage": the file name says "a.go (staged)", the attributes say "a.go (committed on base)"`,
		`"wrong-outcome": the outcome label says "✓ pass · exit 0", the attributes say "✗ fail · exit 1"`,
		`"no-name": no <p class="file-name">a.go</p> right before its <pre>`,
		`"no-command": no <p class="command">$ 3dl check</p> right before its <pre>`,
		`"no-outcome": no <p class="outcome">✓ pass · exit 0</p> right after its <pre>`,
		`"stray-label": <p class="outcome"> "✗ fail · exit 1" labels no <pre>`,
	}
	if len(problems) != len(want) {
		t.Errorf("got %d problems, want %d: %v", len(problems), len(want), problems)
	}
	for _, w := range want {
		if !slices.ContainsFunc(problems, func(p error) bool { return strings.Contains(p.Error(), w) }) {
			t.Errorf("no problem says %s", w)
		}
	}
}

// Generated text cannot be selected or found by a browser search.
func TestExamplesHaveNoGeneratedText(t *testing.T) {
	siteFiles(t) // so that a change to the stylesheet is not hidden by a cached pass
	css, err := os.ReadFile(filepath.Join(filepath.FromSlash(root), "site.css"))
	if err != nil {
		t.Fatal(err)
	}
	rules := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(css), "")
	content := regexp.MustCompile(`(?:^|[;\s])content\s*:`)
	for _, rule := range regexp.MustCompile(`([^{}]*)\{([^{}]*)\}`).FindAllStringSubmatch(rules, -1) {
		if strings.Contains(rule[1], ".example") && content.MatchString(rule[2]) {
			t.Errorf("site.css generates text in an example: %s", strings.TrimSpace(rule[1]))
		}
	}
}
