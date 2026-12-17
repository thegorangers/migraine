# Production Guarantees and Failure Semantics

This page defines what `migraine` guarantees during production migrations, what
it deliberately does **not** guarantee, and how each guarantee behaves when
something goes wrong. It is the user-facing contract behind the automated
unit, subprocess, and PostgreSQL integration tests.

## Scope and non-goals

- **Supported database:** PostgreSQL only.
- **Applied prefix is preserved.** Migrations run sequentially. If a set of six
  migrations fails on the fourth, the first three stay applied. There is no
  global automatic rollback of the set.
- **No exactly-once promise for non-transactional SQL.** Statements such as
  `CREATE INDEX CONCURRENTLY` cannot join a transaction. Migraine detects the
  danger, journals the operation, and blocks blind retries, but recovery
  requires a human to confirm what actually committed.
- **No zero-downtime guarantee.** Table rewrites, long lock holds, or breaking
  changes to live application queries are not made safe automatically.
- **Not a backup replacement.** Keep tested PostgreSQL backups and a restore
  procedure.

## Guarantee matrix

| Area | Contract | On failure / how to recover | Verified by |
|---|---|---|---|
| **Catalogue integrity** | `apply` is read-only for `changelog.yml`. Forward runs require every recorded hash to match the file under a supported prefix (`h2`, or legacy `h1`), an entry for every file, a file for every entry, and unique names across all version subdirectories. New and recomputed hashes use `h2`; a valid `h1` entry is accepted until an explicit `migraine fmt --rehash`. | Missing or stale hashes, orphan files, missing files, or duplicate names stop the run with exit `1` before planning. Run `migraine fmt` in the repo before building the artifact. | `TestApplyRejectsMissingHash`, `TestApplyNeverWritesTheChangelog`, CLI subprocess strict-hash test |
| **Tag fallback** | `--tag` takes precedence; otherwise `version:` is read from `changelog.yml` with the same strict schema. | A malformed or unknown field fails strict decoding rather than yielding a partial deploy tag. | `TestChangelogReadsVersion`, `TestResolveTagFromChangelogMatchesStrictSchema` |
| **Ordering** | Forward migrations follow `changelog.yml` order; rollbacks execute the newer-than-target set in reverse order. | A failed revision halts the sequence immediately. | `internal/usecases/apply` integration tests |
| **Per-revision atomicity** | For transactional revisions, the SQL and the `migraine_revisions` insert/soft-delete commit in one transaction. | Any error rolls back both the SQL and the bookkeeping, leaving no repair marker. | `internal/repositories/migraine/rollback_atomic_test.go`, `TestTransactionalFailureLeavesNoRepairMarker` |
| **Partial prefix** | Revisions committed before a later failure remain active and recorded. | Fix the failing migration or recover with `repair`, then re-run `apply`; completed revisions are skipped. | `internal/usecases/apply/mode_test.go`, `internal/usecases/apply/repair_required_test.go` |
| **Non-transactional failure detection** | Before running unwrapped SQL, migraine commits a marker to `migraine_repair_operations`; it is deleted after bookkeeping succeeds. | A crash, cancellation, or error leaves the marker. Subsequent `apply` runs refuse to plan until `migraine repair resolve` reconciles it. | `TestApplyBlocksWhenRepairRequired`, `TestNonTransactionalApplyLeavesRepairMarkerOnAmbiguousFailure`, `TestRepairMarkerSurvivesCrashAfterBookkeeping` |
| **Confirmation before writes** | Schema initialization and forward baseline tagging run only after the plan is confirmed. Rollbacks never baseline. | Declining the prompt or pressing `Ctrl+C` (exit `130`) leaves the database without `migraine_revisions` and with the baseline untouched. | `TestCancelDoesNotInitializeOrBaseline`, `TestAcceptInitializesThenBaselinesThenApplies`, CLI SIGINT test |
| **Re-run / idempotency** | Running `apply` on an up-to-date database is a no-op with no writes. `repair resolve` reconciles bookkeeping in one transaction for both outcomes. | Re-running `repair resolve --outcome completed` removes the leftover marker without inserting a duplicate revision; `--outcome not-completed` after manually undoing committed SQL soft-deletes a stale active UP revision or reactivates a soft-deleted DOWN revision. | `TestResolve_AlreadyBookkeptCrashedRunDoesNotDuplicateRevision`, `TestAbortRepairOperationReconcilesCommittedBookkeeping` |
| **Concurrency** | A session-scoped PostgreSQL advisory lock (`7392040847`) serializes `apply` per database. | A second `apply` waits for the first to finish, then re-evaluates state instead of racing it. | `internal/usecases/apply/concurrent_test.go` |
| **Rollback preflight** | The catalogue must match the target tag, and every DOWN migration must resolve before the first change: reviewed archive (`--history-dir`) first, database snapshot second. | Unknown tags on an ahead database, catalogue/tag mismatches, partially covered archives (without `--allow-mixed-rollback-sources`), or missing/empty/comment-only DOWN SQL abort before anything executes. | `internal/downsource/downsource_test.go`, `internal/reconciler/states/database/rollback_source_test.go` |
| **Empty / comment-only DOWN** | Text with no executable statements is never a valid rollback. | Refused during preflight so the revision is not retired while the schema stays unchanged. | `internal/downsource`, `internal/usecases/apply` unit tests |
| **Configuration** | CLI flags → `MIGRAINE_*` environment (nested keys with `_`) → YAML (`migraine.yaml` / `migraine.yml`). `--source` accepts only `file`. | Unsupported sources or invalid severity values return an explicit error instead of silently falling back. | `TestConfigPrecedence`, `TestExplicitConfigPath`, `TestImplicitConfigDiscovery`, `TestUnsupportedSourceFails` |
| **Secrets** | DSNs are passed via flags, environment, or config and are never printed in command output or repair listings. | — | `cmd/cli/repair/repair_test.go`, CLI subprocess tests |

## Hash algorithm (`h2`)

`h2` is SHA-256 over the **raw bytes** of a `.sql` file, stored as `h2:<base64>`.
It supersedes `h1`, which stripped whitespace bytes (colliding `'read only'`
with `'readonly'`) and mangled multi-byte UTF-8. Every recorded hash is verified
with the algorithm named by its prefix, so existing `h1` catalogues still verify.
Use `migraine fmt --rehash` as a deliberate migration when convenient; ordinary
`migraine fmt` writes `h2` for all new or updated hashes.

## CLI exit codes

| Code | Meaning |
|---|---|
| `0` | Success (including a no-op apply, a clean `fmt --check`, or a declined `repair resolve` confirmation) |
| `1` | Command or integrity failure (bad usage, missing/stale hash, unreachable database, SQL error, unresolved repair marker, failed rollback preflight) |
| `10` | `migraine fmt --check`: unknown hashes or unrecorded files need `migraine fmt` |
| `11` | `migraine fmt --check`: a finalised migration's hash would be recomputed |
| `12` | `migraine fmt --check`: a `changelog.yml` entry has no `.up.sql` on disk |
| `127` | Unknown command (e.g. removed/unsupported `up`, `down`, `rollout undo`) |
| `130` | Cancelled by `SIGINT` / `Ctrl+C` |

## Recovery entry points

- Forward integrity errors → run `migraine fmt`, review any `RECOMPUTED for
  finalised migrations` output, and commit.
- Unresolved non-transactional marker → follow the [Repair runbook](repair.md).
- Interrupted `CONCURRENTLY` index or killed client → see
  [Recovering a partial apply](recovering_a_partial_apply.md).
