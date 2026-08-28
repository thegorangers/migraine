# User Guide

## Table of Contents

- [Overview](#overview)
- [Configuration](#configuration)
- [Command Reference](#command-reference)
  - [init](#init)
  - [create](#create)
  - [diff](#diff)
  - [apply](#apply)
  - [lint](#lint)
  - [migrate](#migrate)
- [Migration Files](#migration-files)
- [Workflow Examples](#workflow-examples)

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

CLI flags > environment variables (`MIGRAINE_` prefix) > `migraine.yaml`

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

Generated structure:
```
migrations/
├── 20260301120000_create_users.up.sql
├── 20260301120000_create_users.down.sql
└── billing/
    ├── 20260301120100_add_billing_table.up.sql
    └── 20260301120100_add_billing_table.down.sql
```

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

Synchronize migrations between local files, changelog, and database.

```bash
migraine apply [flags]
```

The apply command performs two-phase reconciliation:
1. **Local → Changelog**: auto-updates `changelog.yml` with new/modified files
2. **Changelog → Database**: shows plan, asks for confirmation, applies migrations

**Flags:**
- `-d, --dir` — directory containing migrations (default: `migrations`)
- `--changelog` — changelog filename (default: `changelog.yml`)
- `--tag` — deploy tag (e.g., `v1.2.0`) for rollback support. Falls back to `version:` field in `changelog.yml` if not provided
- `--dsn` — database connection string
- `-y, --yes` — skip confirmation prompts (for CI/CD)

**Tag resolution:** If `--tag` is not provided, migraine reads the `version:` field from `changelog.yml`. This means in most cases you don't need to pass `--tag` explicitly — just set `version:` in your changelog.

**Baseline:** If the database has revisions with empty tags (from manual runs or pre-operator era), `apply --tag` automatically tags them before running. This is a one-time operation that enables rollback.

```bash
# Apply all pending migrations with deploy tag
migraine apply --tag v1.2.0

# Tag is read from changelog.yml (same result if changelog has version: v1.2.0)
migraine apply

# Non-interactive (CI/CD)
migraine apply --yes --tag v1.2.0

# Rollback to previous version (runs DOWN migrations from DB)
migraine apply --yes --tag v1.1.0
```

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

## Migration Files

### File Structure

Migrations are scanned recursively and applied in order of their names, so the
counter — not the directory — decides what runs when. Subdirectories group a
release; the counter continues across them.

```
migrations/
├── changelog.yml
├── 20240115100000_create_users.up.sql
├── 20240115100000_create_users.down.sql
├── auth/
│   ├── 20240120090000_add_roles.up.sql
│   └── 20240120090000_add_roles.down.sql
└── billing/
    ├── 20240201140000_create_invoices.up.sql
    └── 20240201140000_create_invoices.down.sql
```

### Transaction Control

By default, migrations run in a transaction. Control this per-migration via headers:

```sql
-- +tx
CREATE TABLE users (...);
```

```sql
-- -tx
CREATE INDEX CONCURRENTLY idx_users_email ON users(email);
```

Or via `changelog.yml`:

```yaml
revisions:
  - name: 20240115100000_create_users
  - name: 20240120090000_add_roles
    transactional:
      up: true
      down: false
```

### Changelog Format

`changelog.yml` is a pure manifest — an ordered list of migration names with a version field. Checksums are computed at runtime from file contents.

```yaml
version: v1.2.0
revisions:
  - name: 20240115100000_create_users
  - name: 20240120090000_add_roles
  - name: 20240201140000_create_invoices
```

The `version` field is used by CI to determine the migration tag for the `--tag` flag.

### Rollback Support (down_sql)

When migraine applies a migration, it reads the corresponding `.down.sql` file and stores its content in the `migraine_revisions.down_sql` column. On rollback, migraine reads `down_sql` from the database — **no files on disk are needed**.

This enables declarative rollback: deploy an older version, and migraine automatically rolls back migrations newer than the target tag using the stored down SQL.

If a `.down.sql` file doesn't exist at apply time, `down_sql` is stored as NULL and the migration cannot be rolled back.

## Workflow Examples

### Basic Development

```bash
# 1. Initialize
migraine init --dsn "postgres://user:pass@localhost:5432/mydb"

# 2. Create migration
migraine create --name create_users

# 3. Edit SQL files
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
migraine lint
migraine diff
migraine apply --tag v1.1.0
```

### Rollback

Tag-based declarative rollback — rerun apply with an older tag. migraine reads `down_sql` from the database (stored at apply time), executes it, and soft-deletes the migration record:

```bash
# Currently at v1.2.0, rollback to v1.1.0
migraine apply --yes --tag v1.1.0
# → rolls back all migrations applied after v1.1.0 using stored down_sql
```

No `.down.sql` files needed on disk — everything comes from the database.

### Migrating from Goose

```bash
# 1. Backup your database
# 2. Import goose migrations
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
apiVersion: migraine.gorangers.dev/v1alpha1
kind: MigraineRelease
metadata:
  name: my-service-migrations
spec:
  tag: v1.2.0                              # GitOps tool updates this
  source:
    image: registry.example.com/my-service  # app image (without tag)
    path: /migrations
  migraineImage: ghcr.io/thegorangers/migraine:alpine
  dsn:
    secretRef:
      name: my-service-db
      key: dsn
```

Status integrates with Flux kstatus and ArgoCD health checks — failed migrations block app deployment.
