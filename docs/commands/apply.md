# `migraine apply`

Bring a PostgreSQL database in line with `changelog.yml` and its migration files.

`apply` reconciles **two** states:

1. **`changelog.yml` + the migration files it records** (desired state, strictly read-only)
2. **The database** as recorded in the `migraine_revisions` table (actual state)

`apply` **never writes `changelog.yml`**. Computing and recording hashes is
[`migraine fmt`](fmt.md)'s job in the repository; `apply` verifies that the
artifact it received is finalized and refuses to run if it is not.

## Usage

```bash
# Apply all pending migrations (reads version: from changelog.yml, or prompts)
migraine apply --yes

# Apply under an explicit deploy tag
migraine apply --tag v1.2.0 --yes

# Roll back to an earlier release tag
migraine apply --tag v1.1.0 --yes
```

Without `--yes` / `-y`, `apply` prints the plan and asks for confirmation. On a
non-interactive stdin (CI, pipes) without `--yes`, it fails fast with exit `1`
instead of silently treating a closed stdin as "no". Pressing `Ctrl+C` while
waiting at the prompt cancels with exit `130`.

## Command flow

```mermaid
flowchart TD
    START([Start apply]) --> LOCK[Acquire PostgreSQL session advisory lock]
    LOCK --> REPAIR{Unresolved repair<br/>markers?}
    REPAIR -->|Yes| BLOCKED([Stop: run migraine repair list / resolve])
    REPAIR -->|No| DIR{Database ahead<br/>of --tag?}
    DIR -->|Yes: rollback| MATCH{Catalogue matches<br/>the target release?}
    MATCH -->|No| REFUSE([Refuse: catalogue/tag mismatch])
    MATCH -->|Yes| PREFLIGHT[Resolve every DOWN migration<br/>from archive or DB snapshot]
    DIR -->|No: forward| INTEGRITY{Strict integrity check<br/>on catalogue + SQL files}
    INTEGRITY -->|Missing/stale hash, orphan,<br/>missing file, duplicate| FAIL([Stop: exit 1; nothing written])
    INTEGRITY -->|Pass| PLAN[Compute migration plan]
    PREFLIGHT --> PLAN
    PLAN --> EMPTY{Actions?}
    EMPTY -->|No| NOOP([Database is up to date; no writes])
    EMPTY -->|Yes| PROMPT{Confirm plan?}
    PROMPT -->|No / Ctrl+C| CANCEL([Cancel: schema and baseline untouched])
    PROMPT -->|Yes| PREP[Ensure tracking schema;<br/>baseline untagged rows on forward runs only]
    PREP --> LOOP[Execute revisions sequentially]
    LOOP --> NEXT{More revisions?}
    NEXT -->|Yes| LOOP
    NEXT -->|No| DONE([Success])
```

1. **Serialize per database.** Every run takes the session-scoped advisory lock
   (key `7392040847`), so two concurrent `apply` processes never run migrations
   against the same database simultaneously. A concurrent run waits for the
   lock and then re-reads state as a no-op if the winner caught up.
2. **Check the repair journal.** If a previous non-transactional UP or DOWN
   left a marker in `migraine_repair_operations`, `apply` stops before planning
   and points to [`migraine repair list` / `resolve`](../repair.md).
3. **Decide direction before writing.** If `--tag` is older than the latest
   applied tag, the run is a **rollback**. Otherwise it is a **forward apply**.
   If the target tag was never applied *and* the database holds revisions the
   catalogue does not describe, the rollback is refused rather than silently
   turning into a forward run.
4. **Forward-only integrity check.** Forward runs validate `changelog.yml`
   against the files on disk (see below). Rollbacks skip this check because
   they legitimately run with the older release's catalogue.
5. **Plan, print, and confirm.** Nothing in the database is created or changed
   before the plan is confirmed. A rollback additionally resolves and checks
   **every** DOWN migration before the first revision runs.
6. **Initialize schema and baseline after confirmation.** The tracking tables
   (`migraine_revisions`, `migraine_repair_operations`) are ensured only once
   the plan is accepted. On forward runs with `--tag`, previously untagged
   revisions are baselined to that tag so future rollbacks can anchor to them.
   Rollbacks never baseline.
7. **Execute sequentially.** Migrations run in `changelog.yml` order on the way
   up, and in reverse order on the way down.

## Strict integrity policy (forward apply)

`apply` checks the migration directory against `changelog.yml` using the strict
`ApplyPolicy` before computing a plan:

| Finding | Severity in `apply` | What to do |
|---|---|---|
| Missing (`hash.up` / `hash.down`) hash | **error** | Run `migraine fmt` before committing/building the artifact |
| Stale hash (`h2` mismatch with the file on disk) | **error** | Run `migraine fmt` if the edit was deliberate; otherwise restore the file |
| File on disk with no `changelog.yml` entry | **error** | Run `migraine fmt` to adopt the file |
| `changelog.yml` entry with no `.up.sql` on disk | **error** | Restore the file or fix the catalogue |
| Two files sharing one migration name | **error** | Rename one; names must be unique across all version subdirectories |
| Non-transactional rollback that cannot be safely replayed | warning | Add `IF EXISTS` / `IF NOT EXISTS` guards to the DOWN SQL |
| Legacy `h1` hash | warning | Convert deliberately with `migraine fmt --rehash` |

Any **error** finding aborts the run with exit code `1` and leaves
`changelog.yml` untouched. There is no `--force` flag on `apply`.

### Transactionality

- A revision runs inside a transaction by default.
- An explicit `transactional: {up: ..., down: ...}` block in `changelog.yml`
  wins over detection.
- Otherwise the SQL itself decides: statements PostgreSQL cannot run inside a
  transaction (such as `CREATE INDEX CONCURRENTLY` or `DROP INDEX CONCURRENTLY`)
  run unwrapped. A `CONCURRENTLY` statement must be the **only** statement in
  its `.sql` file, because PostgreSQL wraps multi-statement batches in an
  implicit transaction regardless of client settings.

## Per-revision atomicity and partial prefix

- **Transactional revision:** the UP (or DOWN) SQL and its
  `migraine_revisions` insert/soft-delete commit in a single transaction. If
  either fails, both roll back and no repair marker is left behind.
- **Non-transactional revision:** a marker is committed to
  `migraine_repair_operations` before the SQL starts and removed after the
  revision bookkeeping succeeds. A failure or cancellation leaves the marker
  behind so the next run stops for explicit repair rather than risking a blind
  replay.
- **Applied prefix is kept.** Revisions are applied one at a time. If revision
  4 of 6 fails, revisions 1–3 remain applied and recorded; migraine does **not**
  automatically roll back the whole set. Fix the cause (or follow
  [Repair](../repair.md)) and re-run `apply` — completed revisions are skipped.

## Rollback and DOWN sources

Rollback is triggered by running `apply --tag <older-tag>`. Down SQL is chosen
per migration, with the whole rollback set verified up front:

1. **Reviewed archive (`history`)** — `<history-dir>/<name>.down.sql` (searched
   recursively, default `--history-dir /work/history`, where the operator mounts
   the unpacked archive of the applied release).
2. **Database snapshot (`snapshot`)** — the `down_sql` column stored in
   `migraine_revisions` when the migration was originally applied.

Preflight rules:

- The catalogue must belong to the release being rolled back **to**; a newer
  catalogue that contains unapplied migrations is refused.
- Every DOWN SQL is resolved **before the first revision changes**, so a
  partially covered archive fails with nothing executed.
- Empty and comment-only DOWN migrations are **never** treated as a valid
  rollback: preflight fails rather than retiring the revision row while
  leaving the schema untouched.
- Mixing sources in one rollback (part archive, part snapshot — the signature
  of a pruned archive) is refused unless `--allow-mixed-rollback-sources` is
  passed explicitly.
- The chosen source (`history` or `snapshot`) is logged at `INFO` for each
  rolled-back migration.

## Flags

| Flag | Default | Description |
|---|---|---|
| `-d, --dir` | `migrations` | Directory containing migration files and `changelog.yml` |
| `--changelog` | `changelog.yml` | Changelog file name inside `--dir` |
| `--tag` | `version:` from `changelog.yml` | Deploy tag for this run; rolling back to an older tag triggers rollback |
| `-y, --yes` | `false` | Skip the confirmation prompt (required for non-interactive CI) |
| `--history-dir` | `/work/history` | Unpacked archive of the applied catalogue, preferred source for DOWN SQL |
| `--allow-mixed-rollback-sources` | `false` | Permit a rollback to mix archive files and database snapshots |
| `--dsn` | `""` | PostgreSQL connection string (also `MIGRAINE_DSN` or `dsn:` in config) |
| `-c, --config` | `migraine.yaml` | Config file path (also `MIGRAINE_CONFIG`) |

### Tag resolution

1. `--tag <version>` — explicit flag (highest priority).
2. `version:` in `changelog.yml` — automatic fallback, parsed with the same
   strict schema as the rest of the catalogue.
3. Empty — forward migrations still apply, but remain untagged unless later
   baselined, so rollback cannot anchor to them.

When running via migraine-operator, the operator passes `--tag` from the
release's migration tag key.

## Examples

```bash
# Apply all pending migrations using the version: field in changelog.yml
migraine apply --yes

# Apply with an explicit deploy tag
migraine apply --tag v1.2.0 --yes

# Roll back to v1.1.0 (requires the v1.1.0 catalogue and resolvable DOWN SQL)
migraine apply --tag v1.1.0 --yes -d ./migrations

# Inspect differences without changing anything
migraine diff
```

## Configuration file

```yaml
dsn: "postgres://user:pass@localhost:5432/db?sslmode=disable"
dir: "./migrations"
tag: "v1.2.0"
yes: true
history-dir: "/work/history"
```

Precedence is **CLI flags → `MIGRAINE_*` environment variables → YAML config**.
Only `source: file` (the default) is supported.

## PostgreSQL limits

- Migraine supports **PostgreSQL only**.
- Multiple statements in one migration file are sent as one batch; PostgreSQL
  wraps multi-statement batches in an implicit transaction, so non-transactional
  statements such as `CONCURRENTLY` must be alone in their file.
- Killing the `apply` client does not instantly stop a running backend on the
  server; check `pg_stat_activity` before starting a replacement run. See
  [Recovering a partial apply](../recovering_a_partial_apply.md).
- Migraine does not guarantee zero-downtime schema changes (e.g. blocking table
  rewrites or incompatible column drops) and does not replace backups.

## Related

- [Production guarantees](../guarantees.md)
- [Repairing non-transactional migrations](../repair.md)
- [Concurrency and advisory locks](../concurrency.md)
- [`migraine fmt`](fmt.md)
