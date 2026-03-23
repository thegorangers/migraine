# Migraine v2: Simplification Design

## Problem

Migraine has accumulated complexity from two coexisting architectures (old `updown.go` vs new `usecases/`), unused abstractions (`strategy`, `mode`), duplicated data models (`datastruct.*` vs `domains.*`), and a chicken-and-egg problem where changeset tags must be known before image build.

## Key Decisions

1. **Deploy-time tagging**: Tags come from Helm at deploy time (`--tag v1.1.2`), not from developers at authoring time. Eliminates the chicken-and-egg problem.
2. **Simplified changelog.yml**: Pure manifest (order + optional config). No hashes, no tags. Hashes computed at runtime from files.
3. **One mode**: Remove plain vs change-set distinction. One unified model.
4. **Folders for organization only**: Migraine scans recursively. Directory structure is visual grouping, not semantic.
5. **Name-based reconcile**: Migrations tracked by name, not by position. Late-arriving migrations from parallel branches are applied correctly.
6. **Unified `apply` command**: Handles both forward (apply) and backward (rollback) based on `--tag` comparison.

## Data Model

### changelog.yml (manifest)

```yaml
revisions:
  - name: 20260220120000_create_users
  - name: 20260221150000_add_orders
  - name: 20260222090000_add_email
    transactional:
      up: true      # default: true
      down: false   # default: true
```

- Order of entries = order of application
- No hashes (computed at runtime from files)
- No tags (assigned at deploy time, stored in DB)
- `transactional.up` and `transactional.down` default to `true`

### Migration files (recursive scan)

```
migrations/
  users/
    20260220120000_create_users.up.sql
    20260220120000_create_users.down.sql
  orders/
    20260221150000_add_orders.up.sql
    20260221150000_add_orders.down.sql
  payments/
    20260222090000_add_email.up.sql
    20260222090000_add_email.down.sql
```

Folders are ignored by migraine. Files matched by name to changelog.yml entries.

### Database table: migraine_revisions

| Column | Type | Description |
|--------|------|-------------|
| name | text | Migration name (PK) |
| checksum | text | h1:... hash of applied file |
| tag | text | Deploy tag (e.g., v1.1.2) |
| applied_at | timestamptz | When migration was applied |
| deleted_at | timestamptz | Soft-delete on rollback (nullable) |

`deleted_at` enables audit trail: you can see full history of applies and rollbacks.

### Domain types

```go
type Migration struct {
    Name          string
    Transactional TxConfig
}

type TxConfig struct {
    Up   bool // default: true
    Down bool // default: true
}

type Revision struct {
    Name      string
    Checksum  string
    Tag       string
    AppliedAt time.Time
    DeletedAt *time.Time
}
```

## CLI Commands

```
migraine init                           # create tracking table + config
migraine create <name>                  # create files + append to changelog.yml
migraine apply [--tag TAG] [--yes]      # apply OR rollback (single command)
migraine diff                           # show what would happen
migraine lint                           # SQL linting (unchanged)
migraine migrate <source>              # import from goose/golang-migrate/atlas
```

### `apply` behavior

- `migraine apply --tag v1.1.2 --yes` -- applies all pending migrations, stamps with tag v1.1.2
- `migraine apply --tag v1.1.1 --yes` -- if current state > v1.1.1, rolls back migrations tagged > v1.1.1
- `migraine apply --yes` -- no tag, applies all pending (for dev/local use)
- `migraine apply` -- interactive confirmation

### Removed commands

- `up` (deprecated, replaced by `apply`)
- `down` (deprecated, replaced by `apply`)
- `rollout undo` (replaced by `apply --tag`)

## Reconcile Logic

```
1. Read changelog.yml (migration order)
2. Scan migrations/ recursively (folders ignored)
3. Validate: all changelog entries have files? No orphan files?
4. Compute file hashes at runtime
5. Read DB: which migrations are applied (deleted_at IS NULL)?
6. If --tag provided:
   a. Compare tag with current max tag in DB (semver comparison)
   b. tag > current: apply pending migrations, stamp with tag
   c. tag < current: soft-delete migrations tagged > target tag (run .down.sql)
   d. tag == current: no-op
7. If no --tag: apply all pending migrations
8. Integrity check: file hashes vs DB hashes for applied migrations
```

## What Gets Removed

| Component | Reason | ~LOC |
|-----------|--------|------|
| `internal/app/updown.go` | Replaced by usecases | ~290 |
| `internal/datastruct/` package | Duplicates domains | ~200 |
| `strategy` abstraction | Dead code | ~20 |
| `mode` (plain vs change-set) | One unified model | ~200 |
| `changelog.lock` parser | Only changelog.yml | ~200 |
| 12 duplicate Option patterns | One shared package | ~60 |
| `FileExecutor` wrapper | Unnecessary abstraction | ~100 |
| deprecated `up`/`down` commands | Replaced by `apply` | ~100 |
| `rollout undo` command | Replaced by `apply --tag` | ~50 |
| **Total** | | **~1220** |

## What Gets Added/Changed

| Change | Description |
|--------|-------------|
| `--tag` flag on `apply` | Deploy-time tagging |
| `deleted_at` column | Soft-delete for rollback audit |
| `tag` column | Deploy tag storage |
| Recursive migration scan | Folders as visual organization |
| Simplified changelog.yml | Names + order only, no hashes/tags |
| Name-based reconcile | Compare by name, not position |
| Runtime hash computation | Hashes computed from files at apply time |
| Independent tx control | `transactional.up` / `transactional.down` |

## What Stays Unchanged

- **Lint package** (`pkg/lint/`): Already a separate module, works well
- **Migrate command**: Import from goose/golang-migrate/atlas (extended)
- **Transaction handling**: `WithTx` pattern in repository layer
- **Connection management**: pgx pool abstraction
- **Config**: `migraine.yaml` via viper (simplified, no `mode`/`strategy` fields)

## Migration Path for Existing Users

1. Run `migraine migrate-config` to convert old `changelog.yml` (with tags) to new format
2. DB schema migration: add `tag`, `deleted_at` columns; backfill `tag` from existing changeset data
3. Remove `mode` and `strategy` from `migraine.yaml`

## Parallel Development Workflow

1. Dev A creates `20260222090000_add_email` on branch-a
2. Dev B creates `20260222091500_add_phone` on branch-b
3. Both append to changelog.yml
4. Git merge creates conflict in changelog.yml (both added at end)
5. Developer resolves: decides order
6. CI builds image with both migrations
7. Deploy applies both in changelog.yml order

## Deploy Flow (Kubernetes/Helm)

```yaml
# migration-job.yaml
containers:
  - name: migrate
    image: ghcr.io/thegorangers/migraine:alpine
    args:
      - apply
      - --tag
      - "{{ .Values.image.tag }}"  # tag from Helm
      - --yes
    env:
      - name: MIGRAINE_DSN
        valueFrom: ...
```

Rollback = redeploy old image tag. Helm passes old tag to migraine. Migraine auto-detects direction and rolls back.
