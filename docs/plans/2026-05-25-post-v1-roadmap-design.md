# Post-v1.0 roadmap (12-month) — design

**Status:** approved 2026-05-25 (brainstorm session). Implementation = GitHub Milestones per repo + seed issues.

## Context

migraine v1.0 ships closed (last gate: external comparison review). This
doc captures the next 12 months of work across three repos plus relevant
fuud/infra integration items. Source material:

- `docs/comparison.md` §"When NOT to use migraine" — 7 honest weaknesses
- `docs/comparison.md` matrix — 5 ❌ cells where migraine loses today
- 2026-05-24 CRD-rename cutover learnings (operator v1.3.0/v1.3.1, Helm
  storage rewrite, webhook-config snapshot gaps)
- 2026-05-17 OSS v1.0 roadmap §"Out-of-scope for v1.0" — what we
  consciously deferred

## Two tracks

Roadmap items carry one of two labels:

- **🔧 FUUD-prod** — needed for fuud to use migraine in production
  (single internal consumer; HA, CRD stability, grammar quality)
- **🌐 OSS-adoption** — needed for external teams to choose migraine
  (multi-driver, schema-diff, docs, public flip)

An item can carry both labels.

## Tracking artifact

**GitHub Milestones per repo** (user choice). One milestone per release
version (e.g. `v1.1`, `v1.2`, `v2.0`). Each issue assigned to a
milestone + labeled with track (`track:fuud-prod` / `track:oss-adoption`)
+ priority. Cross-repo items get duplicated issues with a cross-link.

Considered and rejected: GitHub Projects v2 (more flexible cross-repo
board, but heavier ceremony for a single-maintainer project); ROADMAP.md
(static, doesn't track execution).

## Q1-Q2: polish + HA + CRD-stability

The Q1-Q2 work is "production-ready for fuud" + "publishable for
outsiders." Heavy items (multi-driver, schema-diff) deferred to Q3+.

### migraine v1.1 (~3-4 weeks)

OSS polish, no behavioral changes:

- **CONTRIBUTING.md** + governance decision (DCO vs CLA)
- **Issue templates**: bug, feature request, security disclosure
- **License audit + NOTICE** file: enumerate upstream deps (cobra, viper,
  ANTLR4-go, pgx, vtprotobuf, etc.), confirm Apache 2.0 compatibility
- **README badges**: build, SLSA, license, coverage (codecov already
  enabled per v0.5 work)
- **mkdocs site** (deferred from v1.0): seed with quickstart + user_guide
  + comparison + operator/grammar cross-links
- **Lint rule expansion**: ~10-15 new PG-debt rules (CONCURRENTLY index,
  FK without index, missing NOT NULL on FK columns, missing indexes on
  UPDATE/DELETE filter columns, etc.)

### migraine-operator v1.4 (~2-3 weeks)

HA blocker for fuud production:

- **Verify HA via cert-controller leader election** — multi-replica
  Deployment, document RequireLeaderElection behavior; integration
  tests with N=3 replicas
- **Webhook configs + bootstrap Secret in chart** automatically — close
  the cutover-pain permanently (we hand-applied during v1.3 cutover)
- **README "Production deployment"** section with multi-replica example
- **fuud/infra MR**: scale operator from 1 → 3 replicas in dev → prod
  pattern proven

### migraine-operator v2.0 (~4-6 weeks)

CRD v1 promotion — fuud-prod stability blocker:

- **CRD `v1beta1` → `v1`**: final API contract; drop "breaking allowed
  under Kubernetes beta convention" language
- **Conversion webhook for v1alpha1 + v1beta1 → v1**: 3-version chain
  through the same Hub conversion mechanism
- **Deprecation timeline doc**: v1alpha1 served-only for N versions;
  v1beta1 served+storage during transition; v1 storage from cutover
- **fuud cutover** using the runbook from 2026-05-24 (now battle-tested)

### migraine-postgresql-grammar v1.1 (~1-2 weeks)

- **Audit top-10 false positives** from fuud usage of the linter; close
  them in grammar
- **Docs**: which PG syntax is covered, which deliberately isn't, what
  triggers a false positive

## Q3-Q4: public flip + multi-driver + schema-diff design

### Public repo flip (Q2-Q3 boundary, OSS blocker)

- **Audit private commit history** for secrets, internal refs
- **Flip repos to public**: `migraine`, `migraine-operator`,
  `migraine-postgresql-grammar`
- **GHCR packages → public visibility** so `install.sh` works
  unauthenticated
- **Launch post**: Reddit r/golang, HN, LinkedIn; use comparison.md as
  the pitch artifact

### migraine v2.0 (~6-8 weeks) — multi-driver foundation + MySQL

- **Multi-driver abstraction cleanup**: extract PG-specifics into
  `drv-postgres` package; common runtime stays in `core`
- **MySQL driver** (`drv-mysql`), mirror PG implementation
- **Lint rule classification**: PG-only vs universal; MySQL gets
  universal rules only initially
- **Test matrix**: PG + MySQL integration tests via testcontainers
- **"Adding a driver" docs guide** so community can contribute drivers

### migraine v2.1 (~3-4 weeks) — SQLite

- **SQLite driver** — lighter than MySQL, embeddable
- **Embeddable-as-library docs** for the goose-replacement scenario

### migraine v2.2 (~3-4 weeks) — MSSQL

- **MSSQL driver** — enterprise audience
- **Test matrix**: PG + MySQL + SQLite + MSSQL

### migraine-operator v2.1 (~2-3 weeks, optional)

- **Per-namespace shard mode** if fuud grows past ~50 services where
  cluster-wide watch starts having latency
- **HPA support** for the operator deployment

### migraine v3.0 design (Q4, design only)

- **Auto schema-diff** brainstorm: `desired_schema.sql → migration.sql`
- **Reverse-engineer existing DB** → initial schema (baselining)
- Atlas-killer feature; separate 3-6 month epic after v2.x ships

## Cross-cutting (not version-bound)

### Tooling / DX

- ~~**`migraine k8s helm-fix-apiversion`** CLI command~~ — **moved to
  `migrainectl helm-storage fix-apiversion`** in the migraine-operator
  repo (avoids bloating migraine CLI with k8s deps). Design:
  [migrainectl-helm-storage-design](../../../migraine-operator/docs/plans/2026-05-25-migrainectl-helm-storage-design.md).
  v0.1.0 ships with migraine-operator releases.
- **`migraine doctor`** — health-check (DB connectivity, changelog
  integrity, h1 mismatch, missing files, common pitfalls)
- **`migraine generate goose-import` enhancement** — extend existing
  `migrate goose` with auto-generated changelog

### Security / supply chain

- **cosign multi-arch SBOM verify** — watching sigstore/cosign issues;
  re-enable in `release-verify.yml` once upstream lands fix for OCI
  index hang (currently skipped per [feedback_cosign_multiarch_hang](../../../.claude/projects/-home-nik-go-src-gitlab-com-fuud/memory/feedback_cosign_multiarch_hang.md))
- **SLSA Level 3** (provenance attestation) — pre-prod backlog
- **GitHub Actions OIDC** → Vault-style secret rotation if a need
  emerges

### fuud-specific tech-debt (in fuud/infra, not migraine repos)

- **Backstage catalog wiring** — `catalog-info.yaml` exists in every
  scaffolded service but points at nothing; post-infra-sprint
- **product-service startup probe timeout** (port 50051) — not
  migration-related; pre-existing service code issue surfaced during
  v1.3 cutover
- **fuud/infra Vault provider Cloudflare Access** — port-forward works
  for laptop, breaks for CI; needs service token via Access Application

### Long-term / R&D (no deadline)

- **Web UI** (drift detection + approval workflow) — separate product
  scope; competes with Atlas Cloud / Liquibase Secure
- **Multi-tenant SaaS auth** if we go in the Web UI direction
- **Replace ANTLR with libpg_query** (C bindings, mirrors postgres
  parser exactly) if grammar gaps continue biting
- **Plugin system for custom lint rules** so users can ship their own
  policy checks

### Process / governance

- **Release cadence policy** (monthly minor / quarterly major?)
- **Deprecation policy** — minimum N versions warning before removal
- **Backwards-compat test matrix** — old CLI vs new changelog format,
  vice versa

## Visual summary

```
                    Q1-Q2                Q3-Q4               R&D / no deadline
                    ────────────         ────────────        ────────────
migraine            v1.1 polish    →     v2.0 multi-drv  →   v3.0 schema-diff
                    v1.2 (mkdocs)        v2.1 SQLite         Web UI
                                         v2.2 MSSQL
                                         public flip
migraine-operator   v1.4 HA        →     v2.0 CRD v1     →   v2.1 sharded mode
                    (chart fixes)
grammar             v1.1 gap-fix   →                     →   libpg_query swap?
fuud/infra          op multi-rep   →     CRD v1 cutover  →   Backstage wiring
```

## Out of scope for THIS roadmap

- Migration to a different scaffolder than kubebuilder (no need)
- ORM-style migrations (we are SQL-first by design)
- Anything that contradicts the "When NOT to use migraine" promises we
  made in comparison.md without a deliberate roadmap update

## Approval

User-confirmed in chat 2026-05-25 across three sections:

- 2-track labeling (FUUD-prod / OSS-adoption)
- Per-repo GitHub Milestones (vs Projects v2)
- 12-month horizon
- Q1-Q2 v1.1/v1.4/v2.0 contents
- Q3-Q4 v2.x multi-driver + public flip + schema-diff design
- Cross-cutting items not bound to a milestone
