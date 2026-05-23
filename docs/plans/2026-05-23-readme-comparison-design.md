# README rewrite + comparison doc — design

**Status:** approved by user 2026-05-23. Implementation lives in a follow-up
PR; this doc captures the chosen direction so reviewers know what was
agreed and why.

## Context

OSS v1.0 roadmap Tasks 1 (README rewrite) and 7 (comparison doc) — see
`docs/plans/2026-05-17-oss-v1.0-roadmap-design.md` §"Week 1 — v0.5 polish"
and §"Pre-v1.0 launch checklist".

Current README (post-PR #50) has a functional quickstart but:

- The hook mixes three features into two sentences ("deploy-time tagging,
  SQL linting, declarative state management… inspired by `kubectl apply`")
  — none of them lands.
- Star History widget and the "Why Migraine?" bullet block compete for
  the fold without adding signal.
- No comparison teaser at all. Roadmap requires honest positioning vs
  Atlas/Flyway/Liquibase/goose/sqitch (and we add `golang-migrate` as the
  closest Go competitor).

No `docs/comparison.md` exists.

## Audience

Three reader profiles, all served from the same README:

1. Backend dev coming from `goose` / `golang-migrate` looking for more
   power (deploy-tagging, declarative reconciler).
2. Platform/SRE adopting GitOps who needs an operator that ships
   migrations atomically with releases.
3. Tech lead evaluating tools for a team; needs honest trade-offs,
   security posture, OSS license.

Decision: **broad audience**. Pitch must work for all three.

## Pitch hook

**Chosen:** deploy-time tagging.

> PostgreSQL migrations that work like kubectl deployments: tag every
> migration with your release version, roll back by redeploying a
> previous version.

Why this hook over the alternatives:

- It's the genuinely unique feature. `goose`, `golang-migrate`, Flyway,
  Liquibase, sqitch all order migrations by timestamp/sequence; none of
  them let you say "ship me back to v1.2.0 by re-running deploy v1.2.0."
- The `kubectl deployments` metaphor lands for all three reader profiles
  without requiring familiarity with K8s internals.
- Other candidate hooks (declarative reconciler, opinionated DDL-only,
  3-in-1 combo) all underperform: declarative-reconciler is too
  inside-baseball for backend devs; DDL-only sounds restrictive without
  context; 3-in-1 reads as kitchen-sink.

## README structure (~50 lines, awesome-style minimal)

The brief: short, opinionated, every line earns its place. Detailed
content lives in `docs/`.

Sections in order:

1. `# Migraine` + logo image (1 line)
2. Hook paragraph (3 lines)
3. Two badges: GoDoc, GoReportCard (1 line). Drop SLSA/Build/etc.
   badges — they add noise pre-v1.0.
4. **Install** (3 lines):
   - `curl -sSfL .../install.sh | sh`
   - `brew install thegorangers/tap/migraine`
   - `docker pull ghcr.io/thegorangers/migraine:latest`
5. **30-second demo** (~10 lines): the corrected quickstart from PR #50
   (init → create → edit → apply v1.0.0 → create #2 → apply v1.1.0 →
   rollback `apply v1.0.0`). Include `-y` in commands so it's
   copy-pasteable.
6. **Why migraine** — exactly 3 one-line bullets:
   - **Deploy-time tagging** — rollback = redeploy old tag.
   - **SQL linting** — 15+ rules, DDL-only enforcement.
   - **Declarative reconcile** — files → changelog → DB sync, like
     `kubectl apply`.
7. **How it compares** — one sentence + link to
   `docs/comparison.md`. Example: _"Honest comparison vs Atlas, Flyway,
   Liquibase, goose, sqitch, and golang-migrate — including where
   migraine is worse."_
8. **Kubernetes operator** — one sentence + link to
   migraine-operator repo.
9. **Documentation** — 4 bullets: Quick Start, User Guide, Installation,
   Security.
10. Footer: License (Apache 2.0) + maintainer/contact line.

**Drops vs current README:** Star History widget, "Why Migraine?" as a
6-bullet block, the duplicate install command inside Quick Start.

## `docs/comparison.md` (~250–350 lines, hybrid format)

Brief: honest, opinionated, names specific scenarios where migraine is
worse. Per roadmap §"Risk register": _"Soft v0.5 launch surfaces
critiques early; proactive comparison doc addresses common 'why not
Atlas/Flyway' questions"_ — the doc must answer those questions in good
faith, not deflect them.

Sections in order:

1. **Intro** (1 paragraph): set the honesty contract — _"Migraine is
   opinionated. Here's where it wins, where it loses, and when to pick
   something else."_
2. **At-a-glance feature matrix** — markdown table, 12 capability rows
   × 7 tool columns (migraine + 6 competitors). Cells use ✅ / ⚠️ / ❌
   plus a 1-3 word note where the binary doesn't capture nuance.

   **Tool columns (in order):**
   migraine, Atlas, Flyway, Liquibase, goose, sqitch, golang-migrate.

   **Capability rows:**

   | # | Row |
   |---|-----|
   | 1 | Driver scope (today vs designed-for) — migraine is multi-driver by architecture but ships PG only today; matrix cell shows "⚠️ PG today (multi-driver architecture)", not just "PG only", to avoid mis-stating the design |
   | 2 | Schema language (raw SQL vs DSL) |
   | 3 | Declarative reconcile (kubectl-apply model) |
   | 4 | Deploy-time tagging + rollback by tag |
   | 5 | SQL linting built-in |
   | 6 | DDL-only enforcement |
   | 7 | Kubernetes operator |
   | 8 | Auto schema diff / DDL generation |
   | 9 | SaaS / Web UI |
   | 10 | License |
   | 11 | Maturity / age |
   | 12 | Implementation language |

3. **Per-tool "when to pick X instead of migraine"** sections, ~30-50
   lines each. Each section has the same shape: 2-sentence summary →
   bullet list of strengths over migraine → 1-sentence honest
   counterpoint.

   - **Atlas** — wins on: HCL state-based modeling, schema-diff
     auto-generation, multi-driver (PG/MySQL/SQLite/MSSQL/MariaDB).
   - **Flyway** — wins on: 13+ years in production, broad JDBC driver
     ecosystem, enterprise support and certification, mature
     baselining/repair workflow.
   - **Liquibase** — wins on: changeset-first rollback model with
     declarative `<rollback>` per change, format choice
     (XML/JSON/YAML/SQL), Spring/Quarkus ecosystem.
   - **goose** — wins on: smaller scope, embeddable as Go library, no
     opinion on workflow, no changelog file to maintain.
   - **sqitch** — wins on: VCS-native DAG dependency tracking (no
     timestamp ordering), planned/deployed/verified state model, mature
     "no surprises" semantics.
   - **golang-migrate** — wins on: minimal, single-purpose, broad
     driver support (PG/MySQL/SQLite/Mongo/Spanner/etc.), trivially
     embeddable.

4. **When NOT to use migraine** (1 section, ~20 lines, bullets):

   - **PostgreSQL only today.** The driver layer is designed for
     multiple databases (sqlc-style abstraction), but only PG is
     wired up; MySQL/SQLite/MSSQL are not on the v1.0 roadmap.
   - No automatic schema-diff — you write SQL, migraine doesn't
     generate it.
   - No SaaS / Web UI — CLI + operator only.
   - K8s operator CRD is `v1beta1` — breaking changes allowed under
     Kubernetes beta convention.
   - ANTLR PG grammar coverage is not 100% of PG syntax (Medium
     probability/High impact risk per audit).
   - Single operator deployment — cluster-wide watch, one Deployment,
     no per-namespace HA.
   - No multi-tenant SaaS auth — bring your own access control.

5. **Footer**: cross-link back to README; invite PRs to correct stale
   entries (signal that this doc is maintained, not write-once).

## Cross-linking

- README §"How it compares" → `docs/comparison.md`
- `docs/comparison.md` footer → README quickstart and User Guide
- Both files committed in the same PR so the link target exists when
  reviewers click.

## Out of scope (for this work)

- **mkdocs site.** Per roadmap §"Out-of-scope for v1.0":
  _"Documentation site (mkdocs); README + `docs/` only."_ Separate
  workstream post-v1.0 launch.
- **Comparison-doc accuracy review by outsider.** That's the
  pre-v1.0-launch checklist gate (_"Comparison doc reviewed by someone
  unfamiliar with migraine"_), not part of writing the first draft.
- **Animated demo (asciinema / gif).** Awesome-style minimal README
  doesn't need it; revisit if the rewrite still feels flat.

## Risks

- **Honesty risk on comparison doc.** If we soft-sell migraine's
  weaknesses, the doc loses the trust it's meant to build. Mitigation:
  the "When NOT to use migraine" section is non-negotiable; reviewer
  should reject the PR if it reads as marketing.
- **Bit-rot on feature matrix.** Atlas, Flyway, Liquibase all ship
  monthly. Mitigation: doc footer explicitly says "feature matrix
  accurate as of YYYY-MM"; PRs welcome.
- **README hook over-promises.** The kubectl-deployments analogy is
  marketing-true but technically loose (migraine doesn't do
  reconciliation loops, replicas, rolling updates). Mitigation: 30-sec
  demo immediately after the hook so the reader sees the actual model
  before they form expectations.

## Approval

User-confirmed in chat 2026-05-23:

- Audience: broad (all 3 profiles).
- Hook: deploy-time tagging.
- README structure: awesome-style minimal (~50 lines).
- Comparison set: 5 OSS tools per roadmap + golang-migrate added by
  user mid-discussion = 6 competitors.
- Format: hybrid (matrix + per-tool prose + "when not to use").
- mkdocs: out of scope, separate workstream.
