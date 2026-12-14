# 3dl — the CLI

Single static Go binary. No network calls, no telemetry, no accounts (N4). Exit codes: `0` clean, `1` Findings exist, `2` error.

## Install

```console
$ go install github.com/RomanosTrechlis/3d-linter/cli/cmd/3dl@v1
# or from a checkout:
$ cd cli && go build -o 3dl ./cmd/3dl
```

## Commands

| Command | What it does | Exit |
|---|---|---|
| `3dl check [path]` | Scan and gate the whole tree | 1 on Findings |
| `3dl check --diff BASE` | **Diff-only mode** — gate only lines added/modified since `BASE` (uses the merge base when one exists; untracked files count whole) | 1 on Findings |
| `3dl check --staged` | Gate only lines the next commit adds/modifies — for pre-commit hooks; untracked files and unstaged-only edits are ignored | 1 on Findings |
| `3dl audit [path]` | Full-repo scan, advisory — always exits 0 (`--gate` to enforce) | 0 |
| `3dl init [path]` | Scaffold a starter `.glossary.yml` + GitHub Actions workflow | — |

Flags for `check`/`audit`: `--format text|json|sarif|github` · `--glossary FILE` (skip discovery, use one file) · `--strings` (also scan string literal contents — off by default) · `--sarif-suppressed` (keep suppressed Findings in SARIF — off by default) · `--stream-above N` (past N files read, match each file as it is scanned so memory stays flat; same output — default 10000).

## Findings and output formats

A Finding is one avoid word of a Term in one file: it covers every line that uses the word, with plurals, sub-words and casing folded in. Its first occurrence is the anchor. Two avoid words in one file are two Findings, and so is one avoid word in two files. Every format shows a Finding once, and the counts count Findings, not lines. In diff-only mode a Finding covers only the changed lines, so its anchor is the first of those.

| `--format` | A Finding is |
|---|---|
| `text` (default) | one line at the anchor, `file:line:col: message [vocab]`, then `(also 12, 40)`: its other lines, at most 10, then `…` |
| `github` | one `::error` annotation on the anchor line, with the same message and list |
| `json` | one object: `file`, `line`, `col` and `match` are the anchor's, and `locations` holds every occurrence by line then column (`line`, `col`, `match`, plus `note` or `suppress_reason` where set) |
| `sarif` | one result at the anchor; the other occurrences are `relatedLocations` (all of them), and the message links their lines, at most 10 |

## As a pre-commit hook

With [pre-commit](https://pre-commit.com), add a local hook to `.pre-commit-config.yaml`. pre-commit builds `3dl` itself (and fetches Go if it is not installed), once, then reuses it; bump the version to update:

```yaml
repos:
  - repo: local
    hooks:
      - id: 3dl
        name: 3dl vocabulary gate
        language: golang
        additional_dependencies: [github.com/RomanosTrechlis/3d-linter/cli/cmd/3dl@v1.3.0]
        entry: 3dl check --staged
        pass_filenames: false
```

`--staged` needs v1.1.0 or later. pre-commit stashes unstaged edits before the hook runs, so exactly the staged lines are gated. Called from a plain `.git/hooks/pre-commit` (or another hook manager that does not stash), the unstaged lines of a file you are committing are checked too.

There is no remote `repo:` entry for this repository: pre-commit builds a Go hook with `go install ./...` at the repository root, and the module lives in `cli/`.

## The glossary

`.glossary.yml` (or `.glossary.yaml`), discovered anywhere in the tree. In a monorepo, the **nearest ancestor** glossary owns a file — each project can keep its own language. One glossary per folder: two side by side are an error.

```yaml
scope:                      # optional, relative to this glossary's folder
  include: ["src/**"]       # if given, only matching files are checked
  exclude: ["**/generated/**"] # exclude wins over include
terms:
  - use: practitioner       # the canonical term
    avoid: [user, customer] # forbidden synonyms, written in singular — exact tokens,
                            # plus trivial plural/case variants (user ≙ Users). Never semantic.
    allow: ["user agent"]   # allowed phrases: an avoid word is fine inside one
    definition: A person following their daily practice.
    reason: '"user" is too generic and "customer" implies payment'
    scope:                  # optional: narrows where this term applies, inside the glossary's scope
      exclude: ["auth/**"]
```

Matching covers identifiers in any language (`camelCase`, `snake_case`, `kebab-case`, `PascalCase` are split into words; compound forms match too, so avoiding `blacklist` also flags `black_list`) and prose in comments and Markdown. <!-- 3dl:allow blacklist -- the docs must name the example -->

Words inside one of your own canonical `use` terms are never flagged: with `use: vice mark` + `avoid: [mark]`, both `viceMark` and prose "vice mark" pass while a bare `mark` still fails.

**Allowed phrases quiet a homonym.** An avoid word can be the right word with the wrong meaning: a team that says `hook` avoids `callback`, yet a "callback function" may just be a function the caller passes in. List such phrases on the Term (`allow: ["callback function"]`) and its avoid words inside them are neither Findings nor suppressions. A phrase can be any length and matches like a multi-word `use` term, case-insensitively, with the plural on its last word only (`callback functions`, not `callbacks function`): in prose, in identifiers (`callback_function`, `callbackFunction`), and with a hyphenated or camelCase name counted as one word (`callback-based API`, `callback URLs`). It is also allowed inside a longer identifier (`addCallbackFunction`) and wrapped onto the next line, in code too. In prose, two words on one line must be separated by a single byte (normally a space), so markup (`**callback** function`), a double space or a curly apostrophe breaks a phrase. So does a longer name where the phrase has a word: `myCallback URL` before it, or a suffix on its last word, as `the user agent-based filter` still flags `user` under `allow: ["user agent"]` (list `user agent-based` as its own phrase). It covers only its own Term's avoid words. `3dl` warns on stderr about a phrase that contains none of them, one that does nothing because an earlier Term lists the same avoid word (move it there), and one that is the avoid word itself (`allow: ["call back"]` allows every `callback`).

**Write avoid words in singular.** `user` also matches `users`, but an avoid word is never reduced: `avoid: [news]` matches `news` only, not the unrelated `new`. When an avoid word ends in `s`, `3dl` prints a warning on stderr (your report on stdout is unaffected). Plural expansion is English-only (`s`/`es`/`ies`); for other languages list the plural forms you want.

**A reserved word is never flagged in its own language.** If you avoid a word that a language reserves (`switch`, `lambda`, `class`), a bare occurrence of it is not a Finding in that language's files: it is syntax, and nobody can rename it. `3dl` ships the hard reserved words of Go, TypeScript/JavaScript, Python, Java and C#, including C#'s predefined type names (`int`, `string`, `object`); contextual words (`record`, `type`, `match`, `var`) and builtins (`error`, `list`, Go's `string`) are not on the lists, so avoiding them still works. A file's language comes from its extension only (`.go`, `.ts .tsx .js .jsx .mjs .cjs`, `.py`, `.java`, `.cs`), and Markdown code fences stay prose. The spelling is compared as written, so Go's `Switch` and Python's `none` are identifiers and still flagged, and so are sub-words of an identifier (`switchMode`) and names with `_` or `$` attached (`lambda_`, `$class`). The exemption holds in comments too, because the scanner cannot tell comments from code. When an avoid word is a reserved word of a language your repo contains, `3dl` prints a warning on stderr: `avoid "lambda" is a Python reserved word — it is not flagged in .py files`. When the exempt word is another form of the avoid word, the warning names it: `"params" (a form of avoid "param") is a C# reserved word — it is not flagged in .cs files`, while `param` stays flagged. There is nothing to configure.

**Contextive glossaries are read as is.** Any `*.glossary.yml` (or `.yaml`) with `contexts:` at the top, as [Contextive](https://contextive.tech) writes them, is a glossary: each term's `name` is its `use`, and its `definition` is kept. Add `avoid` (and `allow`, `reason`, `scope` if you want them) to the terms you want enforced; a Contextive glossary with no avoid words flags nothing and `3dl` warns about it. `aliases` are never flagged, because Contextive means words used interchangeably. `examples`, `meta` and `domainVisionStatement` are read and ignored; `imports` are not followed and a context's `paths` are ignored, each with a warning, since a glossary covers its own folder. Any other field is an error, as in `.glossary.yml`.

```yaml
contexts:
  - name: Shipping
    terms:
      - name: Cargo
        definition: Goods carried by a ship.
        aliases: [freight]  # fine to use
        avoid: [load]       # flagged, as in .glossary.yml
```

**Multi-word avoid terms match identifiers only.** `avoid: [end user]` flags `endUser` and `end_user`, but not the two separate words "end user" in a comment or doc; `3dl` warns on stderr when an avoid term has several words. An empty avoid word is a glossary error.

Matching is Unicode-aware, so Greek, accented Latin and other scripts work, and case-folding handles the final sigma (`χρήστης` ≙ `ΧΡΉΣΤΗΣ`). Reported columns are byte offsets: a UTF-8 BOM counts as 3 bytes on line 1, and a CRLF line ending never shifts a column.

> That HTML comment above is a live suppression — this repo gates itself with its own glossary.

## Suppressions

Inline, and the reason is mandatory — a bare allow does not suppress:

```go
id := profile.user // 3dl:allow user -- passport API field, not ours to rename
```

Several directives may share a line (`3dl:allow user -- why 3dl:allow client -- why`); each needs its own reason, and they also work inside `/* */` and `<!-- -->`.

A directive covers a line, not a whole Finding. The occurrences it does not cover stay in the active Finding, anchored at the first of them; the covered ones make a suppressed Finding of their own.

Suppressed Findings stay visible: `text`, `json` and `github` reports count them, and `json` carries their reasons. SARIF leaves them out, because GitHub code scanning ignores a SARIF suppression and would open an alert for each; `--sarif-suppressed` keeps them with their justification, one suppression entry per distinct reason.

## What is deliberately skipped

- Directories: `.git`, `.hg`, `.svn`, `node_modules`, `vendor`, `testdata`, `dist`, `build`, `target`, `__pycache__`, `.svelte-kit`, `.next`, `.nuxt`, `.venv`, `venv`, `.tox`
- In diff-only mode, every file the change did not touch (only changed files are read)
- Files: binaries (a NUL byte in the first 8,000 bytes, as git decides), files over 1 MiB (exactly 1 MiB is scanned), lockfiles, `*.min.*`, `*.svg`, `*.map`, and glossary files themselves
- Changelogs, in every mode: they record the past and legitimately name avoid words. That is any file named `CHANGELOG`, `CHANGES`, `HISTORY`, `NEWS`, `RELEASES`, `RELEASE-NOTES` or `RELEASE_NOTES` (any casing) with no extension or `.md`, `.markdown`, `.rst`, `.txt` or `.adoc`; `history.go` is code and stays scanned, and so do fragment folders such as `changelog.d/`
- Symlinks, to files or directories, inside or outside the tree, and other non-regular files (FIFOs, devices) — they are never followed or read, in diff-only mode too. The one exception is a symlinked glossary, which is read, so projects can share one
- Unreadable files (skipped silently, the scan goes on)
- In Go, TypeScript/JavaScript, Python, Java and C# code, names that are only referenced, not declared (SPEC F8): `http.Client`, `req.Header` and calls to functions declared elsewhere pass; a type, class, function, method, variable, constant, parameter, field, property, label or import alias you declare is checked (in Python also `self.x = …`). Comments and strings are read as before. A file with a syntax error is scanned as before. It runs on a pure-Go tree-sitter parser (no cgo); each language's declaration rules are a query in `pkg/scan/decl/`
- String literal contents, unless `--strings` is passed (quotes are read line by line; by file extension, Go raw strings, JavaScript/TypeScript template literals, Java text blocks, C# verbatim and raw strings and Python triple-quoted strings may span lines. Python docstrings stay scanned. Any other extension masks single lines only, and so does a file where such a string is still open at its end (likelier a misread opener than a real one). A misread that closes later hides Findings until it does. Per-language accuracy arrives with tree-sitter, SPEC F8)

## Determinism (N1)

Same repo state + same glossary + same base ref → byte-identical output, on any OS, offline. Locked by the golden test in `cmd/3dl/golden_test.go`; regenerate with `go test ./cmd/... -run TestGolden -update` after intended changes.

## Speed (N3)

`e2e/budget_test.go` holds diff-only mode to under 1 s, and under a tenth of a full check, on a generated 5,000-file repo with one changed file (local only, like the rest of `e2e`; `-short` skips it). Benchmarks cover scanning (`pkg/scan`) and matching (`pkg/rules/vocab`) on generated input:

```console
$ cd cli
$ go test -run '^$' -bench . -benchmem -count 10 ./pkg/... > old.txt   # on the base branch
$ go test -run '^$' -bench . -benchmem -count 10 ./pkg/... > new.txt   # with your change
$ go run golang.org/x/perf/cmd/benchstat@latest old.txt new.txt
```

## Fuzzing

The diff parser, scanner and glossary loader have Go fuzz targets. Their seeds run in every `go test`; a long session stays local, one target at a time:

```console
$ go test ./pkg/diff -run '^$' -fuzz FuzzParseUnified -fuzztime 60s
$ go test ./pkg/scan -run '^$' -fuzz FuzzScanFile -fuzztime 60s
$ go test ./pkg/rules/vocab -run '^$' -fuzz FuzzLoad -fuzztime 60s
```

A failure is saved under that package's `testdata/fuzz/` and then replays as a regular test: fix it and commit the file. Brief `0 execs/sec` lines are normal while the fuzzer minimizes a new input; `-fuzzminimizetime 1x` turns that off, to rule out a slow input.

## Architecture

```
cmd/3dl/           CLI (cobra)
pkg/engine/        Rule Pack registry + run orchestration (the pivot)
pkg/rules/vocab/   Rule Pack #1: glossary load, avoid-list matching
pkg/scan/          shared token/file extraction (regex v0)
pkg/diff/          git base-ref diff mapping (Findings ∩ changed lines)
pkg/report/        text / json / SARIF / github renderers (rule-pack-agnostic)
```

A Rule Pack is one Go interface (`engine.Pack`); future packs (conventions, dependency boundaries — spec §9) plug into the same scanning and reporting without touching either.
