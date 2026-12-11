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

Every Finding at the pinned commits, judged by hand. A Finding is one avoid word in one file, so it is a false positive (FP) only if the team behind the glossary would not want any of its lines changed; otherwise it is a true positive (TP).

| Repo | Term (avoid) | Kind | Findings | TP | FP | FP cause |
|---|---|---|---:|---:|---:|---|
| cobra | completion (autocomplete) | realistic | 1 | 1 | 0 | |
| cobra | argument (param) | realistic | 0 | 0 | 0 | none since #32 masked multi-line strings (was shell/PowerShell code in Go raw strings) |
| zustand | store (container) | realistic | 2 | 0 | 2 | a local DOM variable `container` in one test file, CSS classes `.code-container` and `.snippet-container` in one stylesheet |
| zustand | selector (getter) | realistic | 1 | 0 | 1 | JS property getters, a different concept |
| requests | hook (callback) | realistic | 2 | 1 | 1 | user callback functions in `advanced.rst`; the TP is "callback hooks" in `models.py` (debatable) |
| requests | transport adapter (transport) | realistic | 0 | 0 | 0 | none since #33 (was the use Term wrapped across two lines) |
| book | panic (crash) | realistic | 17 | 7 | 10 | crashes that are not panics: C nulls, servers, UB, aborts, the foreword's memory bugs (9), `"crash and burn"` sample output (1) |
| **realistic total** | | | **23** | **9** | **14** | **FP rate 61%** |
| cobra | flag (switch) | probe | 2 | 0 | 2 | Go `switch` in Markdown code fences, in two files |
| requests | session (client) | probe | 20 | 0 | 20 | `client_cert`, `http.client`, "client error", TLS client certificates, "client code" in docstrings |
| book | trait (interface) | probe | 32 | 0 | 32 | API, FFI, ABI, user interface, `LICENSE-APACHE` (2) |

`nostarch/` in the Rust book is a print copy of `src/`, so most book Findings appear twice.

**Realistic rate, old unit → new unit:** 67% (35 of 52 occurrences) → 61% (14 of 23 Findings). This is a change of unit, not a precision fix. Precision is measured in the new unit from here on.

### Mixed groups

A mixed group is a Finding with both lines the team would change and lines it would not. It counts as a TP in the table, and the move to the grouped unit counts it as one TP lost under the trade-off rule below. There is 1:

- book `nostarch/chapter09.md`, `crash`: line 584 is a TP ("call `panic!` and crash the program"); lines 71 and 86 are FP (`"crash and burn"` as a panic message and its output).

## Trade-off rule

A precision fix tightens matching, so it can also lose true positives (TP). A change ships only if, summed over the whole baseline (realistic and probe rows alike), the false positives it removes minus the ones it adds are at least 5 times the true positives it loses. A change that loses no true positive ships if it lowers the false positive total. Update `baseline.json` and the reviewed tally in the same change.

`baseline.json` counts Findings, so a matcher change that adds or drops lines inside a Finding can leave every count, and the test, unchanged. For each matcher change:

- copy every `<repo>.findings.tsv` before the change, since the next run overwrites it;
- compare the copy with the new file;
- judge again every Finding whose lines changed. A TP or mixed group with no line left that the team would change is a TP lost.

Homonyms (the same word naming another concept: a DOM `container`, a "callback function", a crash that is not a panic) are out of reach for the Gate: matching is exact-token, never semantic. Scopes and suppressions handle them now; [F8](../../../../docs/SPEC.md) and the [Advisor (F15)](../../../../docs/SPEC.md) later.

## Run

```console
$ cd cli
$ PRECISION=1 go test ./e2e/ -run TestPrecision -v
```

Clones are cached in your user cache dir (`3dl-precision`; override with `PRECISION_CACHE=/some/dir`) and reused while the pin matches; every run resets and cleans each clone first, so edits made there while reviewing are discarded. The test fails when any repo's count for a Term differs from the baseline.

## Review the Findings

Each run writes `<cache>/<repo>.findings.tsv` and logs the path. It has one line per location, tab-separated: the Finding's anchor (`file:line:col`), the location's `line:col`, `match → use`, and the source line. Lines with the same anchor and Term are one Finding:

```
tests/ssr.test.tsx:47:11	47:11	container → store	const container = document.createElement('div')
tests/ssr.test.tsx:47:11	48:31	container → store	document.body.appendChild(container)
```

For every Finding ask: would the team that wrote this glossary want any of these lines changed? If none, it is a false positive; if only some, it is a mixed group, so list it above. Group the false positives by cause (reserved word, string, third-party name, generic prose…) — a cause that repeats is worth an issue; one-offs are what suppressions are for.

## Update the baseline

After an intended change (a matcher fix, a new glossary Term, a new pin), check the review files, then:

```console
$ PRECISION=1 go test ./e2e/ -run TestPrecision -update
```

and commit `baseline.json` with the change, saying in the PR why the counts moved. Re-review the Terms whose counts or lines moved and update the tally above. To add a repo, append it to `precisionRepos` with a full commit SHA and add `<name>.yml` here.
