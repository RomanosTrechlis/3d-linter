# Graph Report - .  (2026-11-15)

## Corpus Check
- 19 files · ~14,521 words
- Verdict: corpus is large enough that graph structure adds value.

## Summary
- 253 nodes · 464 edges · 28 communities (16 shown, 12 thin omitted)
- Extraction: 87% EXTRACTED · 13% INFERRED · 0% AMBIGUOUS · INFERRED: 60 edges (avg confidence: 0.83)
- Token cost: 109,992 input · 0 output

## Community Hubs (Navigation)
- CLI Docs and Concepts
- Vocab Rule Pack
- Scanner Internals
- Package Architecture
- CLI End-to-End Tests
- Git Diff Mapping
- Report Renderers
- Engine Tests
- Report Tests
- Golden Test Fixtures
- Init Scaffolding
- Open Items and Overview
- Logo Mark Design
- Repo Layout and Website
- Speed Requirement
- Advisor Term
- Avoid List Term
- Finding Term
- Gate Term
- Glossary Term
- Rule Pack Term
- Suppression Term
- Term Concept
- CLI Module Path
- Dev Workflow

## God Nodes (most connected - your core abstractions)
1. `run()` - 13 edges
2. `3D-Linter marketing website (index.html)` - 12 edges
3. `New()` - 11 edges
4. `Result` - 9 edges
5. `scanFile()` - 9 edges
6. `Pack` - 8 edges
7. `tokenize()` - 8 edges
8. `STATUS.md (project status dashboard)` - 8 edges
9. `The one architectural law: gate deterministic, AI advisory` - 8 edges
10. `3D-Linter composite GitHub Action (action.yml)` - 8 edges

## Surprising Connections (you probably didn't know these)
- `The one architectural law (README)` --semantically_similar_to--> `The one architectural law: gate deterministic, AI advisory`  [INFERRED] [semantically similar]
  README.md → docs/SPEC.md
- `Why this exists: the streak bug (website story)` --semantically_similar_to--> `The streak bug (motivating incident)`  [INFERRED] [semantically similar]
  website/index.html → docs/SPEC.md
- `The law section (Gate free vs Advisor paid table)` --semantically_similar_to--> `The one architectural law: gate deterministic, AI advisory`  [INFERRED] [semantically similar]
  website/index.html → docs/SPEC.md
- `Built to survive week one (precision section)` --semantically_similar_to--> `N2 Precision over recall`  [INFERRED] [semantically similar]
  website/index.html → docs/SPEC.md
- `Get started section (install, init, check, Action snippet, surfaces)` --semantically_similar_to--> `N5 No ceremony (3dl init, gated in 15 minutes)`  [INFERRED] [semantically similar]
  website/index.html → docs/SPEC.md

## Import Cycles
- None detected.

## Hyperedges (group relationships)
- **Repo dogfoods its own gate in CI** — github_workflows_ci_dogfood_job, github_action_action, cli_readme_3dl_check, cli_readme_glossary_file [INFERRED 0.85]
- **Determinism guarantee (N1) enforced across golden test, toolchain pinning, and OS matrix** — docs_spec_n1_determinism, cli_readme_golden_test, github_action_action_pinned_go_toolchain, github_workflows_ci_os_matrix_cost_guard [INFERRED 0.85]
- **Engine pipeline: scan, rule pack, diff mapping, report** — cli_readme_package_engine, cli_readme_package_scan, cli_readme_package_rules_vocab, cli_readme_package_diff, cli_readme_package_report [EXTRACTED 1.00]
- **Golden test fixture -> output flow** — cli_cmd_3dl_testdata_fixture_glossary, cli_cmd_3dl_testdata_fixture_sub_glossary, cli_cmd_3dl_testdata_fixture_notes, cli_cmd_3dl_testdata_fixture_skipme_skip, cli_cmd_3dl_testdata_golden [INFERRED 0.85]

## Communities (28 total, 12 thin omitted)

### Community 0 - "CLI Docs and Concepts"
Cohesion: 0.06
Nodes (57): 3dl CLI README, 3dl check command, 3dl CLI (single static Go binary), 3dl init command, Canonical use-term exemption (words inside a use term never flagged), Exit codes (0 clean, 1 Findings, 2 error), .glossary.yml (nearest-ancestor discovery), Golden determinism test (cmd/3dl/golden_test.go) (+49 more)

### Community 1 - "Vocab Rule Pack"
Cohesion: 0.16
Nodes (23): anyMatch(), Discover(), Finding, Load(), New(), plurals(), relTo(), sibilant() (+15 more)

### Community 2 - "Scanner Internals"
Cohesion: 0.18
Nodes (25): allowFor(), cleanReason(), IsGlossary(), isWordByte(), Key(), maskStrings(), scanFile(), SkipDir() (+17 more)

### Community 3 - "Package Architecture"
Cohesion: 0.12
Nodes (24): 3dl audit command, engine.Pack interface, pkg/diff (git base-ref diff mapping), pkg/engine (Rule Pack registry and run orchestration), pkg/report (text/json/SARIF/github renderers), pkg/rules/vocab (Rule Pack #1), pkg/scan (shared token/file extraction), Avoid words written in singular, never singularized (+16 more)

### Community 4 - "CLI End-to-End Tests"
Cohesion: 0.19
Nodes (20): runOpts, gitIn(), Command, T, put(), runCmd(), TestDiffOnlyEndToEnd(), TestExitSemantics() (+12 more)

### Community 5 - "Git Diff Mapping"
Cohesion: 0.19
Nodes (15): Changed(), git(), newFilePath(), parseUnified(), T, TestChangedBadBase(), TestChangedWithRealGit(), TestParseUnified() (+7 more)

### Community 6 - "Report Renderers"
Cohesion: 0.27
Nodes (17): github(), jsonOut(), Render(), sarif(), summary(), text(), Result, sarifDriver (+9 more)

### Community 7 - "Engine Tests"
Cohesion: 0.33
Nodes (9): at(), Finding, T, TestMessage(), TestRunDiffOnlyFiltersFindingsAndSuppressed(), TestRunEmptyDiffGatesNothing(), TestRunSortsDeterministically(), where() (+1 more)

### Community 8 - "Report Tests"
Cohesion: 0.54
Nodes (7): Result, T, render(), TestGithubEscaping(), TestJSONEmptyResultUsesArraysNotNull(), TestSarifShapeAndSuppressions(), TestTextAndUnknownFormat()

### Community 9 - "Golden Test Fixtures"
Cohesion: 0.50
Nodes (5): fixture root .glossary.yml (test data), notes.md (test fixture), skip.md (excluded test fixture), fixture sub/.glossary.yml (test data), golden.txt (expected CLI output)

### Community 10 - "Init Scaffolding"
Cohesion: 0.67
Nodes (3): Command, initCmd(), writeIfAbsent()

### Community 11 - "Open Items and Overview"
Cohesion: 0.50
Nodes (4): Open items (name, glossary format, SARIF vs check-run), Marketplace publishing note (root action.yml shim blocked on name), 3D-Linter's own .glossary.yml, 3D-Linter (project overview)

### Community 12 - "Logo Mark Design"
Cohesion: 0.67
Nodes (4): Struck-Out Avoided Term, Canonical Term Bar, 3D-Linter Logo Mark, Speech Bubble Shape (Language)

## Ambiguous Edges - Review These
- `N4 Zero ops (no server, telemetry, accounts, network)` → `Umami self-hosted cookieless analytics`  [AMBIGUOUS]
  website/index.html · relation: conceptually_related_to

## Knowledge Gaps
- **26 isolated node(s):** `github.com/RomanosTrechlis/3d-linter/cli`, `3D-Linter's own .glossary.yml`, `Glossary (Term)`, `Term (Term)`, `Avoid list (Term)` (+21 more)
  These have ≤1 connection - possible missing edges or undocumented components.
- **12 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **What is the exact relationship between `N4 Zero ops (no server, telemetry, accounts, network)` and `Umami self-hosted cookieless analytics`?**
  _Edge tagged AMBIGUOUS (relation: conceptually_related_to) - confidence is low._
- **Why does `run()` connect `CLI End-to-End Tests` to `Vocab Rule Pack`, `Scanner Internals`, `Git Diff Mapping`?**
  _High betweenness centrality (0.118) - this node is a cross-community bridge._
- **Why does `Model` connect `Scanner Internals` to `Vocab Rule Pack`, `Git Diff Mapping`, `Engine Tests`?**
  _High betweenness centrality (0.102) - this node is a cross-community bridge._
- **Why does `Run()` connect `Git Diff Mapping` to `Scanner Internals`, `Report Renderers`?**
  _High betweenness centrality (0.083) - this node is a cross-community bridge._
- **Are the 8 inferred relationships involving `run()` (e.g. with `TestDiffOnlyEndToEnd()` and `TestInitScaffoldsLoadableGlossary()`) actually correct?**
  _`run()` has 8 INFERRED edges - model-reasoned connections that need verification._
- **Are the 7 inferred relationships involving `New()` (e.g. with `run()` and `Key()`) actually correct?**
  _`New()` has 7 INFERRED edges - model-reasoned connections that need verification._
- **Are the 2 inferred relationships involving `scanFile()` (e.g. with `TestStringsOptIn()` and `TestSuppressions()`) actually correct?**
  _`scanFile()` has 2 INFERRED edges - model-reasoned connections that need verification._