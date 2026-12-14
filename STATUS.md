# STATUS — 3d-linter

**Status:** Active development
**Last updated:** 2026-12-03
**Stack:** Go (CLI engine) + composite GitHub Action + static HTML website (no build step)
**Repo:** master · clean

## Description
3D-Linter is a deterministic vocabulary gate for pull requests: it reads a `.glossary.yml` of canonical domain terms and forbidden synonyms, then fails PRs that introduce avoided terms in diff-only mode. The one architectural law: the gate is deterministic and offline; any AI-assisted features are advisory only, never in the blocking path.

## Key files
- `cli/` — the `3dl` Go CLI; the whole engine (scanning, rule packs, diff mapping, reporting) lives here
- `github-action/` — thin composite GitHub Action wrapping the CLI for inline PR annotations
- `docs/SPEC.md` — the product spec / behavioral contract
- `website/` — static marketing site (no build step; one self-hosted Umami analytics script), deployed to the Hostinger VPS on change
- `.glossary.yml` — the project's own glossary (dogfoods the tool on itself)
- `graphify-out/` — generated knowledge graph of the repo (`GRAPH_REPORT.md` is the readable summary)

## Notes
- v1.0.0 is released (the spec's v0 scope): glossary loading (multi-glossary, nearest-ancestor), regex token scanner, diff-only gating, reasoned suppressions, text/json/sarif/github output, GitHub Action, and a golden-output determinism test.
- Matching hardening (Nov 2026): Unicode-aware tokenizing (Greek and accented terms match, final sigma folded), avoid words are never singularized (`avoid: [news]` no longer matches `new`) with a stderr warning when one ends in "s", and diff mapping handles a last line with no trailing newline and tab-terminated paths. New CLI, engine and report tests plus github/sarif golden outputs.
- Audit fixes (Dec 2026): diff-only mode works from subfolders, ignores the user's git diff config and only reads changed files; full scans skip Python virtualenvs; ~2.5× faster tokenizing. New `cli/e2e/` suite tests the built binary end to end; it skips itself on GitHub Actions for now.
- Test hardening (Dec 2026): want-annotation fixtures, edge-case, invariant and fuzz tests, mutation testing (~93%), e2e coverage report, benchmarks with a diff-mode time budget, a GitHub Action checkout simulation, and a local precision baseline on real repos. The new tests found and fixed bugs #23–#28 and #30, and the action now works with a shallow checkout (#20). GitHub Actions workflows are paused for now.
- pre-commit: `3dl check --staged` gates only the lines a commit adds (untracked files and unstaged edits never block it); cli/README has the local-hook recipe. Released in v1.1.0.
- v1.2.0 (Dec 2026): allowed phrases per Term, one grouped Finding per avoid word per file (JSON adds `locations`), reserved words never flagged, multi-line string masking, changelogs skipped, SARIF URI and message escaping, and the docs site.
- v1.3.0 (Dec 2026): SARIF leaves out suppressed Findings by default (`--sarif-suppressed` keeps them), and the Action takes `output-file`. `v1` points at it.
- CI is cost-guarded: Linux only on push and PR; the Windows and macOS golden check runs only on `v*` tags and manual dispatch. Both workflows have job timeouts and concurrency groups.
- Project name is still an open item (SPEC §8) — needs settling before the GitHub Action can be published to the Marketplace.
- Contextive glossaries (F3): any `*.glossary.yml` in Contextive's format is read, with `avoid`/`allow`/`reason`/`scope` added to its terms; one glossary per folder. GitLab CI recipe (F12) in `gitlab/`: gate job plus a SARIF report job. Unreleased.
- Deliberately not yet built: tree-sitter declaration awareness, `3dl fix`, IDE surface, Advisor (AI) features.

---
*Maintained for the workspaces dashboard. Update the fields above when project state changes.*
