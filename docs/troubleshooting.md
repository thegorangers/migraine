# Troubleshooting and recovery runbook

## `apply` stops on missing or mismatched hashes

`apply` is strict and read-only. If it reports an unfilled `h2` hash, a hash
that disagrees with the SQL file, an unrecorded file, or a missing file:

1. Run `migraine fmt` in the repository to fill missing hashes and adopt
   unrecorded files.
2. Read the output. If it prints `RECOMPUTED for finalised migrations`,
   **stop and tell a human**: a file that may already have been applied to an
   environment was edited. Write a new migration instead.
3. Re-run `migraine lint` and commit the finalized `changelog.yml`.

Never edit hashes in `changelog.yml` by hand, and never run `apply` against
an unfinalized catalogue in production.

## `diff` or `apply` prompts for a DSN / fails in CI

`migraine diff` interactively prompts for the DSN when none is supplied on
the command line or in the environment. Non-interactive `apply` without
`--yes` also fails fast rather than hanging.

Pass the connection string explicitly in automation:

```bash
export MIGRAINE_DSN="postgres://user:pass@db:5432/mydb?sslmode=require"
migraine diff
migraine apply --yes --tag v1.4.0
```

> **Plaintext config warning:** `migraine init --dsn "postgres://..."` writes
> the DSN — including the password — to `migraine.yaml`. Do not commit that
> file; prefer `MIGRAINE_DSN` or your CI secret store in shared repositories.

## Partial apply after a non-transactional migration (`CONCURRENTLY`)

Transactional revisions roll back automatically on error. A migration marked
non-transactional cannot join a transaction: if it fails or the process is
killed mid-statement, the completed prefix stays applied and Migraine writes a
durable marker to `migraine_repair_operations`. The next `apply` refuses to
guess whether the interrupted change took effect.

1. Inspect the marker and its saved diagnostic:
   ```bash
   migraine repair list
   ```
2. Check the actual database schema (for example, whether a concurrently built
   index exists and is valid).
3. Reconcile the tracking state with the confirmed outcome (prints the exact
   revision change and asks for confirmation):
   ```bash
   migraine repair resolve --id <uuid> --outcome completed
   # or, if the SQL change did not take effect:
   migraine repair resolve --id <uuid> --outcome not-completed
   ```
4. Re-run `migraine apply --yes --tag <tag>`. If a crash already wrote the
   revision row before dying, resolving again only removes the leftover marker.

Full details and confirmation semantics are in [repair.md](repair.md).
Never delete rows from `migraine_repair_operations` or `migraine_revisions`
by hand, and confirm a restorable PostgreSQL backup before retrying.

## Rollback is refused (missing/empty DOWN or mixed sources)

- An empty or comment-only `.down.sql` is rejected before the first change.
  Write real reverse SQL and run `migraine fmt`.
- By default Migraine takes the entire rollback set from the reviewed
  `--history-dir` archive (falling back to the DB snapshot only when no
  archive is present). Mixing archive and DB-snapshot DOWN migrations in one
  rollback is refused unless `--allow-mixed-rollback-sources` is passed
  explicitly.
- Re-running the same CI deploy job with unchanged inputs in the Kubernetes
  Operator is a no-op unless `spec.deployIdFrom` supplies a fresh per-run
  nonce. See the Operator's
  [rollback-retry safety](https://github.com/thegorangers/migraine-operator#rollback-retry-safety).

## Database is up to date, or a lock is held

- A second concurrent `apply` waits on a PostgreSQL advisory lock rather than
  running in parallel. Check `pg_stat_activity` if a previous client left a
  session open.
- Once all revisions for the target tag are recorded, `apply` exits 0 with
  `Database is already up to date` and makes no writes.
