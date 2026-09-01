# Recovering a partial apply

An apply that stops partway leaves the database in a state neither the
changelog nor `migraine diff` fully describes. This page is the rehearsal of
that state, not a description of it: every command below was run against a live
PostgreSQL, and the outputs are what it printed.

## What a partial apply actually looks like

It depends entirely on whether the migration ran inside a transaction, and the
two cases need different handling.

### A transactional migration leaves nothing behind

Migrations run wrapped by default, so an interrupted one rolls back whole. With
`migraine apply` killed by `SIGKILL` — the same thing that happens when a
Kubernetes Job is deleted mid-flight — during a migration that creates a table
and then sleeps:

```
$ psql -c "SELECT tablename FROM pg_tables WHERE schemaname='public'"
 migraine_revisions
 orders
 users
```

The table the interrupted migration was creating is absent, and
`migraine_revisions` holds only the two migrations that completed. Nothing to
repair: fix whatever killed the process and run `migraine apply` again.

**One surprise worth knowing.** Killing the client does not stop the server.
PostgreSQL only notices the connection is gone when it next tries to write
back, so the backend kept executing for **84 seconds** after the process died,
and only then rolled back. During that window the migration is still running
and still holding its locks, while nothing on the Kubernetes side shows a
migration in progress. Before starting a replacement apply, check:

```sql
SELECT pid, state, left(query, 60)
FROM pg_stat_activity
WHERE datname = current_database() AND pid <> pg_backend_pid();
```

If a backend is still executing the interrupted migration, wait for it or
terminate it deliberately with `pg_terminate_backend(pid)`. Starting a second
apply alongside the first is how two migrations race.

### A non-transactional migration leaves an artefact

`CREATE INDEX CONCURRENTLY` cannot run inside a transaction, so migraine runs
those statements unwrapped — which means a failure leaves the half-built object
in place. A unique index that fails on duplicate rows leaves an **invalid**
index:

```
$ psql -c "SELECT c.relname, i.indisvalid FROM pg_class c
           JOIN pg_index i ON i.indexrelid = c.oid
           WHERE NOT i.indisvalid"
 idx_users_name_uniq | f
```

and no row in `migraine_revisions`, because the migration did not succeed.

## The trap

`migraine diff` reports the migration as pending and tells you to apply:

```
  Added (1):
    [+] 0007_unique_name
Run 'migraine apply' to synchronize all states.
```

Following that advice does not work, and — this is the part that costs time —
**the error changes**. The first failure names the real cause:

```
ERROR: could not create unique index "idx_users_name_uniq" (SQLSTATE 23505)
```

Every run after it names the leftover instead:

```
ERROR: relation "idx_users_name_uniq" already exists (SQLSTATE 42P07)
```

Whoever arrives after the first failure sees only the second message and has no
signal that duplicate data was ever involved. If you are looking at
`already exists`, read the logs of the *first* failed attempt before anything
else.

## Recovery

Four steps, in this order.

**1. Find what was left behind.**

```sql
SELECT n.nspname, c.relname
FROM pg_index i
JOIN pg_class c ON c.oid = i.indexrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE NOT i.indisvalid;
```

An invalid index is not used for queries but still costs writes, and still
occupies its name — which is what blocks the retry.

**2. Drop it.**

```sql
DROP INDEX CONCURRENTLY idx_users_name_uniq;
```

**3. Fix the cause.** The invalid index is a symptom; retrying without
addressing what failed reproduces it. For the unique-index case:

```sql
SELECT name, count(*) FROM users GROUP BY name HAVING count(*) > 1;
```

**4. Re-apply.** `migraine apply` picks up exactly where it stopped: migrations
already recorded are skipped, and only the failed one runs.

```
INFO Migration applied successfully name=0007_unique_name
```

Afterwards, both checks should be quiet:

```sql
SELECT count(*) FROM pg_index WHERE NOT indisvalid;   -- 0
```

## Reproducing this rehearsal

```sh
docker run -d --rm --name pg -e POSTGRES_USER=postgres \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=service_db \
  -p 55433:5432 postgres:15

migraine init --dsn 'postgres://postgres:postgres@localhost:55433/service_db?sslmode=disable'
migraine create -n create_users     # CREATE TABLE users (id bigserial PRIMARY KEY, name text NOT NULL)
migraine create -n slow_backfill    # CREATE TABLE ...; SELECT pg_sleep(120)
migraine fmt

# interrupt the transactional case
migraine apply --yes --tag v1.0.0 &
sleep 18 && kill -9 %1

# produce the non-transactional case
psql -c "INSERT INTO users (name) VALUES ('dup'), ('dup')"
migraine create -n unique_name      # CREATE UNIQUE INDEX CONCURRENTLY idx_users_name_uniq ON users (name)
migraine fmt && migraine apply --yes --tag v1.3.0
```

## What this rehearsal changed in the tool

Two things were found by running it rather than reading the code.

`migraine apply` could not apply a `CREATE INDEX CONCURRENTLY` migration at
all: the up path decided on transactions from the `transactional:` block and
defaulted to wrapping, so PostgreSQL rejected the statement. The decision now
reads the SQL, matching what the rollback path already did.

Multiple statements in one migration file are sent together, and PostgreSQL
wraps a multi-statement batch in an implicit transaction block regardless of
what migraine asks for. A `CONCURRENTLY` statement therefore has to be **alone
in its file**. That is a PostgreSQL property, not something migraine can
override.
