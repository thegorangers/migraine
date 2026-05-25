# Post-v1.0 roadmap bootstrap — implementation plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Bootstrap the tracking artifacts for the post-v1.0 roadmap per [design doc](2026-05-25-post-v1-roadmap-design.md): GitHub Labels + Milestones + seed Issues across `migraine`, `migraine-operator`, `migraine-postgresql-grammar`. Pure GitHub setup; no code changes.

**Architecture:** `gh` CLI invocations from a single shell session. Three repos receive the same label set (track + priority), per-repo milestones for the next ~12 months of work, and seed issues sourced verbatim from the design doc's bulleted items. Each issue lands in exactly one milestone and gets one or two `track:*` labels + one `priority:*` label.

**Idempotency:** labels (`--force` overwrite) and milestones (skip-if-exists) are replay-safe. Issue creation is **first-run only** — re-running this plan will duplicate every issue. To re-run after a partial failure, manually close duplicates first or extend `mk_issue` with the title-search guard noted at end of Task 3.

**Tech Stack:** `gh` CLI, GitHub REST API (via `gh api`).

---

## Pre-flight

**Step 0.1: Verify `gh` is authenticated against the right account.**

```bash
gh auth status
```
Expected: signed in as the org/user that has write to `thegorangers/{migraine,migraine-operator,migraine-postgresql-grammar}`.

**Step 0.2: Re-read the design doc once.**

`docs/plans/2026-05-25-post-v1-roadmap-design.md` on master. Every issue title + body must trace back to a bullet in that doc; if you find yourself inventing new scope, stop and amend the design first.

**Step 0.3: Define the repo list as a shell variable for the whole session.**

```bash
REPOS=(thegorangers/migraine thegorangers/migraine-operator thegorangers/migraine-postgresql-grammar)
```
Used by every subsequent step.

**Step 0.4: Verify write access to all three repos.**

```bash
for repo in "${REPOS[@]}"; do
  gh api "repos/${repo}" --jq '.permissions.push' | grep -q true \
    || { echo "no write to $repo — abort"; exit 1; }
done
echo "✓ write confirmed on all repos"
```
Catches the most common first-run failure (wrong account, missing scope, repo renamed).

---

## Task 1: Create shared labels in all three repos

Labels are per-repo in GitHub. We create the same set in each.

**Label set:**

| Name | Color | Description |
|---|---|---|
| `track:fuud-prod` | `1d76db` (blue) | FUUD production-readiness work |
| `track:oss-adoption` | `0e8a16` (green) | External-user OSS adoption work |
| `priority:high` | `b60205` (red) | Blocks a milestone gate |
| `priority:medium` | `fbca04` (yellow) | Important, not gating |
| `priority:low` | `c5def5` (light blue) | Nice-to-have |
| `type:design` | `5319e7` (purple) | Design / RFC issue, not implementation |
| `type:tech-debt` | `d4c5f9` (light purple) | Discovered debt from prior work |

### Step 1.1: Create labels in each repo

```bash
for repo in "${REPOS[@]}"; do
  echo "=== $repo ==="
  gh label create -R "$repo" "track:fuud-prod"    --color "1d76db" --description "FUUD production-readiness work"        --force
  gh label create -R "$repo" "track:oss-adoption" --color "0e8a16" --description "External-user OSS adoption work"      --force
  gh label create -R "$repo" "priority:high"      --color "b60205" --description "Blocks a milestone gate"               --force
  gh label create -R "$repo" "priority:medium"    --color "fbca04" --description "Important, not gating"                 --force
  gh label create -R "$repo" "priority:low"       --color "c5def5" --description "Nice-to-have"                          --force
  gh label create -R "$repo" "type:design"        --color "5319e7" --description "Design / RFC issue, not implementation" --force
  gh label create -R "$repo" "type:tech-debt"     --color "d4c5f9" --description "Discovered debt from prior work"        --force
done
```

`--force` makes the command idempotent (overwrites color/description if label already exists).

### Step 1.2: Verify

```bash
for repo in "${REPOS[@]}"; do
  echo "=== $repo ==="
  gh label list -R "$repo" | grep -E "^(track|priority|type):"
done
```

Expected: 7 lines per repo.

---

## Task 2: Create milestones per repo

`gh milestone` does not exist as a top-level command; use `gh api` against `/repos/<owner>/<repo>/milestones`.

### Step 2.1: Helper function (paste into the shell session)

```bash
mk_milestone() {
  local repo=$1 title=$2 desc=$3
  local out
  out=$(gh api -X POST "repos/${repo}/milestones" \
    -f title="$title" \
    -f state="open" \
    -f description="$desc" \
    --jq '{number, title}' 2>&1) \
    && { echo "$out"; return 0; }
  # Failed — distinguish "already exists" (idempotent re-run) from real failure
  if echo "$out" | grep -q "already_exists"; then
    echo "(exists) $title"
    return 0
  fi
  echo "FAIL creating milestone $repo $title: $out" >&2
  return 1
}
```

Distinguishes idempotent re-run ("already_exists" — ignored) from real failures (auth, repo-not-found, rate limit — propagated). A silent error swallow here would cause Task 4+ to fail with "unknown milestone" 30 times.

### Step 2.2: `thegorangers/migraine` milestones

```bash
mk_milestone thegorangers/migraine "v1.1" "Q1: OSS polish (CONTRIBUTING, license/NOTICE, issue templates, badges, mkdocs seed, lint rule expansion)"
mk_milestone thegorangers/migraine "v1.2" "Q2: tooling (migraine k8s helm-fix-apiversion, migraine doctor) + grammar audit follow-through"
mk_milestone thegorangers/migraine "v2.0" "Q3: multi-driver foundation + MySQL driver"
mk_milestone thegorangers/migraine "v2.1" "Q3-Q4: SQLite driver"
mk_milestone thegorangers/migraine "v2.2" "Q4: MSSQL driver"
mk_milestone thegorangers/migraine "v3.0-design" "Q4: auto schema-diff design (impl is a separate epic)"
```

### Step 2.3: `thegorangers/migraine-operator` milestones

```bash
mk_milestone thegorangers/migraine-operator "v1.4" "Q1: HA verification + chart bundles webhook configs/bootstrap Secret"
mk_milestone thegorangers/migraine-operator "v2.0" "Q2: CRD v1beta1 -> v1 promotion + conversion webhook chain"
mk_milestone thegorangers/migraine-operator "v2.1" "Q3-Q4 (optional): per-namespace shard mode + HPA support"
```

### Step 2.4: `thegorangers/migraine-postgresql-grammar` milestones

```bash
mk_milestone thegorangers/migraine-postgresql-grammar "v1.1" "Q1: audit top-10 false positives from FUUD usage + coverage docs"
```

### Step 2.5: Verify all milestones

```bash
for repo in "${REPOS[@]}"; do
  echo "=== $repo ==="
  gh api "repos/${repo}/milestones?state=open" --jq '.[] | "\(.number): \(.title)"'
done
```

Expected: 6 lines for migraine, 3 for operator, 1 for grammar.

---

## Task 3: Helper for seed issues

Manual `gh issue create` per issue is too noisy. Build a small helper.

### Step 3.1: Helper function

```bash
mk_issue() {
  local repo=$1 milestone=$2 track=$3 priority=$4 title=$5 body=$6
  local extra_labels=${7:-}
  local labels="${track},${priority}"
  if [ -n "$extra_labels" ]; then labels="${labels},${extra_labels}"; fi
  gh issue create -R "$repo" \
    --title "$title" \
    --body "$body" \
    --milestone "$milestone" \
    --label "$labels" \
    2>&1 | tail -1
}
```

Returns the issue URL on success.

### Step 3.2: Idempotency note

Re-running this plan creates duplicate issues. To re-run safely, first run:
```bash
# Optional: delete duplicates by title (manual review recommended)
gh issue list -R thegorangers/migraine --milestone v1.1 --json number,title | jq
```
Then close duplicates manually. The plan as written assumes a first-time run.

---

## Task 4: Seed issues — migraine v1.1

All issues source-quoted from design doc §"migraine v1.1".

### Step 4.1: CONTRIBUTING.md + governance

```bash
mk_issue thegorangers/migraine "v1.1" "track:oss-adoption" "priority:high" \
  "Add CONTRIBUTING.md + governance decision (DCO vs CLA)" \
  "Per [roadmap design](docs/plans/2026-05-25-post-v1-roadmap-design.md) §migraine v1.1.

Pick DCO (simpler, Linux-kernel-style sign-off) or CLA (heavier, enterprise-friendly).
Ship CONTRIBUTING.md with: dev setup, test-run instructions, branch/PR naming, commit message style (conventional commits), how to add a lint rule, how to add a driver (forward-ref to v2.0)."
```

### Step 4.2: Issue templates

```bash
mk_issue thegorangers/migraine "v1.1" "track:oss-adoption" "priority:high" \
  "Add GitHub issue templates (bug, feature, security)" \
  "Per design doc §migraine v1.1.

.github/ISSUE_TEMPLATE/{bug.yml, feature.yml, security.yml}. Security template should redirect to security@gorangers.dev (per SECURITY.md), not open a public issue."
```

### Step 4.3: License audit + NOTICE

```bash
mk_issue thegorangers/migraine "v1.1" "track:oss-adoption" "priority:medium" \
  "License audit + NOTICE file" \
  "Per design doc §migraine v1.1.

Enumerate upstream deps via 'go mod why' + 'go-licenses report ./...'. Confirm every transitive dep is Apache-2.0-compatible. Generate NOTICE listing required attributions (BSD, MIT, MPL, etc.)."
```

### Step 4.4: README badges

```bash
mk_issue thegorangers/migraine "v1.1" "track:oss-adoption" "priority:low" \
  "Add README badges: build, SLSA, license, coverage" \
  "Per design doc §migraine v1.1.

Codecov badge once threshold gate stabilizes. SLSA badge after Level 3 lands (separate cross-cutting item)."
```

### Step 4.5: mkdocs site

```bash
mk_issue thegorangers/migraine "v1.1" "track:oss-adoption" "priority:medium" \
  "mkdocs site (deferred from v1.0)" \
  "Per design doc §migraine v1.1.

Seed with quickstart + user_guide + comparison + operator/grammar cross-links. Decide hosting: GitHub Pages vs Cloudflare Pages vs Vercel.

Per existing memory [backstage_deferred / mkdocs deferral], this was explicitly out-of-scope for v1.0."
```

### Step 4.6: Lint rule expansion

```bash
mk_issue thegorangers/migraine "v1.1" "track:fuud-prod,track:oss-adoption" "priority:medium" \
  "Lint rule expansion (~10-15 PG-debt rules)" \
  "Per design doc §migraine v1.1.

Candidates from fuud experience:
- Missing CONCURRENTLY on CREATE INDEX over large tables
- FK without an index on the FK column
- Missing NOT NULL on FK columns where the parent row is required
- Missing index on columns used in UPDATE/DELETE WHERE
- ALTER TABLE ... SET NOT NULL without a default (table rewrite)
- DROP COLUMN without IF EXISTS

Open-ended; pick 10-15. Each rule = separate sub-PR." \
  "type:design"
```

(Note: this issue carries TWO track labels because lint rules help both fuud and OSS adopters; the helper concatenates them via comma.)

---

## Task 5: Seed issues — migraine v1.2

### Step 5.1: `migraine k8s helm-fix-apiversion`

```bash
mk_issue thegorangers/migraine "v1.2" "track:fuud-prod" "priority:high" \
  "CLI: \`migraine k8s helm-fix-apiversion\` for CRD-group rename" \
  "Per design doc §Cross-cutting Tooling/DX.

During the v1.3 CRD rename cutover we hand-wrote a Python script to rewrite the apiVersion baked into 'sh.helm.release.v1.<svc>.v<rev>' Secrets (base64+gzip+JSON manifest blob). First-class command needed for any future CRD rename. See [feedback_helm_storage_apiversion_cache](memory)." \
  "type:tech-debt"
```

### Step 5.2: `migraine doctor`

```bash
mk_issue thegorangers/migraine "v1.2" "track:fuud-prod,track:oss-adoption" "priority:medium" \
  "CLI: \`migraine doctor\` health-check" \
  "Per design doc §Cross-cutting Tooling/DX.

Health-checks: DB connectivity, changelog integrity (parses cleanly with KnownFields), h1 mismatch between disk and changelog, missing .up/.down files, common pitfalls (version: field, h1:TODO placeholders)."
```

### Step 5.3: Grammar audit follow-through

```bash
mk_issue thegorangers/migraine "v1.2" "track:fuud-prod" "priority:medium" \
  "Integrate grammar v1.1 audit results into linter" \
  "Per design doc §migraine v1.2.

Follow-up to [grammar v1.1 audit](https://github.com/thegorangers/migraine-postgresql-grammar/milestone/N). Update linter to consume grammar improvements; close false-positive issues that were blocked on grammar."
```

---

## Task 6: Seed issues — migraine v2.0 (multi-driver + MySQL)

### Step 6.1: Multi-driver abstraction cleanup

```bash
mk_issue thegorangers/migraine "v2.0" "track:oss-adoption" "priority:high" \
  "Multi-driver abstraction cleanup" \
  "Per design doc §migraine v2.0.

Extract PG-specifics into drv-postgres package; common runtime stays in core. Define driver interface: connect, exec-with-tx, h1-compatible SQL dialect normalization, revisions-table schema. Document via 'Adding a driver' guide (see Step 6.4)."
```

### Step 6.2: MySQL driver

```bash
mk_issue thegorangers/migraine "v2.0" "track:oss-adoption" "priority:high" \
  "MySQL driver (drv-mysql)" \
  "Per design doc §migraine v2.0.

Mirror PG implementation. Use go-sql-driver/mysql. Integration tests via testcontainers mysql:8. Note dialect divergences from PG (no DDL transactions, etc.) and document in the driver guide."
```

### Step 6.3: Lint rule classification (PG-only vs universal)

```bash
mk_issue thegorangers/migraine "v2.0" "track:oss-adoption" "priority:medium" \
  "Classify lint rules: PG-only vs universal" \
  "Per design doc §migraine v2.0.

Tag each existing rule. MySQL gets universal-only initially; per-driver rule sets evolve later. Add rule.applies_to([]string) helper for filtering."
```

### Step 6.4: 'Adding a driver' docs guide

```bash
mk_issue thegorangers/migraine "v2.0" "track:oss-adoption" "priority:medium" \
  "Docs: 'Adding a driver' contributor guide" \
  "Per design doc §migraine v2.0.

Step-by-step for community contributors: implement the driver interface, plug into the registry, ship integration tests, claim a row in comparison.md driver-scope cell."
```

### Step 6.5: Test matrix PG + MySQL

```bash
mk_issue thegorangers/migraine "v2.0" "track:oss-adoption" "priority:high" \
  "CI test matrix: PG + MySQL integration tests" \
  "Per design doc §migraine v2.0.

Extend integration tests to run against both. Use testcontainers matrix. Same lint+apply test suite, swap driver. Gate v2.0 release on both green."
```

---

## Task 7: Seed issues — migraine v2.1, v2.2, v3.0-design

### Step 7.1: SQLite driver

```bash
mk_issue thegorangers/migraine "v2.1" "track:oss-adoption" "priority:medium" \
  "SQLite driver (drv-sqlite)" \
  "Per design doc §migraine v2.1.

Lighter than MySQL, embeddable. Use modernc.org/sqlite (CGO-free) for cross-compile friendliness."
```

### Step 7.2: Embeddable-as-library docs

```bash
mk_issue thegorangers/migraine "v2.1" "track:oss-adoption" "priority:low" \
  "Embeddable-as-library docs (goose-replacement scenario)" \
  "Per design doc §migraine v2.1.

Public Go API examples: import migraine/core, call Apply(ctx, dsn, dir). Documented stability surface separate from CLI."
```

### Step 7.3: MSSQL driver

```bash
mk_issue thegorangers/migraine "v2.2" "track:oss-adoption" "priority:medium" \
  "MSSQL driver (drv-mssql)" \
  "Per design doc §migraine v2.2.

Enterprise audience. microsoft/go-mssqldb. Test matrix extends to all four drivers."
```

### Step 7.4: v3.0 schema-diff design

```bash
mk_issue thegorangers/migraine "v3.0-design" "track:oss-adoption" "priority:medium" \
  "RFC: auto schema-diff (desired -> migration)" \
  "Per design doc §migraine v3.0 design.

Brainstorm in a design doc; not implementation. Cover: input format (raw SQL vs HCL vs DSL), diff algorithm, conflict handling, what migraine handles vs falls back to manual. Reverse-engineer existing DB -> initial schema.

Atlas-killer feature; separate 3-6 month epic after v2.x ships. Tracked as design-only milestone." \
  "type:design"
```

---

## Task 8: Seed issues — migraine-operator v1.4

### Step 8.1: Verify HA via cert-controller leader election

```bash
mk_issue thegorangers/migraine-operator "v1.4" "track:fuud-prod" "priority:high" \
  "Verify HA via cert-controller leader election" \
  "Per design doc §migraine-operator v1.4.

Multi-replica Deployment with RequireLeaderElection=true. Integration tests with N=3 replicas. Confirm only the leader runs reconciles + cert rotation. Document the failover behavior on leader crash."
```

### Step 8.2: Webhook configs + bootstrap Secret in chart

```bash
mk_issue thegorangers/migraine-operator "v1.4" "track:fuud-prod" "priority:high" \
  "Chart bundles webhook configs + bootstrap Secret automatically" \
  "Per design doc §migraine-operator v1.4.

Close the cutover-pain permanently: every fresh install gets the validating+mutating webhook configs and the webhook-server-cert Secret pre-created. We hand-applied these during v1.3 cutover; should be one helm install." \
  "type:tech-debt"
```

### Step 8.3: README 'Production deployment' section

```bash
mk_issue thegorangers/migraine-operator "v1.4" "track:oss-adoption" "priority:medium" \
  "README: 'Production deployment' section with multi-replica example" \
  "Per design doc §migraine-operator v1.4.

Show: 3-replica Deployment, leader-election PDB, ServiceMonitor for Prometheus, recommended resources. Cross-link to migraine CLI 'Production hardening' (separate v1.1 doc)."
```

### Step 8.4: fuud/infra scale-up MR

```bash
mk_issue thegorangers/migraine-operator "v1.4" "track:fuud-prod" "priority:high" \
  "fuud/infra: scale operator from 1 -> 3 replicas in dev" \
  "Per design doc §migraine-operator v1.4.

Prove the multi-replica pattern in dev cluster before recommending it. Companion MR in fuud/infra repo. Not blocking the operator release itself."
```

---

## Task 9: Seed issues — migraine-operator v2.0 (CRD v1 promotion)

### Step 9.1: CRD v1beta1 -> v1

```bash
mk_issue thegorangers/migraine-operator "v2.0" "track:fuud-prod,track:oss-adoption" "priority:high" \
  "Promote CRD v1beta1 -> v1 (final API contract)" \
  "Per design doc §migraine-operator v2.0.

Drops the 'breaking changes allowed under Kubernetes beta convention' language from README + comparison.md. v1 = stability commitment, deprecation policy applies thereafter."
```

### Step 9.2: Conversion webhook 3-version chain

```bash
mk_issue thegorangers/migraine-operator "v2.0" "track:fuud-prod" "priority:high" \
  "Conversion webhook: v1alpha1 + v1beta1 -> v1 (Hub)" \
  "Per design doc §migraine-operator v2.0.

Existing Hub-and-spoke pattern extends naturally. v1 becomes the Hub; v1alpha1 and v1beta1 spokes convert through it. Round-trip tests for both spokes."
```

### Step 9.3: Deprecation timeline doc

```bash
mk_issue thegorangers/migraine-operator "v2.0" "track:oss-adoption" "priority:medium" \
  "Doc: v1alpha1/v1beta1 deprecation timeline" \
  "Per design doc §migraine-operator v2.0.

Plain-English upgrade guide: which version is storage when, when each spoke becomes 'served-only', when each spoke is removed. Mirror Kubernetes own conventions."
```

### Step 9.4: fuud cutover to CRD v1

```bash
mk_issue thegorangers/migraine-operator "v2.0" "track:fuud-prod" "priority:high" \
  "fuud cutover to CRD v1" \
  "Per design doc §migraine-operator v2.0.

Re-use the runbook from 2026-05-24 (CRD-group-rename plan). Steps are the same minus the group rename. Should be smoother since we know all the gotchas (Helm storage rewrite, webhook config naming, bootstrap Secret)."
```

---

## Task 10: Seed issues — migraine-operator v2.1 (optional)

### Step 10.1: Per-namespace shard mode

```bash
mk_issue thegorangers/migraine-operator "v2.1" "track:fuud-prod" "priority:low" \
  "Per-namespace shard mode" \
  "Per design doc §migraine-operator v2.1.

Optional. Trigger condition: fuud grows past ~50 services where cluster-wide watch starts having latency. Until then, single-Deployment cluster-wide is the recommended pattern. Re-evaluate at end of Q3." \
  "type:design"
```

### Step 10.2: HPA support

```bash
mk_issue thegorangers/migraine-operator "v2.1" "track:fuud-prod" "priority:low" \
  "HPA support for the operator deployment" \
  "Per design doc §migraine-operator v2.1.

Tightly coupled to shard mode above; without sharding, leader election makes HPA mostly cosmetic. Open as paired option."
```

---

## Task 11: Seed issues — migraine-postgresql-grammar v1.1

### Step 11.1: Audit top-10 false positives

```bash
mk_issue thegorangers/migraine-postgresql-grammar "v1.1" "track:fuud-prod,track:oss-adoption" "priority:high" \
  "Audit top-10 false positives from FUUD usage" \
  "Per design doc §grammar v1.1.

Source list from existing fuud service migrations that triggered false-positive lint warnings. Close them in the grammar. Track each false positive as a sub-issue or PR-with-fixture."
```

### Step 11.2: Coverage docs

```bash
mk_issue thegorangers/migraine-postgresql-grammar "v1.1" "track:oss-adoption" "priority:medium" \
  "Docs: which PG syntax is covered, which is not" \
  "Per design doc §grammar v1.1.

User-facing list. Today the gap is implicit; users hit it via false positives. Make it explicit so users know in advance which constructs are linter-blind."
```

---

## Task 12: Cross-cutting items (no milestone — tracked as Issues only)

These don't fit into a release milestone — they're tooling/policy/long-term. Create them with no milestone, label `type:design` or `type:tech-debt` as appropriate.

### Step 12.1: cosign multi-arch SBOM verify re-enable

```bash
gh issue create -R thegorangers/migraine \
  --title "Re-enable cosign verify-attestation in release-verify (waiting on upstream)" \
  --body "Per design doc §Cross-cutting Security. See [feedback_cosign_multiarch_hang](memory). Track upstream sigstore/cosign for OCI-index hang fix; re-enable verify-attestation in .github/workflows/release-verify.yml once landed." \
  --label "track:oss-adoption,priority:low,type:tech-debt"
```

### Step 12.2: SLSA Level 3

```bash
gh issue create -R thegorangers/migraine \
  --title "SLSA Level 3 provenance attestation" \
  --body "Per design doc §Cross-cutting Security. Add slsa-framework/slsa-github-generator workflow. Pre-prod backlog; no deadline." \
  --label "track:oss-adoption,priority:low"
```

### Step 12.3: Release cadence policy

```bash
gh issue create -R thegorangers/migraine \
  --title "Release cadence policy (monthly minor / quarterly major)" \
  --body "Per design doc §Cross-cutting Process. Document expected cadence so contributors know when their PR will ship. Likely: monthly minor, quarterly major, security as-needed." \
  --label "track:oss-adoption,priority:medium,type:design"
```

### Step 12.4: Deprecation policy

```bash
gh issue create -R thegorangers/migraine \
  --title "Deprecation policy (minimum N versions warning)" \
  --body "Per design doc §Cross-cutting Process. Pin a policy: how many minor versions a deprecated feature must remain (suggest 2 minors), how warnings surface (CLI stderr + docs)." \
  --label "track:oss-adoption,priority:medium,type:design"
```

### Step 12.5: Backwards-compat test matrix

```bash
gh issue create -R thegorangers/migraine \
  --title "Backwards-compat test matrix (old CLI x new changelog format and vice versa)" \
  --body "Per design doc §Cross-cutting Process. CI matrix: previous-major + current. Catches accidental breaks before they ship." \
  --label "track:oss-adoption,priority:medium"
```

---

## Task 13: Final verification

### Step 13.1: List all milestones with issue counts

```bash
for repo in "${REPOS[@]}"; do
  echo "=== $repo ==="
  gh api "repos/${repo}/milestones?state=open" --jq '.[] | "\(.number): \(.title) (\(.open_issues) open)"'
done
```

Expected counts:
- migraine v1.1: 6 issues
- migraine v1.2: 3 issues
- migraine v2.0: 5 issues
- migraine v2.1: 2 issues
- migraine v2.2: 1 issue
- migraine v3.0-design: 1 issue
- operator v1.4: 4 issues
- operator v2.0: 4 issues
- operator v2.1: 2 issues
- grammar v1.1: 2 issues

Plus 5 milestone-less cross-cutting issues in `migraine`.

### Step 13.2: Spot-check labels

```bash
gh issue list -R thegorangers/migraine --label "track:fuud-prod" --json title --jq '.[] | .title' | wc -l
gh issue list -R thegorangers/migraine --label "track:oss-adoption" --json title --jq '.[] | .title' | wc -l
```

Both counts should be non-zero. Many issues carry both labels.

### Step 13.3: Open the milestone list in browser for sanity check

```bash
for repo in "${REPOS[@]}"; do
  echo "https://github.com/${repo}/milestones"
done
```

Eyeball each — milestone titles + descriptions read right, issue counts match expectations.

---

## Done criteria

- 7 labels exist in each of 3 repos
- 10 open milestones across 3 repos (6 + 3 + 1) — design milestone counts as open
- 30 seed issues created across the milestones + 5 cross-cutting unmilestoned issues = 35 total
- Each issue carries exactly one `track:*` label (or two, for cross-track items) and exactly one `priority:*` label
- `https://github.com/thegorangers/migraine/milestones` shows the v1.1...v3.0-design list visually

---

## Out of scope

- Closing/triaging old issues that pre-date this roadmap (separate cleanup task)
- Creating Project (v2) boards — explicitly rejected during brainstorm
- Writing the actual code/docs for any of the seed issues
- Setting up release automation per milestone — that's the per-milestone planning later
