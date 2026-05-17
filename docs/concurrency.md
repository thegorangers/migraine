# Concurrency model

`migraine apply` serializes concurrent invocations against the same database
via a session-scoped PostgreSQL advisory lock with key `7392040847`.

The key is an **arbitrary constant** chosen once for this project — it is not
derived from a hash of any string. If it collides with another tool's advisory
lock usage in your database, file an issue and we'll consider relocating it.

## Behavior

When two `migraine apply` processes start at roughly the same time:

1. The first to call `pg_advisory_lock(7392040847)` (the "winner") proceeds
   through the changelog-to-database reconcile and applies any pending
   migrations.
2. The second process (the "loser") **blocks** on the same lock call until
   the winner finishes. This is a blocking lock — not a try-lock — so the
   loser does not error out.
3. Once the winner releases the lock, the loser unblocks, re-reads the
   changelog, finds the migrations already applied, and exits cleanly with
   "Database is already up to date" via the existing skip-if-unchanged
   reconciler path.

This matches the design contract "concurrent apply is a no-op for the loser".

## Auditing conflicts

To see who currently holds the apply lock:

```sql
SELECT pid, granted, classid, objid
FROM pg_locks
WHERE locktype = 'advisory'
  AND objid = 7392040847;
```

The lock is held on a pinned connection from the pool for the entire duration
of `apply.Execute()`. It is explicitly released via `pg_advisory_unlock(...)`
before the connection returns to the pool, rather than relying on pool
internals (puddle's connection recycling) for lock teardown — so the lock
is dropped even if the underlying TCP session is later reused.

If the lock key `7392040847` conflicts with another tool in your environment,
file an issue — we'll consider relocating it.

## What is NOT serialized

- The `syncLocalToChangelog` step (filesystem → `changelog.yml`) runs
  **before** the lock is taken. Two concurrent invocations writing to the
  same `changelog.yml` on the same filesystem is not protected by the DB
  lock. In practice this is rarely a problem — CI runs typically have a
  single writer producing the changelog before deploy.
- Locks are per-database. Two `migraine apply` invocations against
  different databases never block each other.

## What happens if the process dies while holding the lock

PostgreSQL releases all session-scoped advisory locks when the backing
TCP session terminates. If a `migraine apply` process is killed (SIGKILL,
panic, network drop) while holding the lock, PG drops it within a few
seconds of detecting the broken connection. Subsequent `migraine apply`
invocations proceed normally. No manual cleanup required.

## Implementation reference

- Lock acquisition: `internal/repositories/migraine/migraine.go::AcquireApplySessionLock`
- Wire-in: `internal/usecases/apply/apply.go::Execute`
- Test: `internal/usecases/apply/concurrent_test.go` (build tag `integration`,
  testcontainers-based)
