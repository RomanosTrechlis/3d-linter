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
        with:
          fetch-depth: 0 # full history so diff-only mode can find the merge base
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

Use `fetch-depth: 0`. With the default shallow checkout the action falls back to a direct diff against the fetched base branch. That matches the PR's added lines only while the base tip is still the premerged commit's parent: if the base moved on since (a re-run job, or a push racing the checkout), lines the base changed since then are gated as if the PR added them.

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
