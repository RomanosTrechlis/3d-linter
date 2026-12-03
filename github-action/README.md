# 3D-Linter GitHub Action

Thin composite action: builds the CLI in the runner and gates the PR. No server component; nothing leaves the runner (F11/N4).

## Usage

```yaml
name: vocabulary gate
on: pull_request
jobs:
  3dl:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: RomanosTrechlis/3d-linter/github-action@master
```

And a `.glossary.yml` at the repo root:

```yaml
terms:
  - use: practitioner # your canonical term
    avoid: [user, customer]
    reason: '"user" is too generic and "customer" implies payment'
```

`3dl init` writes both files for you. The action builds the CLI inside the runner, so there is no separate binary to fetch or trust.

The default shallow checkout (`fetch-depth: 1`) is enough. The action fetches the base branch and then deepens the checked-out commit's history (`git fetch --deepen`, 1 level first, then 10, 100 and 1000) until the base and HEAD share a merge base, and diffs from that. On a `pull_request` checkout one level always suffices, because GitHub's premerged commit has the base tip it was made from as its first parent. So a base that moved on since the merge ref was made (a re-run job, or a push racing the checkout) no longer counts the base's later changes as the PR's.

You only need `fetch-depth: 0` when no merge base turns up within those 1,111 levels: for example a push build with `base` set, on a branch that forked from the base more than 1,111 commits ago. The step then prints a note on stderr and falls back to diffing against the base tip, which can gate lines the base changed after the PR forked. With `fetch-depth: 0` the action fetches nothing extra and behaves exactly as `3dl check --diff origin/<base>`.

## Inputs

| Input | Default | Notes |
|---|---|---|
| `base` | the PR base branch | Diff-only mode gates lines added/modified since this ref. Empty (e.g. push builds) → the whole tree is gated. |
| `format` | `github` | `github` renders inline PR annotations via workflow commands — no code-scanning permissions needed. Use `sarif` if you prefer uploading to code scanning. |
| `args` | — | Extra `3dl check` arguments, e.g. `--strings`. |

Findings exit the step with code 1, which fails the check — that is the gate.

## Pinning

`@master` moves with every push to this repository, so any workflow that uses it changes behavior the moment this repo does. Pin what you depend on: a release tag once one exists, or a full commit SHA today:

```yaml
- uses: RomanosTrechlis/3d-linter/github-action@<full-commit-sha>
```

The action builds the engine with the Go version declared in `cli/go.mod` (not whatever "stable" is that day), and `cli/go.sum` pins every dependency's content hash, so a given commit builds with the same toolchain version and the same dependencies every time.

## Publishing note

Marketplace listing requires an `action.yml` at the repo root; when the name (spec open item 1) is settled, add a root-level shim that delegates here, or split this folder into its own repo. Until then, reference the action by path: `RomanosTrechlis/3d-linter/github-action@master`.

## Other CI systems

GitLab CI, Jenkins, and pre-commit surfaces are planned as sibling folders. The same binary already serves them today: run `3dl check --diff "$BASE" --format sarif` in any runner and feed the SARIF wherever your platform wants it.
