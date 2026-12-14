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
| requests | hook (callback) | realistic | 1 | 1 | 0 | none since #40 allowed `callback function`; the TP is "callback hooks" in `models.py` (debatable) |
| requests | transport adapter (transport) | realistic | 0 | 0 | 0 | none since #33 (was the use Term wrapped across two lines) |
| book | panic (crash) | realistic | 16 | 7 | 9 | crashes that are not panics: C nulls, servers, UB, aborts, the foreword's memory bugs |
| **realistic total** | | | **21** | **9** | **12** | **FP rate 57%** |
| cobra | flag (switch) | probe | 2 | 0 | 2 | Go `switch` in Markdown code fences, in two files |
| requests | session (client) | probe | 19 | 0 | 19 | `client_cert`, `http.client` in comments and docs, "client error", TLS client certificates, "client code" in docstrings |
| book | trait (interface) | probe | 32 | 0 | 32 | API, FFI, ABI, user interface, `LICENSE-APACHE` (2) |

Declaration-aware scanning (F8) left the realistic rate unchanged: none of its false positives were code references to another library. It took one probe Finding (requests `tests/conftest.py`) and the `http.client` uses in requests' code; the rest are in comments, docstrings and docs, which F8 still reads.

`nostarch/` in the Rust book is a print copy of `src/`, so most book Findings appear twice.

**Realistic rate, old unit → new unit:** 67% (35 of 52 occurrences) → 61% (14 of 23 Findings). This is a change of unit, not a precision fix. Precision is measured in the new unit from here on. The [allowed phrases](#allowed-phrases) below then took it from 61% (14 of 23) to 57% (12 of 21).

### Mixed groups

A mixed group is a Finding with both lines the team would change and lines it would not. It counts as a TP in the table. There are none: the one there was, book `nostarch/chapter09.md` `crash`, lost its FP lines 71 and 86 to the allowed phrase `crash and burn`, and keeps its TP line 584 ("call `panic!` and crash the program").

## Allowed phrases

A glossary gets an allowed phrase (`allow:`) only where its team would plausibly write one after a first audit, never just to lower the count. Each is recorded here:

| Glossary | Term (avoid) | Allowed phrase | Why the team would write it | Effect |
|---|---|---|---|---|
| `requests.yml` | hook (callback) | `callback function` | the docs call the user's own function a "callback function"; the hook is the event it is registered on | the `docs/user/advanced.rst` Finding (FP, 4 lines) is gone |
| `book.yml` | panic (crash) | `crash and burn` | the sample panic message in ch09 and its output are quoted program text | the `output.txt` Finding (FP) is gone; two FP lines left the `nostarch/chapter09.md` Finding |

Judged with the trade-off rule below: 2 false positives removed, 0 added, 0 true positives lost.

## Trade-off rule

A precision fix tightens matching, so it can also lose true positives (TP). A change ships only if, summed over the whole baseline (realistic and probe rows alike), the false positives it removes minus the ones it adds are at least 5 times the true positives it loses. A change that loses no true positive ships if it lowers the false positive total. Update `baseline.json` and the reviewed tally in the same change.

`baseline.json` counts Findings, so a matcher change that adds or drops lines inside a Finding can leave every count, and the test, unchanged. For each matcher change:

- copy every `<repo>.findings.tsv` before the change, since the next run overwrites it;
- compare the copy with the new file;
- judge again every Finding whose lines changed. A TP or mixed group with no line left that the team would change is a TP lost.

Homonyms (the same word naming another concept: a DOM `container`, a crash that is not a panic) are out of reach for the Gate: matching is exact-token, never semantic. Allowed phrases (where the homonym has a fixed wording), scopes and suppressions handle them now; [F8](../../../../docs/SPEC.md) and the [Advisor (F15)](../../../../docs/SPEC.md) later.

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
