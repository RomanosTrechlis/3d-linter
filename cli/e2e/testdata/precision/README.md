# Precision baseline (N2)

`TestPrecision` (in `cli/e2e/precision_test.go`) audits real open-source repos with realistic glossaries and compares the Findings per repo and per Term with `baseline.json`. It clones from GitHub and is local-only: it is skipped unless `PRECISION=1`, and never runs in CI.

| Repo | Kind | Glossary |
|---|---|---|
| [spf13/cobra](https://github.com/spf13/cobra) | Go | `cobra.yml` |
| [pmndrs/zustand](https://github.com/pmndrs/zustand) | TypeScript | `zustand.yml` |
| [psf/requests](https://github.com/psf/requests) | Python | `requests.yml` |
| [rust-lang/book](https://github.com/rust-lang/book) | docs-heavy (Markdown) | `book.yml` |

Each repo is pinned to a commit in `precisionRepos`, so the baseline only moves when `3dl` or a glossary changes.

## Run

```console
$ cd cli
$ PRECISION=1 go test ./e2e/ -run TestPrecision -v
```

Clones are cached in your user cache dir (`3dl-precision`; override with `PRECISION_CACHE=/some/dir`) and reused while the pin matches. The test fails when any repo's count for a Term differs from the baseline.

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

and commit `baseline.json` with the change, saying in the PR why the counts moved. To add a repo, append it to `precisionRepos` with a full commit SHA and add `<name>.yml` here.
