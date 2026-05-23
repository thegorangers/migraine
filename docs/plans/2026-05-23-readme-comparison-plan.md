# README rewrite + comparison doc — implementation plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Ship the rewritten `README.md` (~50 lines, awesome-style, deploy-time-tagging hook) and new `docs/comparison.md` (hybrid matrix + per-tool prose + "when not to use") in a single PR. Both per design at `docs/plans/2026-05-23-readme-comparison-design.md`.

**Architecture:** Editorial content. No code, no tests. Single feature branch, single PR. The validation step is human review — author reads end-to-end on GitHub PR diff before merge.

**Tech Stack:** Markdown only.

---

## Pre-flight

**Step 0.1: Read the approved design end-to-end.**
Open `docs/plans/2026-05-23-readme-comparison-design.md` and re-read it once. Every claim in the README and comparison doc must trace back to a decision in that file. If you find yourself adding something the design doesn't sanction, stop and check with the user.

**Step 0.2: Branch off latest master.**

```bash
cd /home/nik/go/src/github.com/thegorangers/migraine
git checkout master
git pull --ff-only
git checkout -b docs/readme-comparison
```

---

## Task 1: Write `docs/comparison.md`

Do this **first** so the README's "How it compares" link target exists when the README is reviewed.

**File:** `docs/comparison.md` (new).

**Step 1.1: Verify each competitor's current state.**
Don't guess. For each of the 6 competitors, spend 2 minutes confirming the matrix-relevant facts via `WebFetch` of the project homepage:

- Atlas — `https://atlasgo.io/`
- Flyway — `https://flywaydb.org/`
- Liquibase — `https://www.liquibase.org/`
- goose — `https://github.com/pressly/goose`
- sqitch — `https://sqitch.org/`
- golang-migrate — `https://github.com/golang-migrate/migrate`

Confirm:
- Driver scope (multi vs single)
- License (incl. paid tiers if any)
- Schema language (raw SQL, HCL, DSL)
- Whether they have a K8s operator or auto schema-diff

If anything differs from the design's stated facts, flag it in chat before writing — do not silently override the design.

**Step 1.2: Write the intro paragraph.**
One paragraph, ≤ 4 sentences. Sets the honesty contract: opinionated tool, here's what it loses on, when to pick something else. Do **not** start with marketing. Start with the bias disclosure.

**Step 1.3: Write the at-a-glance matrix.**
Markdown table, 12 rows × 7 columns. Column order per design: `migraine, Atlas, Flyway, Liquibase, goose, sqitch, golang-migrate`.

Critical accuracy items:
- Row 1 (Driver scope): migraine cell is `⚠️ PG today (multi-driver architecture)`, **not** `PG only`. The design calls this out explicitly.
- Row 11 (Maturity): use age in years where the project is mature; use `beta` / `early` for migraine and any tool < 2y old.
- Row 12 (Language): use the actual implementation language, not what people write *in* (so Flyway/Liquibase = Java even though users write SQL).
- Cells use `✅` / `⚠️` / `❌` plus 1-3 word note where binary is misleading. Don't use ✅ where there's a meaningful asterisk.

**Step 1.4: Write the six "when to pick X instead" sections.**
One H2 per competitor, in the same column order as the matrix. Each section uses the same shape:

1. 2-sentence summary of the competitor.
2. Bullet list of strengths over migraine (3-5 bullets).
3. One-sentence honest counterpoint — what migraine still does better, even in this comparison.

Per the design, the per-tool wins are:
- Atlas: HCL state-based modeling, schema-diff auto-generation, multi-driver (PG/MySQL/SQLite/MSSQL/MariaDB).
- Flyway: 13+ years in production, broad JDBC driver ecosystem, enterprise support/certification, mature baseline/repair workflow.
- Liquibase: changeset-first rollback model with declarative `<rollback>` per change, format choice (XML/JSON/YAML/SQL), Spring/Quarkus ecosystem.
- goose: smaller scope, embeddable as Go library, no opinion on workflow, no changelog file to maintain.
- sqitch: VCS-native DAG dependency tracking (no timestamp ordering), planned/deployed/verified state model, mature "no surprises" semantics.
- golang-migrate: minimal single-purpose, broad driver support (PG/MySQL/SQLite/Mongo/Spanner/etc.), trivially embeddable.

Write these as if you're a tech lead recommending a tool to a colleague — direct, no hedging.

**Step 1.5: Write "When NOT to use migraine".**
Bullet list, ≤ 7 bullets. The first bullet **must** be the PG-only / multi-driver-architecture clarification from the design — accurate, not apologetic. Other bullets follow the design.

**Step 1.6: Write the footer.**
- Cross-link: "← back to [README](../README.md) · [Quick Start](quick_start.md) · [User Guide](user_guide.md)"
- One sentence: "Feature matrix accurate as of `YYYY-MM`; PRs welcome to correct stale entries." Fill in the actual `YYYY-MM`.

**Step 1.7: Read it end-to-end as if you've never seen migraine.**
Self-review. Flag anything that reads as marketing copy and rewrite. The doc fails its purpose if a reader can't trust it.

**Step 1.8: Commit.**

```bash
git add docs/comparison.md
git commit -m "docs: add honest comparison vs Atlas/Flyway/Liquibase/goose/sqitch/golang-migrate

Hybrid format per docs/plans/2026-05-23-readme-comparison-design.md:
at-a-glance feature matrix, per-tool 'when to pick X instead' sections,
explicit 'when NOT to use migraine' list. Linked from README in the
follow-up commit."
```

---

## Task 2: Rewrite `README.md`

**File:** `README.md` (rewrite; current file is 82 lines, target ~50).

**Step 2.1: Read the current README.**
Open `README.md`. Note what survives the rewrite (logo line, install one-liners, the quickstart we just fixed in PR #50) and what doesn't (Star History, the 6-bullet "Why Migraine?" block, the inline install duplicate inside Quick Start).

**Step 2.2: Write the new README in this order.**

1. `# Migraine` + the logo `<img>` line (unchanged).
2. Hook paragraph, exactly:
   > PostgreSQL migrations that work like kubectl deployments: tag every migration with your release version, roll back by redeploying a previous version.
3. Two badges only: GoDoc and GoReportCard. Drop SLSA/build/license badges — they add noise pre-v1.0.
4. `## Install` — 3 one-liners:
   - `curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh`
   - `brew install thegorangers/tap/migraine`
   - `docker pull ghcr.io/thegorangers/migraine:latest`

   Then one sentence: "See [Installation Guide](docs/installation.md) for Debian/RPM, Windows, build-from-source."
5. `## 30-second demo` — the corrected quickstart from PR #50 verbatim (init → create → edit → apply v1.0.0 → create #2 → apply v1.1.0 → rollback `apply v1.0.0`). Include `-y` in every `apply` so it's copy-pasteable. Drop the install block inside (it's already above).
6. `## Why migraine` — exactly 3 one-line bullets:
   - **Deploy-time tagging** — rollback = redeploy old tag.
   - **SQL linting** — 15+ rules, DDL-only enforcement.
   - **Declarative reconcile** — files → changelog → DB sync, like `kubectl apply`.
7. `## How it compares` — one sentence + link:
   > [Honest comparison](docs/comparison.md) vs Atlas, Flyway, Liquibase, goose, sqitch, and golang-migrate — including where migraine is worse.
8. `## Kubernetes operator` — one sentence + link to migraine-operator repo. Keep current wording if it's already tight.
9. `## Documentation` — 4 bullets: Quick Start, User Guide, Installation, Security.
10. Footer: License (Apache 2.0).

**Step 2.3: Verify line count.**

```bash
wc -l README.md
```
Expected: 45–60 lines. If > 60, something needs to go. If < 40, a section was probably cut by mistake — re-check against the design.

**Step 2.4: Render check.**
Open the file in your editor's Markdown preview (or `glow README.md` if available). The fold-of-the-fold (first 25 lines) must contain: title, hook, badges, Install heading, the curl install command. If badges push the install below the fold, drop them.

**Step 2.5: Click every link mentally.**
Confirm each link target exists:
- `static/images/migraine-logo.webp` — was already there in the old README; verify still present.
- `docs/installation.md`, `docs/quick_start.md`, `docs/user_guide.md`, `SECURITY.md`, `docs/comparison.md`.
- `https://github.com/thegorangers/migraine-operator`.

If any of these 404s, fix or drop the link before committing.

**Step 2.6: Commit.**

```bash
git add README.md
git commit -m "docs: rewrite README — awesome-style minimal, deploy-tagging hook

~50 lines per docs/plans/2026-05-23-readme-comparison-design.md. Drops
Star History widget and the 6-bullet 'Why Migraine?' block; promotes
the corrected quickstart from PR #50 to the fold; adds 'How it
compares' teaser linking to docs/comparison.md."
```

---

## Task 3: Open PR, self-review, request user review

**Step 3.1: Push and open PR.**

```bash
git push -u origin docs/readme-comparison
gh pr create --title "docs: rewrite README + add comparison doc" --body "$(cat <<'EOF'
## Summary

Implements OSS v1.0 Tasks 1 + 7 per
[design doc](docs/plans/2026-05-23-readme-comparison-design.md)
merged in PR #51.

- **README rewrite** — awesome-style minimal (~50 lines), deploy-time-tagging hook, drops Star History and 6-bullet "Why Migraine?" block. The fold now reads: title → hook → install → 30s demo.
- **`docs/comparison.md`** — hybrid matrix + per-tool "when to pick X instead" + "when NOT to use migraine". 7-column feature matrix (migraine + Atlas, Flyway, Liquibase, goose, sqitch, golang-migrate).

## Review checklist

- [ ] Does the hook land in one read? (No re-reading needed to understand it.)
- [ ] Does the "When NOT to use migraine" list cover real weaknesses, not strawmen?
- [ ] Does the per-tool prose read as a tech lead recommending honestly, or as marketing?
- [ ] Driver-scope row says "PG today (multi-driver architecture)" — accurate, not overpromising.
- [ ] All README links resolve.

## Out of scope

- mkdocs site (deferred per roadmap).
- External-reviewer pass on the comparison doc (pre-v1.0-launch gate, not this PR).
EOF
)"
```

**Step 3.2: Open the GitHub PR in a browser and read both files top to bottom.**
Pretend you've never seen migraine. Flag anything that reads as overclaiming or as marketing copy. Fix in a follow-up commit on the same branch.

**Step 3.3: Request user review.**
Tell the user the PR is open and which sections specifically you'd like eyes on (per-tool prose is the highest-risk area for tone drift).

---

## Done criteria

- Both files merged to master.
- README line count between 45 and 60.
- `docs/comparison.md` exists, has all 6 competitor sections, and includes the "when NOT to use migraine" list with the PG-today/multi-driver-architecture clarification as the first bullet.
- No broken links in either file.

---

## Out of scope (do not do in this PR)

- mkdocs site setup.
- External-reviewer pass on the comparison doc (that's a separate pre-v1.0 launch gate).
- Animated demo (asciinema/gif) — revisit only if the rewritten README still feels flat.
- Changes to `docs/user_guide.md`, `docs/quick_start.md`, `docs/installation.md` — they get linked but not edited.
- Image/logo updates.
