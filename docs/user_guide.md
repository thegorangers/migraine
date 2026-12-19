# User Guide

## Table of Contents

- [Overview](#overview)
- [Configuration](#configuration)
- [Command Reference](#command-reference)
  - [init](#init)
  - [create](#create)
  - [fmt](#fmt)
  - [diff](#diff)
  - [apply](#apply)
  - [repair](#repair)
  - [lint](#lint)
  - [migrate](#migrate)
- [Migration Files](#migration-files)
- [Workflow Examples](#workflow-examples)
- [Production Guarantees](guarantees.md)

## Overview

Migraine uses a declarative, Kubernetes-inspired approach to database migrations:

- `diff` — show differences between local files, changelog, and database
- `apply` — synchronize migrations (like `kubectl apply`); rollback by reapplying an older tag

Migrations are tagged at deploy time via `--tag`. Rollback = redeploying a previous tag.

## Configuration

### migraine.yaml

```yaml
dsn: "postgres://user:pass@localhost:5432/mydb?sslmode=disable"
source: file
dir: migrations
strict: false
logger:
  handler: text   # text or json
  level: 0        # slog.Level (0=INFO, -4=DEBUG, 4=WARN, 8=ERROR)
linters:
  layout.spacing:       # LT01 - Inappropriate spacing
    align_types: false
    align_default: false
    align_nullabilities: false
  layout.indent:        # LT02 - Indentation
    indent_unit: space
    tab_space_size: 4
  layout.operators:     # LT03 - Operator positioning
    line_position: leading
  layout.commas:        # LT04 - Comma positioning
    line_position: trailing
  layout.long_lines:    # LT05 - Line length
    max_line_length: 80
```

### Precedence

CLI flags > environment variables (`MIGRAINE_` prefix) > YAML config (`migraine.yaml` or `migraine.yml`).

- Without `--config` or `MIGRAINE_CONFIG`, migraine looks for `migraine.yaml`
  or `migraine.yml` in the current directory. Passing either explicitly pins
  that path and disables implicit discovery.
- Nested YAML keys map to environment variables with underscores:
  `logger.handler` → `MIGRAINE_LOGGER_HANDLER`, `integrity.missing_hash` →
  `MIGRAINE_INTEGRITY_MISSING_HASH`.
- `--source` accepts only `file` (the default); any other value fails with an
  explicit error.

```bash
# Override DSN via environment variable
export MIGRAINE_DSN="postgres://user:pass@localhost:5432/mydb"
migraine apply --yes --tag v1.0.0
```

## Command Reference

### init

Initialize migraine in your project.

```bash
migraine init [flags]
```

Creates `migraine_revisions` table and optionally generates `migraine.yaml`.

**Flags:**
- `--dsn` — database connection string
- `-c, --config` — config file path (default: `migraine.yaml`)

```bash
migraine init --dsn "postgres://user:pass@localhost:5432/mydb?sslmode=disable"
```

### create

Create new migration files, named `NNNN_<name>` where `NNNN` is one past the
highest counter anywhere in the catalogue. Files go to the directory named by
`migrations/VERSION`, or to the root when there is no such file; `--folder`
overrides both.

```bash
migraine create [flags]
```

**Flags:**
- `-n, --name` — migration name (e.g., `create_users_table`)
- `-d, --dir` — target directory (default: `migrations`)
- `--folder` — destination subfolder, overriding `VERSION` (optional)
- `--changelog` — changelog filename (default: `changelog.yml`)

```bash
# Basic
migraine create --name create_users

# With subfolder
migraine create --name add_billing_table --folder billing
```

Generated structure (counters continue across the whole catalogue):
```
migrations/
├── 0001_create_users.up.sql
├── 0001_create_users.down.sql
└── billing/
    ├── 0002_add_billing_table.up.sql
    └── 0002_add_billing_table.down.sql
```

`create` leaves the new revision without a hash and the `.down.sql` empty.
Write the SQL, then run `migraine fmt` to record `h2` hashes before applying.

### fmt

Reconcile `changelog.yml` with the migration files on disk: fill missing `h2`
hashes, adopt unrecorded `.up.sql` files, and recompute stale hashes. Idempotent.

```bash
migraine fmt
migraine fmt --check   # CI mode: exit 10 (needs fmt), 11 (recomputed finalised hash), or 12 (missing file)
migraine fmt --rehash  # convert surviving legacy h1 hashes to h2
```

See [`docs/commands/fmt.md`](commands/fmt.md) for the full behavior and exit codes.

### diff

Show differences between local files, changelog, and database.

```bash
migraine diff [flags]
```

**Flags:**
- `-d, --dir` — directory containing migrations (default: `migrations`)
- `--changelog` — changelog filename (default: `changelog.yml`)
- `--dsn` — database connection string

```bash
migraine diff
```

### apply

Synchronize the database with `changelog.yml` and its migration files.

```bash
migraine apply [flags]
```

`apply` is **strict and read-only** with respect to `changelog.yml`:
1. Acquires a per-database PostgreSQL advisory lock and refuses to run while an unresolved [repair marker](#repair) exists.
2. On forward runs, verifies the catalogue against the files on disk: missing or stale `h2` hashes, unrecorded files, missing files, and duplicate names all stop the run with exit `1` before any SQL executes. Rollbacks skip this forward check because they carry the older release's catalogue.
3. Prints the plan and asks for confirmation. **No schema initialization or baseline writes happen until after confirmation.**
4. Executes migrations sequentially. Transactional SQL and its revision bookkeeping commit atomically; if a later revision fails, the already-applied prefix stays applied (there is no automatic global rollback).

**Flags:**
- `-d, --dir` — directory containing migrations (default: `migrations`)
- `--changelog` — changelog filename (default: `changelog.yml`)
- `--tag` — deploy tag (e.g., `v1.2.0`) for rollback support. Falls back to `version:` field in `changelog.yml` if not provided
- `--dsn` — database connection string
- `-y, --yes` — skip confirmation prompts (required on non-interactive stdin)
- `--history-dir` — unpacked archive of the applied catalogue, preferred source for DOWN SQL (default: `/work/history`)
- `--allow-mixed-rollback-sources` — allow a rollback to combine archive DOWN files with database snapshots (refused by default)

**Tag resolution:** If `--tag` is not provided, migraine reads the `version:` field from `changelog.yml`.

**Baseline:** On forward runs, previously untagged revisions are tagged with `--tag` after confirmation so future rollbacks can anchor to them. Rollbacks never baseline.

```bash
# Apply all pending migrations with deploy tag
migraine apply --tag v1.2.0

# Tag is read from changelog.yml (same result if changelog has version: v1.2.0)
migraine apply

# Non-interactive (CI/CD)
migraine apply --yes --tag v1.2.0

# Rollback to previous version (preflights the whole DOWN set before changing anything)
migraine apply --yes --tag v1.1.0
```

See [`docs/commands/apply.md`](commands/apply.md) for the full flow and [Production Guarantees](guarantees.md) for failure semantics.

### repair

Inspect and resolve non-transactional migrations or rollbacks that failed or
were interrupted, leaving a marker in `migraine_repair_operations`.

```bash
# List unresolved markers (read-only)
migraine repair list

# Reconcile one marker by UUID after checking the database
migraine repair resolve --id <uuid> --outcome completed --yes
migraine repair resolve --id <uuid> --outcome not-completed --yes
```

- `completed` records the revision bookkeeping (for UP) or soft-deletes the
  revision (for DOWN), then removes the marker — atomically, and idempotently
  if the crashed run had already written the bookkeeping.
- `not-completed` aligns the revision table with the manually restored state
  before removing the marker, atomically: for UP it soft-deletes any active
  revision left by committed bookkeeping; for DOWN it reactivates the
  soft-deleted revision if the rollback bookkeeping had committed. If the
  revision table already matches, only the marker is removed.
- Without `--yes`, `resolve` prints the exact planned change and asks for
  confirmation; declining changes nothing.

See [Repair](repair.md) for the step-by-step recovery runbook.

### lint

Lint SQL migration files.

```bash
migraine lint [flags]
```

Uses ANTLR4-based PostgreSQL grammar parsing with configurable rules (LT01-LT15, based on SQLFluff conventions).

**Flags:**
- `-d, --dir` — directory to lint (default: `migrations`)
- `--strict` — strict mode

```bash
migraine lint
migraine lint --strict
```

**Available rules:**

| Rule | Description |
|------|-------------|
| LT01 | Inappropriate spacing |
| LT02 | Indentation |
| LT03 | Operator positioning (leading/trailing) |
| LT04 | Comma positioning (leading/trailing) |
| LT05 | Line length |
| LT06 | Function formatting |
| LT07 | CTE bracket positioning |
| LT08 | CTE newlines |
| LT09 | SELECT target wildcards |
| LT10 | SELECT modifiers |
| LT11 | Set operators |
| LT12 | End of file formatting |
| LT13 | Start of file formatting |
| LT14 | Keyword newlines |
| LT15 | General newline rules |

### migrate

Import migrations from other tools.

```bash
migraine migrate goose [flags]
```

Currently supports importing from **goose**. Reads `goose_db_version` table, parses goose-specific syntax (`-- +goose Up/Down`, `StatementBegin/End`, `NO TRANSACTION`), and creates migraine-compatible files.

**Flags:**
- `-d, --dir` — directory containing migrations (default: `migrations`)
- `--dsn` — database connection string (reads `goose_db_version`; also `MIGRAINE_DSN`)

## Migration Files

### File Structure

Migrations are scanned recursively and applied in order of their names, so the
counter — not the directory — decides what runs when. Subdirectories group a
release; the counter continues across them.

```
migrations/
├── changelog.yml
├── 0001_create_users.up.sql
├── 0001_create_users.down.sql
├── auth/
│   ├── 0002_add_roles.up.sql
│   └── 0002_add_roles.down.sql
└── billing/
    ├── 0003_create_invoices.up.sql
    └── 0003_create_invoices.down.sql
```

(Older timestamped prefixes such as `20240115100000_create_users` are still
scanned and ordered lexically; new migrations created by `migraine create`
use sequential `NNNN_` counters.)

### Transaction Control

Migrations run inside a transaction by default. Transactionality is decided per
revision:

1. An explicit `transactional:` block in `changelog.yml` always wins:

   ```yaml
   revisions:
     - name: 0001_create_users
       transactional:
         up: true
         down: true
     - name: 0002_add_index_concurrently
       transactional:
         up: false
         down: false
   ```

2. Otherwise the SQL itself is inspected: ordinary DDL runs wrapped, while
   statements PostgreSQL forbids inside a transaction block (such as
   `CREATE INDEX CONCURRENTLY`) run unwrapped.

Non-transactional SQL cannot commit atomically with its revision row, so
migraine journals it in `migraine_repair_operations` before running. A
`CONCURRENTLY` statement must be the only statement in its file — PostgreSQL
wraps multi-statement batches in an implicit transaction.

### Changelog Format

`changelog.yml` records the deploy `version`, the ordered list of revisions,
and the `h2` hash of each revision's `.up.sql` and `.down.sql` files. Maintain
hashes with `migraine fmt`, never by hand; `apply` only reads the file.

```yaml
version: v1.2.0
revisions:
  - name: 0001_create_users
    hash:
      up: h2:7b3f...=
      down: h2:91ac...=
  - name: 0002_add_roles
    hash:
      up: h2:c4d2...=
      down: h2:08fe...=
```

The `version` field is the fallback migration tag when `--tag` is not passed.

### Rollback Support (DOWN sources)

Rollback is declarative: run `migraine apply --tag <older-tag>` with the
catalogue of the release you are rolling back **to**. Before executing the
first DOWN migration, migraine resolves and verifies the entire rollback set:

1. **Archived catalogue (`history`)** — `<history-dir>/<name>.down.sql` under
   `--history-dir` (default `/work/history`, mounted by the operator from the
   release that introduced the migration).
2. **Database snapshot (`snapshot`)** — `migraine_revisions.down_sql`, captured
   from `.down.sql` at apply time. Used when the archive is not mounted or has
   no entry for that migration.

A partially covered archive (mixing `history` and `snapshot`) is refused unless
`--allow-mixed-rollback-sources` is set. An empty or comment-only `.down.sql`
is never a valid rollback — preflight fails before any schema change rather
than retiring the revision row while leaving the schema untouched.

## Workflow Examples

### Basic Development

```bash
# 1. Initialize
migraine init --dsn "postgres://user:pass@localhost:5432/mydb"

# 2. Create migration
migraine create --name create_users

# 3. Edit SQL files, then record h2 hashes
migraine fmt

# 4. Lint
migraine lint

# 5. Preview
migraine diff

# 6. Apply
migraine apply --tag v1.0.0
```

### Adding Migrations

```bash
migraine create --name add_user_roles --folder auth
migraine fmt
migraine lint
migraine diff
migraine apply --tag v1.1.0
```

### Rollback

Tag-based declarative rollback — rerun apply with an older tag and the older
release's catalogue. migraine preflights every DOWN migration (from the
archived catalogue or the snapshot stored at apply time), executes them in
reverse order, and soft-deletes the revision records:

```bash
# Currently at v1.2.0, rollback to v1.1.0
migraine apply --yes --tag v1.1.0
```

### Migrating from Goose

```bash
# 1. Backup your database
# 2. Import goose migrations (writes current changelog.yml with h2 and DOWN snapshots)
migraine migrate goose

# 3. Initialize migraine
migraine init

# 4. Apply
migraine apply --tag v1.0.0
```

### CI/CD Integration

**GitHub Actions (Docker):**

```yaml
- name: Run migrations
  run: |
    docker run --rm \
      -v ${{ github.workspace }}/migrations:/work/migrations \
      -e MIGRAINE_DSN="${{ secrets.DATABASE_URL }}" \
      ghcr.io/thegorangers/migraine:latest apply -d /work/migrations --yes --tag ${{ github.ref_name }}
```

**GitHub Actions (binary):**

```yaml
- name: Install migraine
  run: |
    curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s -- -b /usr/local/bin

- name: Lint migrations
  run: migraine lint -d migrations

- name: Apply migrations
  run: migraine apply -d migrations --yes --tag ${{ github.ref_name }}
  env:
    MIGRAINE_DSN: ${{ secrets.DATABASE_URL }}
```

**GitLab CI:**

```yaml
migrate:
  stage: deploy
  image: ghcr.io/thegorangers/migraine:latest
  script:
    - migraine lint -d migrations
    - migraine apply -d migrations --yes --tag $CI_COMMIT_TAG
  variables:
    MIGRAINE_DSN: ${DATABASE_URL}
  only:
    - tags
```

**Helm (pre-install/pre-upgrade hook):**

```yaml
migrations:
  image:
    repository: ghcr.io/thegorangers/migraine
    tag: alpine
  command: ["migraine", "apply", "--yes", "--tag", "{{ .Chart.AppVersion }}"]
```

### Kubernetes Operator (Flux/ArgoCD)

For atomic migrations tied to app releases, use [migraine-operator](https://github.com/thegorangers/migraine-operator). The operator watches a `MigraineRelease` CRD and creates Jobs to run migrations automatically when `spec.tag` changes.

```yaml
apiVersion: migraine.gorangers.dev/v1
kind: MigraineRelease
metadata:
  name: my-service-migrations
spec:
  tag: v1.2.0                              # GitOps tool updates this
  source:
    image: registry.example.com/my-service  # app image (without tag)
    path: /migrations
  migraineImage: ghcr.io/thegorangers/migraine:2.0.0-rc.1  # pin a released version or @sha256: digest
  dsn:
    secretRef:
      name: my-service-db
      key: dsn
```

The operator's `v1` CRD is the storage version and conversion hub
(`v1alpha1`/`v1beta1` remain served). Rolling the operator back to `v1.6.0`
after migrating CRDs to `v1` storage is unsupported — see
[Compatibility](compatibility.md).

Status integrates with Flux kstatus and ArgoCD health checks — failed migrations block app deployment.
