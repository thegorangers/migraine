# How migraine compares

Bias disclosure: this page is written by migraine's maintainers, so treat the
"wins" with appropriate skepticism and the "losses" as load-bearing. Migraine
is an opinionated PostgreSQL migration tool with deploy-time tagging, a SQL
linter, and a Kubernetes operator — it is not trying to be Atlas, Flyway, or
Liquibase, and there are real teams for whom one of those is the right answer.
This document exists so you can decide which camp you're in before you adopt.

## At a glance

| Capability | migraine | Atlas | Flyway | Liquibase | goose | sqitch | golang-migrate |
|---|---|---|---|---|---|---|---|
| **1. Driver scope** | ⚠️ PG today (multi-driver architecture) | ✅ 12+ engines | ✅ 50+ via JDBC | ✅ 60+ engines | ✅ ~12 engines | ✅ ~12 engines | ✅ 20+ engines |
| **2. Schema language** | ✅ Raw SQL | ⚠️ Raw SQL or HCL/DSL | ✅ Raw SQL (+Java/Python callbacks) | ⚠️ XML/JSON/YAML/SQL | ✅ Raw SQL (+Go funcs) | ✅ Raw SQL | ✅ Raw SQL |
| **3. Declarative reconcile** | ✅ Yes | ✅ Yes (state-based) | ❌ Imperative | ❌ Imperative | ❌ Imperative | ❌ Imperative (plan/deploy) | ❌ Imperative |
| **4. Deploy-time tagging + rollback by tag** | ✅ Yes | ❌ No | ❌ No (version-by-version) | ⚠️ Per-changeset `<rollback>` | ❌ No | ⚠️ Revert by change name | ❌ No |
| **5. SQL linting built-in** | ✅ 18 rules | ✅ Yes (Atlas lint) | ⚠️ Paid (Enterprise) | ⚠️ Paid (Secure) | ❌ No | ❌ No | ❌ No |
| **6. DDL-only enforcement** | ✅ Yes (PG01/PG02/PG03) | ❌ No | ❌ No | ❌ No | ❌ No | ❌ No | ❌ No |
| **7. Kubernetes operator** | ✅ Yes (CRD `v1` storage + conversion hub; `v1alpha1`/`v1beta1` served) | ✅ Yes (Atlas Operator) | ❌ No (community) | ❌ No (community) | ❌ No | ❌ No | ❌ No |
| **8. Auto schema diff / DDL generation** | ❌ No | ✅ Yes | ❌ No | ⚠️ `diff` cmd (limited) | ❌ No | ❌ No | ❌ No |
| **9. SaaS / Web UI** | ❌ No | ✅ Atlas Cloud (paid) | ⚠️ Redgate platform (paid) | ⚠️ Liquibase Secure (paid) | ❌ No | ❌ No | ❌ No |
| **10. License** | MIT | Apache 2.0 + paid Cloud | Apache 2.0 + paid Enterprise | Apache 2.0 + paid Secure | MIT | MIT | MIT |
| **11. Maturity / age** | v1.4 stable / v2.0 candidate (PostgreSQL production line since 2026) | ~4y (since 2022) | ~16y (since 2010) | ~20y (since 2006) | ~13y (since ~2013) | ~14y (since 2012) | ~9y (since 2017) |
| **12. Implementation language** | Go | Go | Java (JVM) | Java (JVM) | Go | Perl | Go |

Legend: ✅ supported · ⚠️ supported with caveat · ❌ not supported.

---

## When to pick Atlas instead

Atlas is the most feature-complete tool in this list and the closest spiritual
sibling to migraine — also Go, also opinionated, also K8s-friendly. If your
workflow centers on *describing the desired schema* and letting the tool
compute the diff, Atlas is built for that and migraine isn't.

Pick Atlas when you want:

- HCL (or Python/Go/Java) **state-based modeling** — write the target schema,
  let the tool generate the migration.
- **Automatic schema-diff** between desired and current state, not just
  hand-written `up.sql` files.
- **Multi-driver support today** — MySQL, SQL Server, MariaDB, ClickHouse,
  Snowflake, Spanner, and more, not "designed for, ships PG."
- **Mature SaaS** (Atlas Cloud) for migration history, drift detection, and
  team collaboration if you don't want to self-host that.

Where migraine still differs: deploy-time tagging (rollback = redeploy old
release), a DDL-only policy enforced by the linter, and a tighter integration
between the CLI and the K8s operator (one ConfigMap ships image tag,
migration tag, and migration bundle together).

## When to pick Flyway instead

Flyway has been in production at thousands of enterprises since 2010 and has
the JDBC ecosystem behind it. If your stack is JVM and you need broad RDBMS
coverage with predictable behavior across them, Flyway is the safe pick.

Pick Flyway when you want:

- **Well over a decade of production track record** — most operational edge cases
  have been hit, documented, and fixed by someone before you.
- **JDBC driver breadth** — 50+ engines including Oracle, DB2, Snowflake,
  BigQuery, Sybase, Informix.
- **Enterprise support and certification** (Redgate-backed) — actual paid
  support contracts, training, security audits.
- **Mature baseline and repair workflow** for adopting Flyway against an
  existing non-versioned database.

Where migraine still differs: declarative reconcile, deploy-time tagging,
SQL linting in the open-source tier (Flyway gates lint behind Enterprise),
and a native Kubernetes operator.

## When to pick Liquibase instead

Liquibase's defining choice is the **changeset** — a discrete, named change
with its own declarative `<rollback>` block. If your team thinks about
migrations in terms of "this change, with this reverse," and you want
format flexibility, Liquibase is the canonical answer.

Pick Liquibase when you want:

- **Per-changeset declarative rollback** (`<rollback>` tag with explicit
  reverse SQL or auto-derived for common DDL).
- **Format choice** — XML, JSON, YAML, or SQL changelogs, pick what fits
  your team's tooling.
- **Spring Boot / Quarkus / JVM-ecosystem integration** that is first-class,
  not bolted-on.
- **Broad database coverage** including NoSQL (MongoDB) and data warehouses
  (Snowflake, Databricks, BigQuery).

Where migraine still differs: rollback by deploy tag rather than per-change
hand-written reverse SQL, raw SQL files (no learning a changelog DSL), and
SQL linting + DDL-only enforcement out of the box.

## When to pick goose instead

goose is small, focused, and Go-library-shaped. If you want a migration
runner you can import into your service binary and call from `main.go`, with
zero opinions about how you organize releases, goose is what you want.

Pick goose when you want:

- **Smaller scope** — one binary, no operator, no linter, no daemon.
- **Embeddable as a Go library** (`goose.Up(db, dir)`) so migrations run
  in-process on service startup.
- **No workflow opinion** — no changelog file, no deploy tagging, no
  declarative reconciler to learn.
- **Broad multi-driver support** (Postgres, MySQL, SQLite, and ~10 others)
  under MIT.

Where migraine still differs: deploy-time tagging with rollback-by-redeploy,
a SQL linter with DDL-only enforcement, and a K8s operator that ships
migrations atomically with your release.

## When to pick sqitch instead

sqitch's defining choice is **explicit dependency declarations** between
changes — no timestamp ordering, no implicit sequencing. If you've been
bitten by merge conflicts on migration filenames or by out-of-order
deployment, sqitch's plan/deploy/verify/revert model is rigorously
designed to make that class of problem impossible.

Pick sqitch when you want:

- **VCS-native DAG ordering** — declare `requires` between changes; no
  timestamps, no lexical sort.
- **Planned / deployed / verified state model** with explicit verify scripts
  that run after every deploy.
- **"No surprises" semantics** that have been refined since 2012 across
  PostgreSQL, MySQL, Oracle, SQLite, Snowflake, and others.
- **MIT-licensed, framework-free** tool with no runtime requirements beyond
  Perl and your DB client.

Where migraine still differs: a Go binary (no Perl runtime), an opinionated
SQL linter, declarative reconcile, and a Kubernetes operator.

## When to pick golang-migrate instead

golang-migrate is the minimal, single-purpose Go migration runner. If you
already have a deployment story and just need *"run these `.up.sql` files
against this DSN, idempotently,"* with the broadest possible driver list,
this is the tool.

Pick golang-migrate when you want:

- **Minimal surface area** — one binary, one job.
- **Trivially embeddable; broad driver support** (Postgres, MySQL, SQLite,
  MongoDB, and 20+ more) as a Go library (`migrate.New(sourceURL, dbURL)`).
- **MIT-licensed**, no vendor, no SaaS, no operator overhead.

Where migraine still differs: deploy-time tagging, SQL linting, DDL-only
enforcement, declarative reconcile, and a K8s operator.

---

## When NOT to use migraine

Read this section before adopting. These are not roadmap items — they are
the current shape of the tool.

- **PostgreSQL only today.** The driver layer is designed multi-driver
  (sqlc-style abstraction over the dialect), but only PostgreSQL is wired
  up. MySQL, SQLite, and MSSQL are **not on the v2.0 roadmap**. If you
  need anything other than PG, pick Atlas, Flyway, Liquibase, goose, or
  golang-migrate.
- **No automatic schema-diff.** You write the SQL yourself; migraine does
  not generate DDL from a desired-state model. If you want
  `desired_schema.hcl → migration.sql`, use Atlas.
- **No SaaS or Web UI.** CLI and operator only. If you need a hosted
  history/drift/approval UI, use Atlas Cloud, Flyway (Redgate platform),
  or Liquibase Secure.
- **The Kubernetes operator CRD is `v1`.** `v1` is the storage version and
  conversion hub; `v1alpha1` and `v1beta1` remain served for backward
  compatibility. Once upgraded to `v1` storage, rolling the operator back to
  `v1.6.0` is unsupported — see the operator's upgrade guide.
- **ANTLR PG grammar coverage is not 100%.** The linter parses PostgreSQL
  via an ANTLR grammar that does not cover every PG syntax extension; this
  is a Medium-probability / High-impact risk per our own audit. False
  positives and uncovered constructs exist and can be silenced per-rule.
- **Single active reconciler per operator install.** The operator supports
  2-replica HA (failover + leader election) and least-privilege namespaced
  installs, but only one replica reconciles at a time and HPA sharding is not
  supported.
- **No multi-tenant SaaS auth.** Access control is whatever your K8s RBAC
  and Vault setup give you; migraine has no built-in user/team model.

---

← back to [README](../README.md) · [Quick Start](quick_start.md) · [User Guide](user_guide.md)

Feature matrix accurate as of 2026-12; PRs welcome to correct stale entries.
