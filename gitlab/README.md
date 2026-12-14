# 3D-Linter for GitLab CI

Two jobs in [`3dl.gitlab-ci.yml`](3dl.gitlab-ci.yml), both running the same `3dl` binary on merge request pipelines and gating only the lines the merge request adds or changes:

| Job | What it does | Fails on Findings |
|---|---|---|
| `3dl` | The gate: lists Findings in the job log | yes |
| `3dl-sarif` | Writes SARIF and uploads it with `artifacts:reports:sarif`, so Findings show in the merge request and the Vulnerability Report | no: GitLab ingests SARIF only from a job that succeeds |

SARIF ingestion needs GitLab Ultimate, 19.2 or later ([docs](https://docs.gitlab.com/user/application_security/detect/sarif/)). On other tiers drop `3dl-sarif`, or keep it: the report is then only a downloadable artifact. Every Finding has SARIF level `error`, which GitLab shows as High severity.

## Usage

Copy both jobs (and the hidden `.3dl` job they extend) into your `.gitlab-ci.yml`, or include the file. Pin the include to a tag or commit, not a branch, so a change here cannot alter your pipeline unseen:

```yaml
include:
  - remote: https://raw.githubusercontent.com/RomanosTrechlis/3d-linter/<tag-or-commit>/gitlab/3dl.gitlab-ci.yml
```

And a glossary at the repo root: a `.glossary.yml` (`3dl init` writes one), or a [Contextive](https://contextive.tech) `*.glossary.yml` with `avoid` added to its terms ([format](../cli/README.md#the-glossary)).

## Settings

- `THREEDL_VERSION` (default `v1`): the `3dl` version `go install` builds. Set an exact tag, such as `v1.4.0`, for repeatable pipelines.
- `GIT_DEPTH: 0`: the jobs fetch full history, so the merge base with the target branch is present. On a shallow clone, lines the merge request never touched can be reported.
- The base is `CI_MERGE_REQUEST_DIFF_BASE_SHA`, the commit the merge request's diff starts from. In merged results pipelines, use `CI_MERGE_REQUEST_TARGET_BRANCH_SHA` instead.
- Extra flags (`--strings`, `--glossary path`) go after `3dl check` in both jobs.
