# Migration policy linters

Since v0.4.0, migraine ships three optional **policy linters** that enforce
semantic invariants about migration content — distinct from the
SQLFluff-style style/whitespace rules (`layout.*`).

## Opt-in semantics

Policies are **not enabled by default**. Two ways to enable them:

```bash
# Force-enable all three policy linters wholesale
migraine lint --strict --dir migrations
```

Or via config:

```yaml
linters:
  policy.no_dml: {}
  policy.no_triggers: {}
  policy.no_stored_routines: {}
```

Per-rule opt-in lets projects with mixed conventions enable only what they
need. `--strict` is for projects that adopt all three at once (the common
case for projects following the "DDL-only migrations, business logic in
application code" convention).

## The three rules

### PG01 — `policy.no_dml`

**Forbids:** `INSERT` / `UPDATE` / `DELETE` / `MERGE` / `COPY ... FROM`.
`COPY ... TO` (read-only export) is allowed. CTE-nested DML
(`WITH q AS (INSERT ... RETURNING ...) SELECT ...`) and `EXPLAIN`-wrapped
DML are caught by the AST walker.

**Why:** migrations are *replayable* by definition — replaying a migration
on a fresh database should produce the same schema and the same data
shape. DML in migrations couples deployment to data state:

- `INSERT` for seed data: on replay the inserts run again, either failing
  on unique constraints or duplicating rows depending on how it was written.
- `UPDATE` for backfills: on replay the update either runs against the
  fresh-DB defaults (no-op) or against already-backfilled data (double
  application).
- `DELETE` is not reversible; `*.down.sql` cannot recover deleted rows.
- `MERGE` is `INSERT` / `UPDATE` / `DELETE` in one statement; same problems.
- `COPY ... FROM` is bulk-INSERT; same problems plus implicit dependency
  on a file path or stdin pipe.

**Where data manipulation belongs:** an idempotent seed step (e.g. an
application-level `seed` subcommand run on deploy) for bootstrap data,
or a one-shot admin/ops command for prod data fixes. Both should pull
data from known sources (config, secrets) into a known target state,
and both should be safe to re-run.

### PG02 — `policy.no_triggers`

**Forbids:** `CREATE TRIGGER`, `CREATE CONSTRAINT TRIGGER`. `CREATE EVENT
TRIGGER` is out of scope for v0.4.0 (add when there's a concrete use
case).

**Why:** triggers are invisible to readers of the application code:

- Code reviewers see Go usecase logic; they don't see DB triggers firing
  alongside their `INSERT`s.
- Tests against a mocked or fresh database may not have the triggers
  installed, so behavior diverges between test and prod.
- Triggers fire on every replay, so test suites that replay migrations
  hit "trigger already exists" or worse.
- Trigger logic is hard to test in isolation — it requires a live DB
  session simulating the firing condition.

**Where invariants belong:** in usecase-layer code at the application
boundary, optionally backed by a periodic reconciler goroutine for
defense-in-depth.

### PG03 — `policy.no_stored_routines`

**Forbids:** `CREATE FUNCTION`, `CREATE PROCEDURE` (any return type, any
language — including `RETURNS trigger`).

**Why:** stored functions and procedures have the same downsides as
triggers (invisibility, hard testability, version drift between
environments) plus one extra:

**The CREATE FUNCTION body loophole.** A function body inside `$$...$$`
is opaque to the AST walker. PG01 (no_dml) cannot see DML inside a
function body — the parser sees the body as a single text token. So a
function like:

```sql
CREATE FUNCTION sneak() RETURNS void AS $$
    INSERT INTO secrets VALUES (...);
$$ LANGUAGE sql;
```

passes PG01 trivially. PG03 catches the `CREATE FUNCTION` declaration
itself, regardless of the body.

**Where business logic belongs:** in Go usecases. If you genuinely need
SQL functions for performance (e.g. a complex aggregation that's
expensive to round-trip), that's a real conversation worth having
explicitly per-project; it's not the kind of decision that should slip
in via a migration.

## Cooperation between the rules

The three rules cover overlapping concerns deliberately:

| Concern | PG01 | PG02 | PG03 |
|---|---|---|---|
| DML in top-level migration | ✓ | | |
| DML inside CTE / EXPLAIN | ✓ | | |
| DML inside function body | | | ✓ (via function declaration) |
| Trigger declaration | | ✓ | |
| Trigger function (`RETURNS trigger`) | | | ✓ |

Enabling all three (or `--strict`) is the recommended baseline for
projects following "DDL-only migrations".

## Rule code stability

Rule keys (`policy.no_dml`, `policy.no_triggers`, `policy.no_stored_routines`)
and their numeric codes (PG01/PG02/PG03) are **stable** across migraine
v0.x, v1.x, and v2.x releases. Renaming or renumbering them would invalidate user
configs, so any future change goes through a deprecation cycle:

1. New name accepted as alias for the old name for one minor version.
2. Old name emits a deprecation warning in lint output for one more
   minor version.
3. Old name removed in a major bump.

Same promise applies to new policy rules added later — once shipped,
the key + code is permanent.

## Known gaps

- `CREATE EVENT TRIGGER` — separate grammar rule, not yet covered. Open
  an issue if you hit this in practice.
- Cross-schema DML via dynamic SQL (`EXECUTE format('INSERT INTO ...')`)
  — the dynamic SQL is a string literal, opaque to the AST walker. PG03
  catches the surrounding `CREATE FUNCTION` if used; standalone
  `EXECUTE` is rare in migrations.
- `DO $$ ... $$` anonymous blocks — same body opaqueness. Add a rule if
  this pattern shows up in practice.
