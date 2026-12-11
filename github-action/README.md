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
      - uses: RomanosTrechlis/3d-linter/github-action@v1
```

And a `.glossary.yml` at the repo root:

```yaml
terms:
  - use: practitioner # your canonical term
    avoid: [user, customer]
    reason: '"user" is too generic and "customer" implies payment'
```

`3dl init` writes both files for you. The action builds the CLI inside the runner, so there is no separate binary to fetch or trust.

The default shallow checkout (`fetch-depth: 1`) is enough. On a shallow checkout the action fetches only the tip of the base branch, then deepens the history of both the base tip and the checked-out commit together (`git fetch --deepen`: 1 level, then 10, 100 and 1000 more) until they share a merge base, and diffs from that. Neither side's full history is downloaded. On a `pull_request` checkout one level is usually enough: GitHub's premerged commit has the base tip it was made from as its first parent, so a base that moved on since the merge ref was made (a re-run job, or a push racing the checkout) no longer counts the base's later changes as the PR's. More levels are needed only when the base moved on by more than one commit or was force-pushed, and the loop handles that.

If a deepen fetch fails (network, auth, a commit the server won't serve), the step shows git's error, adds an error annotation and exits with code 2 rather than gate the wrong lines.

You only need `fetch-depth: 0` when no merge base turns up within those 1,111 levels of either tip: a branch with more than about 1,100 commits of its own, a base that gained more than about 1,100 commits since the branch forked (for example a push build with `base` set on a long-lived branch), or a base that shares no history with HEAD. The step then adds a warning annotation and falls back to diffing against the base tip, which can gate lines the base changed after the branch forked. With `fetch-depth: 0` the action skips all of this: it fetches the base branch as before and behaves exactly as `3dl check --diff origin/<base>`.

## Inputs

| Input | Default | Notes |
|---|---|---|
| `base` | the PR base branch | Diff-only mode gates lines added/modified since this ref. Empty (e.g. push builds) → the whole tree is gated. |
| `format` | `github` | `github` renders inline PR annotations via workflow commands — no code-scanning permissions needed. Use `sarif` with `output-file` if you prefer uploading to code scanning. |
| `output-file` | — | Write the report to this path (relative to the workspace; its folder must exist) instead of the step log. The exit code does not change. With `format: github` the annotations go to the file too, so none show on the PR. Needs a release later than v1.2.0. |
| `args` | — | Extra `3dl check` arguments, e.g. `--strings`. |

Findings exit the step with code 1, which fails the check — that is the gate.

## Pinning

`@v1` follows the latest v1.x release, so fixes arrive without a workflow change and nothing breaking lands under it. To freeze the exact code, pin a release (`@v1.0.0`) or a full commit SHA. Avoid `@master`: it moves with every push to this repository.

```yaml
- uses: RomanosTrechlis/3d-linter/github-action@<full-commit-sha>
```

The action builds the engine with the Go version declared in `cli/go.mod` (not whatever "stable" is that day), and `cli/go.sum` pins every dependency's content hash, so a given commit builds with the same toolchain version and the same dependencies every time.

## Publishing note

Marketplace listing requires an `action.yml` at the repo root; when the name (spec open item 1) is settled, add a root-level shim that delegates here, or split this folder into its own repo. Until then, reference the action by path: `RomanosTrechlis/3d-linter/github-action@v1`.

## Other CI systems

GitLab CI and Jenkins surfaces are planned as sibling folders; pre-commit already works through a local hook ([recipe](../cli/README.md#as-a-pre-commit-hook)). The same binary already serves them today: run `3dl check --diff "$BASE" --format sarif` in any runner and feed the SARIF wherever your platform wants it.
