// 3dl — the deterministic domain-vocabulary gate (F10).
// Single static binary, no network calls, exit 0/1 (2 on errors).
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"

	"github.com/spf13/cobra"

	"github.com/RomanosTrechlis/3d-linter/cli/pkg/diff"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/engine"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/report"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/rules/vocab"
	"github.com/RomanosTrechlis/3d-linter/cli/pkg/scan"
)

var version = "" // set via -ldflags "-X main.version=..."; else see buildVersion

// buildVersion prefers -ldflags, then the module version Go stamps on
// `go install …@v1` (and on builds in a git checkout), else "dev".
func buildVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

// errFindings signals exit code 1 without an error message (the findings are
// the message).
var errFindings = errors.New("findings")

func main() {
	root := &cobra.Command{
		Use:           "3dl",
		Short:         "Enforce your domain glossary in code, comments, and docs — deterministically.",
		Version:       buildVersion(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(checkCmd(), auditCmd(), initCmd())
	if err := root.Execute(); err != nil {
		if errors.Is(err, errFindings) {
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "3dl:", err)
		os.Exit(2)
	}
}

type runOpts struct {
	glossary string // explicit glossary path (F1 "path configurable"); empty = discover
	base     string // diff base ref; empty = full scan
	staged   bool   // gate only what the next commit adds (pre-commit hooks)
	strings  bool   // scan string literals (F4 opt-in)
	// sarifSuppressed keeps suppressed Findings in SARIF output.
	sarifSuppressed bool
	// streamAbove: past this many files read, each file is matched as it is
	// scanned instead of the whole tree's tokens being held at once (#35).
	streamAbove int
}

// run wires scan → packs → engine for a tree. Shared by check, audit, and the
// golden test (N1).
func run(dir string, o runOpts) (engine.Result, error) {
	if dir == "" {
		dir = "."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return engine.Result{}, err
	}
	var gs []*vocab.Glossary
	if o.glossary != "" {
		g, err := vocab.Load(o.glossary, "")
		if err != nil {
			return engine.Result{}, err
		}
		gs = []*vocab.Glossary{g}
	} else if gs, err = vocab.Discover(abs); err != nil {
		return engine.Result{}, err
	}
	if len(gs) == 0 {
		return engine.Result{}, fmt.Errorf("no .glossary.yml found under %s — run `3dl init`", dir)
	}
	for _, g := range gs {
		for _, w := range g.Warnings {
			fmt.Fprintln(os.Stderr, "3dl: warning:", w)
		}
	}
	opt := scan.Options{Strings: o.strings, Declarations: true}
	var changed diff.LineSet
	switch {
	case o.staged:
		changed, err = diff.Staged(abs)
	case o.base != "":
		changed, err = diff.Changed(abs, o.base)
	}
	if err != nil {
		return engine.Result{}, err
	}
	if changed != nil {
		// N3: a PR touching 3 files reads 3 files, not the whole repo.
		opt.Only = func(rel string) bool { return changed[rel] != nil }
	}
	packs := []engine.Pack{vocab.New(gs)}
	res, model, err := engine.RunTree(abs, opt, changed, packs, o.streamAbove)
	if err != nil {
		return engine.Result{}, err
	}
	var reserved []string
	for _, g := range gs {
		reserved = append(reserved, g.ReservedWarnings(model.Languages)...)
	}
	slices.Sort(reserved)
	for _, w := range slices.Compact(reserved) { // glossaries may avoid the same word
		fmt.Fprintln(os.Stderr, "3dl: warning:", w)
	}
	return res, nil
}

// render prints res. GitHub code scanning ignores a SARIF suppression and opens
// an alert, so SARIF gets the suppressed Findings only when asked (#65).
func render(format string, res engine.Result, o runOpts) error {
	if format == "sarif" && !o.sarifSuppressed {
		res.Suppressed = nil
	}
	return report.Render(os.Stdout, format, res)
}

func checkCmd() *cobra.Command {
	var o runOpts
	var format string
	c := &cobra.Command{
		Use:   "check [path]",
		Short: "Gate: scan and exit 1 if Findings exist (use --diff for diff-only mode)",
		Long: "Scans the tree and exits 1 when Findings exist.\n" +
			"With --diff BASE, only lines added or modified since BASE are gated\n" +
			"(diff-only mode — the default posture for CI).\n" +
			"With --staged, only lines the next commit adds or modifies are gated\n" +
			"(for pre-commit hooks; untracked and unstaged-only files are ignored).",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := run(pathArg(args), o)
			if err != nil {
				return err
			}
			if err := render(format, res, o); err != nil {
				return err
			}
			if len(res.Findings) > 0 {
				return errFindings
			}
			return nil
		},
	}
	addCommonFlags(c, &o, &format)
	c.Flags().StringVar(&o.base, "diff", "", "git base ref: gate only lines added/modified since this ref")
	c.Flags().BoolVar(&o.staged, "staged", false, "gate only lines the next commit adds/modifies (pre-commit hooks)")
	c.MarkFlagsMutuallyExclusive("diff", "staged")
	return c
}

func auditCmd() *cobra.Command {
	var o runOpts
	var format string
	var gate bool
	c := &cobra.Command{
		Use:   "audit [path]",
		Short: "Full-repo scan with an advisory exit code (0 even with Findings)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := run(pathArg(args), o)
			if err != nil {
				return err
			}
			if err := render(format, res, o); err != nil {
				return err
			}
			if gate && len(res.Findings) > 0 {
				return errFindings
			}
			return nil
		},
	}
	addCommonFlags(c, &o, &format)
	c.Flags().BoolVar(&gate, "gate", false, "exit 1 when Findings exist")
	return c
}

func addCommonFlags(c *cobra.Command, o *runOpts, format *string) {
	c.Flags().StringVar(&o.glossary, "glossary", "", "use one specific glossary file instead of discovery")
	c.Flags().BoolVar(&o.strings, "strings", false, "also scan string literal contents (off by default)")
	c.Flags().StringVar(format, "format", "text", "output format: text|json|sarif|github")
	c.Flags().IntVar(&o.streamAbove, "stream-above", 10000, "past this many files, match each file as it is scanned to keep memory flat (same output)")
	c.Flags().BoolVar(&o.sarifSuppressed, "sarif-suppressed", false, "keep suppressed Findings in SARIF output (GitHub code scanning shows them as open alerts)")
}

func pathArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "."
}
