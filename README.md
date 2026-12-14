# 3D-Linter

[![GuildMark](https://guildmark.cloud/brand/badges/guildmark.svg)](https://guildmark.cloud)

> Working title — 3D as in Domain-Driven Design; the final name is open item 1 in [docs/SPEC.md](docs/SPEC.md).

**Enforce your agreed domain vocabulary in code, comments, and docs — automatically, at PR time, without ceremony.**

Teams that practice Domain-Driven Design write a glossary of canonical terms with forbidden synonyms — then nothing enforces it, and the vocabulary silently drifts. 3D-Linter reads a `.glossary.yml` from the repo and fails pull requests that introduce avoided terms.

The one architectural law: **the gate is deterministic; AI is advisory.** Same input, same verdict, every run, offline. No LLM ever sits in the blocking path.

## Repo layout

One product, one engine, many surfaces — each surface is a top-level folder wrapping the same CLI:

| Folder | What it is |
|---|---|
| [`cli/`](cli/) | The `3dl` Go CLI — the whole engine lives here; every other surface is a thin wrapper |
| [`github-action/`](github-action/) | Composite GitHub Action running the gate with inline PR annotations |
| [`gitlab/`](gitlab/) | GitLab CI recipe: the gate on merge requests, plus a SARIF report |
| [`website/`](website/) | Static site explaining the tool (no build step — deploy the folder as-is) |
| [`docs/`](docs/) | [The product spec](docs/SPEC.md) — the behavioral contract the code implements |

Future surfaces (`jenkins/`) land as sibling folders wrapping the same binary — SARIF/JSON output already covers most of what they need. pre-commit needs no folder: a local hook runs `3dl check --staged` ([recipe](cli/README.md#as-a-pre-commit-hook)).

## Quickstart

```console
$ go install github.com/RomanosTrechlis/3d-linter/cli/cmd/3dl@v1
$ 3dl init            # scaffolds .glossary.yml + a GitHub Actions workflow
$ 3dl check --diff main
```

See [cli/README.md](cli/README.md) for the full command reference and glossary format, and [github-action/README.md](github-action/README.md) for CI setup.

This repo gates itself: [.glossary.yml](.glossary.yml) holds the project's own domain language (Term, Finding, Gate, Advisor, Rule Pack…), and CI runs the action on every PR.

## Status

**v1.0.0** — every "M" requirement in [docs/SPEC.md](docs/SPEC.md) (the spec's v0 scope): glossary loading (multiple per repo, nearest ancestor wins), regex token scanner, diff-only gating, reasoned suppressions, `text|json|sarif|github` output, GitHub Action, golden-output determinism test. Home: [github.com/RomanosTrechlis/3d-linter](https://github.com/RomanosTrechlis/3d-linter). The project name itself is still open item 1 — settle it before the Action is published, since marketplace renames are painful.

Deliberately **not** built yet, per the spec's priority ladder: Contextive import (F3), tree-sitter declaration awareness (F8), `3dl fix` (F9), the GitLab recipe (F12), IDE surface (F13), and everything Advisor (F14–F17).

## Development

```console
$ cd cli
$ go test ./...       # includes the golden-output lock (N1) and the e2e suite
$ go test ./e2e/ -v   # e2e only: builds the real 3dl binary and runs it like a user
$ rm -rf cover cover.txt && E2E_COVER_DIR=$PWD/cover go test -count=1 ./e2e/ && go tool covdata percent -i cover  # what the e2e suite reaches
$ go tool covdata textfmt -i cover -o cover.txt && go tool cover -html cover.txt  # line by line
$ go test ./cmd/... -run TestGolden -update   # regenerate goldens after intended changes
$ PRECISION=1 go test ./e2e/ -run TestPrecision -v   # local-only: false-positive baseline on real repos
```

See [cli/e2e/testdata/precision/README.md](cli/e2e/testdata/precision/README.md) for reviewing those Findings and updating the baseline. Benchmarks with the diff-mode time budget, and long fuzzing sessions, are in [cli/README.md](cli/README.md#speed-n3) (Speed and Fuzzing).

Mutation testing (local only, not run in CI) uses [gremlins](https://github.com/go-gremlins/gremlins):

```console
$ go install github.com/go-gremlins/gremlins/cmd/gremlins@latest
$ cd cli
$ gremlins unleash ./...                                          # each mutant runs only its own package's tests (~1 min)
$ gremlins unleash --integration --timeout-coefficient 3 ./...   # full suite incl. cli/e2e per mutant (~3 min)
```

`LIVED` lines are code no test checks. A few are equivalent mutants (the change cannot alter behaviour) and are expected to stay alive.

gremlins runs each mutant in a copy of `cli/` alone, so `e2e/TestActionGate`, which reads `../github-action/`, skips itself there.

## License

[Apache-2.0](LICENSE). The deterministic Gate — everything in this repo — is free forever.
