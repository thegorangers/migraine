# Migraine production contract

This page publishes the production guarantees of `migraine` at commit
`e84dcea` and links each guarantee to the automated tests and user guides that
back it. It complements the detailed failure semantics in
[Guarantees and Failure Semantics](guarantees.md).

## Supported scope and non-goals

- **Database:** PostgreSQL only.
- **Preserved prefix:** forward migrations run sequentially in `changelog.yml`
  order; a failure on revision 4 of 6 leaves revisions 1–3 applied and
  recorded. There is no automatic rollback of the whole set.
- **No exactly-once non-transactional SQL:** unwrapped statements (for example
  `CREATE INDEX CONCURRENTLY`) are journaled in `migraine_repair_operations`
  before execution. A crash or ambiguous failure blocks subsequent `apply`
  runs until a human inspects the database and runs `migraine repair resolve`.
- **No zero-downtime or backup replacement:** lock-heavy DDL and destructive
  rollbacks still require tested PostgreSQL backups and application-compatible
  migration design.
- **Joint Kubernetes + real PostgreSQL scenarios are pending:** the joint
  Kind/PostgreSQL end-to-end scenarios (`JOINT-*`) tracked in the workspace
  `docs/production-readiness/guarantee-matrix.md` are scheduled for Joint
  Tasks 2–5 and are **not** counted as verified here.

## Verification

From the repository root (Docker is required for `-tags=integration`):

```bash
go test -race ./...
go test -tags=integration -timeout=15m ./...
```

## Guarantee map

Every verified row below was executed on 2026-12-17 against `e84dcea`.
Commands use the same `-run` selectors as the joint guarantee matrix.

| ID | Contract | Limitations | Owner | Test command | Test name | Docs | Status |
|---|---|---|---|---|---|---|---|
| CLI-CAT-01 | `apply` never writes `changelog.yml` and rejects missing/stale hashes, unknown hash prefixes, orphan/missing files, and duplicate names before any SQL | Run `migraine fmt` before building the artifact; rollback skips forward-hash checks of the old catalogue | migraine | `go test ./internal/usecases/apply ./internal/integrity ./cmd/cli -run 'TestApplyRejectsMissingHash\|TestApplyNeverWritesTheChangelog\|TestApplyRejectsDuplicateChangelogName$\|TestInspect_HashMismatch\|TestInspect_DuplicateChangelogName\|TestCLIContracts' -count=1` + `go test -tags=integration ./internal/usecases/apply -run TestApplyRejectsDuplicateChangelogNameBeforeSQLIntegration -count=1` | `TestApplyRejectsMissingHash`, `TestApplyNeverWritesTheChangelog`, `TestApplyRejectsDuplicateChangelogName`, `TestInspect_HashMismatch`, `TestInspect_DuplicateChangelogName`, `TestCLIContracts`, `TestApplyRejectsDuplicateChangelogNameBeforeSQLIntegration` | [Apply command](commands/apply.md#strict-integrity-policy-forward-apply), [fmt](commands/fmt.md) | VERIFIED |
| CLI-TAG-02 | `--tag` wins; otherwise `version:` is read from `changelog.yml` with the same strict schema; local `diff` computes `h2` for UP and DOWN | Unknown fields or a legacy schema without `version` fail decoding | migraine | `go test ./internal/domains ./cmd/cli/apply ./internal/reconciler/states/local -run 'TestChangelogReadsVersion\|TestResolveTagFromChangelogMatchesStrictSchema\|TestGetStateUsesH2ForUpAndDown' -count=1` | `TestChangelogReadsVersion`, `TestResolveTagFromChangelogMatchesStrictSchema`, `TestGetStateUsesH2ForUpAndDown` | [Apply tag resolution](commands/apply.md#tag-resolution) | VERIFIED |
| CLI-ORD-03 | Forward runs follow `changelog.yml`; rollbacks run in reverse order; a committed prefix stays active when a later revision fails | No global automatic rollback of the migration set | migraine | `go test ./internal/reconciler/poviders/changelogtodb -run 'TestDeployScenario_FullLifecycle\|TestApply_StopsOnFirstApplyError\|TestRollback_ReversesOrder' -count=1` | `TestDeployScenario_FullLifecycle`, `TestApply_StopsOnFirstApplyError`, `TestRollback_ReversesOrder` | [Partial apply recovery](recovering_a_partial_apply.md) | VERIFIED |
| CLI-CONC-04 | Session-scoped PostgreSQL advisory lock `7392040847` serializes `apply`; a concurrent run waits and re-evaluates state | Process death releases the session lock, but an unwrapped statement may leave a repair marker | migraine | `go test -tags=integration ./internal/usecases/apply -run TestApply_ConcurrentInvocations_Serialize -count=1` | `TestApply_ConcurrentInvocations_Serialize` | [Concurrency](concurrency.md) | VERIFIED |
| CLI-ATOM-05 | Transactional UP/DOWN SQL and `migraine_revisions` bookkeeping commit in one transaction | Non-transactional revisions use the repair journal instead | migraine | `go test -tags=integration ./internal/usecases/apply ./internal/repositories/migraine -run 'TestTransactionalFailureLeavesNoRepairMarker\|TestRollbackMigrationFromFile_IsAtomic' -count=1` | `TestTransactionalFailureLeavesNoRepairMarker`, `TestRollbackMigrationFromFile_IsAtomic` | [Per-revision atomicity](commands/apply.md#per-revision-atomicity-and-partial-prefix) | VERIFIED |
| CLI-RETRY-06 | Schema initialization and baseline run only after confirmation; up-to-date `apply` writes nothing; an unresolved repair marker blocks every retry | Non-interactive CI must pass `--yes`; cancelled non-transactional SQL still needs `repair` | migraine | `go test -tags=integration ./internal/usecases/apply -run 'TestApplyCancelLeavesTrackingTablesAbsent\|TestApplyNoOpDoesNotBaselineOrWrite\|TestApplyBlocksWhenRepairRequired\|TestContextCancellationAfterCommittedRepairMarkerPreservesMarkerAndBlocksApply' -count=1` | `TestApplyCancelLeavesTrackingTablesAbsent`, `TestApplyNoOpDoesNotBaselineOrWrite`, `TestApplyBlocksWhenRepairRequired`, `TestContextCancellationAfterCommittedRepairMarkerPreservesMarkerAndBlocksApply` | [Repair runbook](repair.md) | VERIFIED |
| CLI-ROLLBACK-07 | `apply --tag` preflights all DOWN SQL before the first write: reviewed archive (`--history-dir` or `/work/history`) first, database snapshot second; mixed sources and empty/comment-only DOWN are refused | Catalogue archives do not back up table data | migraine | `go test ./internal/downsource -run 'TestResolveAll_RefusesToMixSources\|TestResolve_RejectsStatementlessSQLFromEitherSource\|TestResolve_ReadsWhatTheOperatorLeavesBehind' -count=1` + `go test -tags=integration ./internal/reconciler/states/database ./internal/usecases/apply -run 'TestRollbackMigration_PrefersTheArchivedCatalogue\|TestRollbackMigration_FallsBackToSnapshot\|TestApply_RollbackRefusesPartiallyCoveredArchive\|TestApply_RollbackWithMissingHashInOldCatalog\|TestApplyRollbackPreflightFailureSkipsSchemaWrites' -count=1` | `TestResolveAll_RefusesToMixSources`, `TestResolve_RejectsStatementlessSQLFromEitherSource`, `TestResolve_ReadsWhatTheOperatorLeavesBehind`, `TestRollbackMigration_PrefersTheArchivedCatalogue`, `TestRollbackMigration_FallsBackToSnapshot`, `TestApply_RollbackRefusesPartiallyCoveredArchive`, `TestApply_RollbackWithMissingHashInOldCatalog`, `TestApplyRollbackPreflightFailureSkipsSchemaWrites` | [Rollback and DOWN sources](commands/apply.md#rollback-and-down-sources) | VERIFIED |
| CLI-REPAIR-08 | Non-transactional UP/DOWN writes a UUID marker before SQL; `repair list` is read-only; `repair resolve` reconciles revision bookkeeping and removes the marker atomically, including after a crash post-bookkeeping | Recovery outcome requires a human check of the real schema | migraine | `go test -tags=integration ./internal/usecases/apply ./internal/repositories/migraine -run 'TestNonTransactionalApplyLeavesRepairMarkerOnAmbiguousFailure\|TestRepairMarkerSurvivesCrashAfterBookkeeping\|TestAbortRepairOperationReconcilesCommittedBookkeeping\|TestCompleteRepairOperationIsIdempotentAfterCrash' -count=1` + `go test ./internal/usecases/repair ./cmd/cli/repair -run 'TestResolve_\|TestRepair' -count=1` | `TestNonTransactionalApplyLeavesRepairMarkerOnAmbiguousFailure`, `TestRepairMarkerSurvivesCrashAfterBookkeeping`, `TestAbortRepairOperationReconcilesCommittedBookkeeping`, `TestCompleteRepairOperationIsIdempotentAfterCrash`, `TestResolve_AlreadyBookkeptCrashedRunDoesNotDuplicateRevision`, `TestResolve_UpNotCompletedAfterCommittedBookkeepingSoftDeletesActiveRevision`, `TestResolve_DownNotCompletedAfterCommittedSoftDeleteRestoresActiveRevision` | [Repair runbook](repair.md#recovery-workflow) | VERIFIED |
| CLI-SECRETS-09 | `repair list` never prints DSNs; unknown/removed commands exit `127`; SIGINT exits `130`; documented CLI examples match real commands and flags | Operator Pod log/args DSN scanning is tracked in OP-SEC-16 and JOINT-SECRETS-24 | migraine | `go test ./cmd/cli/repair ./cmd/cli -run 'TestRepairList_PrintsIDDirectionAndNameWithoutDSN\|TestCLIContracts\|TestDocsCommandExamples' -count=1` | `TestRepairList_PrintsIDDirectionAndNameWithoutDSN`, `TestCLIContracts`, `TestDocsCommandExamples` | [User guide](user_guide.md#configuration) | VERIFIED |

## Operator interaction

When deployed through `migraine-operator`, the controller runs
`migraine apply --yes -d /work/migrations [--tag <migrationTag>]` inside a
Job, mounts the validated catalogue snapshot at `/work/migrations`, and mounts
the archived catalogue of the last successful hash at `/work/history`. The CLI
then enforces the same strict integrity, rollback preflight, and repair guard
described above; the operator never auto-resolves repair markers.
