# Precision baseline (N2)

`TestPrecision` (in `cli/e2e/precision_test.go`) audits real open-source repos with realistic glossaries and compares the Findings per repo and per Term with `baseline.json`. It clones from GitHub and is local-only: it is skipped unless `PRECISION=1`, and never runs in CI.

| Repo | Kind | Glossary |
|---|---|---|
| [spf13/cobra](https://github.com/spf13/cobra) | Go | `cobra.yml` |
| [pmndrs/zustand](https://github.com/pmndrs/zustand) | TypeScript | `zustand.yml` |
| [psf/requests](https://github.com/psf/requests) | Python | `requests.yml` |
| [rust-lang/book](https://github.com/rust-lang/book) | docs-heavy (Markdown) | `book.yml` |

Each repo is pinned to a commit in `precisionRepos`, so the baseline only moves when `3dl` or a glossary changes.

Most Terms are ones the project's team could really ship. Three are **probes**, marked in their yml: avoid words chosen to exercise a known false-positive class (a language keyword, a generic word the project itself uses, ordinary English). They are counted separately so they don't hide the realistic rate.

## Reviewed tally

Every Finding at the pinned commits, judged by hand. A false positive (FP) is a line the team behind the glossary would not want changed.

**Unit:** this tally still counts occurrences, one line per Finding, the unit before #36. Since #36 a Finding is one avoid word in one file, and `baseline.json` counts in that unit. #38 re-reviews this tally in the new unit.

| Repo | Term (avoid) | Kind | Findings | TP | FP | FP cause |
|---|---|---|---:|---:|---:|---|
| cobra | completion (autocomplete) | realistic | 1 | 1 | 0 | |
| cobra | argument (param) | realistic | 0 | 0 | 0 | none since #32 masked multi-line strings (was 12: shell/PowerShell code in Go raw strings) |
| zustand | store (container) | realistic | 16 | 0 | 16 | local DOM variable `container` in tests (12), CSS classes `.code-container` (4) |
| zustand | selector (getter) | realistic | 1 | 0 | 1 | JS property getters, a different concept |
| requests | hook (callback) | realistic | 6 | 2 | 4 | user callback functions in docs (2 fewer since #41 skips `HISTORY.md`); TP: "callback hooks" in models.py (debatable) |
| requests | transport adapter (transport) | realistic | 0 | 0 | 0 | none since #33 (was 1: the use Term wrapped across two lines) |
| book | panic (crash) | realistic | 28 | 14 | 14 | crashes that are not panics (UB, aborts, C nulls, servers), `"crash and burn"` sample output |
| **realistic total** | | | **52** | **17** | **35** | **FP rate 67%** (69% before #41, 75% before #31–#33) |
| cobra | flag (switch) | probe | 2 | 0 | 2 | Go `switch` in Markdown code fences (was 17 before reserved words, #31, and string masking, #32) |
| requests | session (client) | probe | 69 | 0 | 69 | `client_cert`, `http.client`, "client error", TLS client certificates, "client code" in docstrings (2 more since #32 scans docstrings, 2 fewer since #41 skips `HISTORY.md`) |
| book | trait (interface) | probe | 62 | 0 | 62 | API, FFI, ABI, user interface, `LICENSE-APACHE` (2) |

`nostarch/` in the Rust book is a print copy of `src/`, so most book Findings appear twice.

## Trade-off rule

A precision fix tightens matching, so it can also lose true positives (TP). A change ships only if, summed over the whole baseline (realistic and probe rows alike), the false positives it removes minus the ones it adds are at least 5 times the true positives it loses. A change that loses no true positive ships if it lowers the false positive total. Update `baseline.json` and the reviewed tally in the same change.

Homonyms (the same word naming another concept: a DOM `container`, a "callback function", a crash that is not a panic) are out of reach for the Gate: matching is exact-token, never semantic. Scopes and suppressions handle them now; [F8](../../../../docs/SPEC.md) and the [Advisor (F15)](../../../../docs/SPEC.md) later.

## Run

```console
$ cd cli
$ PRECISION=1 go test ./e2e/ -run TestPrecision -v
```

Clones are cached in your user cache dir (`3dl-precision`; override with `PRECISION_CACHE=/some/dir`) and reused while the pin matches; every run resets and cleans each clone first, so edits made there while reviewing are discarded. The test fails when any repo's count for a Term differs from the baseline.

## Review the Findings

Each run writes `<cache>/<repo>.findings.tsv`, one Finding per line with its source line, and logs the path:

```
cobra.go:118:2	switch → flag	switch av.Kind() {
```

For every Finding ask: would the team that wrote this glossary want this line changed? If not, it is a false positive. Group them by cause (keyword, string, third-party name, generic prose…) — a cause that repeats is worth an issue; one-offs are what suppressions are for.

## Update the baseline

After an intended change (a matcher fix, a new glossary Term, a new pin), check the review files, then:

```console
$ PRECISION=1 go test ./e2e/ -run TestPrecision -update
```

and commit `baseline.json` with the change, saying in the PR why the counts moved. Re-review the Terms whose counts moved and update the tally above. To add a repo, append it to `precisionRepos` with a full commit SHA and add `<name>.yml` here.
