# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [v0.3.2] - 2026-04-27

### Fixed

- `Changelog.ReadFrom` now uses `yaml.Decoder.KnownFields(true)` and rejects revisions with empty `name`. The previous lenient decode silently dropped unknown YAML keys (e.g. the deprecated `id:` and `h1:` schema), parsing every revision as `Migration{Name: ""}`. The reconciler then collided every empty-name revision into a single map slot in `Changelog.Difference` and re-added the real files alongside, producing a doubled migration plan that aborted apply on `file .up.sql not found`. Errors now surface at the changelog parse boundary with a hint pointing at the current `name + hash{up, down}` schema.

## [v0.3.1] - 2026-04-12

### Fixed

- `local.StateProvider.GetState` now computes h1 hashes for each migration file. Previously it returned migrations with `Hash=nil`, which caused the local→changelog reconciler to treat every migration as modified and overwrite `changelog.yml` with hash-less entries. The subsequent changelog→database apply then recorded new revisions with an empty `checksum` column.

## [v0.3.0] - 2026-04-12

### Fixed

- `Migration.Hash` is now parsed from `changelog.yml`. The struct tag was `yaml:"-"`, so hashes stored in the changelog were silently discarded on decode and migrations were compared only by name.
- `Repo.ExecMigration` with `isTxQuery=true` now runs SQL through the transaction. It was calling `r.conn.Exec` inside the `WithTx` callback, which sent SQL to the connection pool while committing an empty transaction — making transactional migrations a silent no-op.
- `Repo.ApplyMigrationFromFile` now executes the migration SQL and `InsertRevision` in a single transaction when the migration is transactional. They previously ran in separate transactions, so a failure between them could leave the database and the revisions table inconsistent.

### Added

- `execInTx` helper in the migraine repository, exposing both the raw `pgx.Tx` (for arbitrary SQL) and a sqlc `Querier` bound to the same transaction.