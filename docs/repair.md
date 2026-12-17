# Repairing a non-transactional migration

`migraine repair` reconciles migraine's revision tracking after a
**non-transactional** UP migration or DOWN rollback failed or was interrupted.
It does not run or undo application SQL for you — you confirm what the database
actually looks like, and `repair` aligns the bookkeeping atomically.

## Why a repair is required

Statements such as `CREATE INDEX CONCURRENTLY` and `DROP INDEX CONCURRENTLY`
cannot run inside a transaction. Because their SQL and revision bookkeeping
cannot commit together, migraine writes a marker to
`migraine_repair_operations` **before** executing the SQL and deletes the
marker only after the bookkeeping succeeds.

If the process crashes, loses its connection, or receives an error in between,
the marker stays behind. Any subsequent `migraine apply` stops with:

```
database has 1 unresolved repair operation(s) (first: up 0007_unique_name, id <uuid>);
inspect them with 'migraine repair list' and reconcile with 'migraine repair resolve' before applying
```

This guard prevents the classic partial-apply trap: the first attempt failed on
duplicate rows (`SQLSTATE 23505`), leaving an invalid index behind, and every
blind retry fails with a misleading `relation "idx_users_name_uniq" already exists`.

## Recovery workflow

### 1. Make sure no orphaned backend is still running

Killing the `migraine` client (or deleting a Kubernetes Job) does not
immediately stop PostgreSQL from executing the current statement. Check for an
active backend before running anything new:

```sql
SELECT pid, state, left(query, 80)
FROM pg_stat_activity
WHERE datname = current_database() AND pid <> pg_backend_pid();
```

Wait for it to finish or terminate it deliberately (`SELECT pg_terminate_backend(pid)`).

### 2. List unresolved repair operations

```bash
migraine repair list --dsn "postgres://user:pass@localhost:5432/mydb?sslmode=disable"
```

Example output:

```
ID                                    DIRECTION  NAME               TAG      CREATED AT
3f6c8d2e-...                          up         0007_unique_name   v1.3.0   2026-12-17T08:15:04Z
```

`repair list` is read-only and never prints the DSN. If the journal is empty,
it prints `No unresolved repair operations.`

### 3. Inspect the database and fix the underlying cause

Check whether the non-transactional statement actually took effect:

- **Invalid or leftover index** (e.g. `CREATE INDEX CONCURRENTLY` failed on
  duplicates):

  ```sql
  SELECT c.relname, i.indisvalid
  FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
  WHERE NOT i.indisvalid;
  ```

- **Dropped index** (for a failed `DROP INDEX CONCURRENTLY`): check
  `pg_class` / `pg_indexes` to confirm whether the index is gone.
- **Half-built table or column** from any explicitly unwrapped migration:
  inspect the schema directly.

Fix the root cause (for example, remove duplicate rows before retrying a unique
index) and, if you intend to mark the attempt as `not-completed`, clean up the
leftover object first (`DROP INDEX CONCURRENTLY idx_users_name_uniq;`).

### 4. Resolve the marker by UUID

```bash
# The SQL committed (or its effects are fully in place): record the bookkeeping
migraine repair resolve --id 3f6c8d2e-... --outcome completed

# The SQL did not take effect (or was manually undone): just clear the marker
migraine repair resolve --id 3f6c8d2e-... --outcome not-completed
```

Before changing anything, `resolve` prints the exact planned revision change
and asks `Apply this repair resolution? [y/N]:`. Pass `--yes` for non-interactive
automation. Resolving by migration name is intentionally unsupported — the
UUID identifies the exact attempt.

| Direction | `--outcome completed` | `--outcome not-completed` |
|---|---|---|
| `up` | Inserts the active revision using the marker's saved checksum and `down_sql`, then deletes the marker — in one transaction. If the crashed run already recorded that revision, only the marker is deleted. | Soft-deletes any active revision for that name (for example after a crash following committed bookkeeping whose SQL you manually undid), then deletes the marker — in one transaction. With no active revision, only the marker is deleted. |
| `down` | Soft-deletes the active revision (`deleted_at`), then deletes the marker — in one transaction. | Reactivates the most recent soft-deleted revision with its original tag, checksum, `down_sql` and `created_at` (if the crashed run had committed the soft-delete and you manually restored the database object), then deletes the marker — in one transaction. If the revision is still active, only the marker is deleted. |

Unknown UUIDs, invalid `--outcome` values, or a declined confirmation make no
changes. Manual edits to `migraine_revisions` or `migraine_repair_operations`
are not a supported recovery procedure.

### 5. Re-run `migraine apply`

Once no markers remain, `apply` runs normally again. Revisions recorded in
earlier runs are skipped, and the repaired migration is applied (or skipped,
if you resolved it as `completed`).

## Further reading

- [Production guarantees and exit codes](guarantees.md)
- [Recovering a partial apply — live PostgreSQL rehearsal](recovering_a_partial_apply.md)
- [`migraine apply` reference](commands/apply.md)
