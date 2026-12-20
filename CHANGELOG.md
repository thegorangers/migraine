# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **Durable repair journal for non-transactional migrations and rollbacks.**
  Before running SQL that cannot join a transaction, migraine writes a marker
  to `migraine_repair_operations`. If the process dies or the SQL fails, the
  next `apply` refuses to guess whether the change took effect. Inspect the
  markers with `migraine repair list` and reconcile them with
  `migraine repair resolve --id <uuid> --outcome completed|not-completed`.
  Resolution prints the exact revision change, asks for confirmation, and
  updates the revision table and deletes the marker in one transaction; if a
  crash already wrote the revision bookkeeping, resolving again removes only
  the leftover marker. See `docs/repair.md`.

- **Explicit rollback-source control in `apply`.** DOWN migrations are
  resolved for the entire rollback set before the first change: the reviewed
  archive (`--history-dir`, default `/work/history`) wins over the copy stored
  in `migraine_revisions.down_sql`. Mixing the two sources in one rollback is
  refused unless `--allow-mixed-rollback-sources` is passed. Empty and
  comment-only DOWN migrations are rejected during preflight.

### Changed

- **`apply` is strict by default, including missing hashes.** An unfilled hash
  in `changelog.yml` now stops a forward `apply` with an error, matching a
  stale `h2` hash, an unrecorded file or a missing file. Run `migraine fmt`
  before committing and building the production artifact. `changelog.yml`
  accepts a top-level `version:` field (used as the tag fallback) and stores
  `h2:` hashes (SHA-256 of the raw file bytes); `diff` now computes `h2` for
  both UP and DOWN. Rolling back to an older tag is exempt from the forward
  integrity check because it legitimately carries the older catalogue.
- **No database writes before plan confirmation.** Schema initialization and
  tagging of untagged baseline revisions run only after the plan is confirmed;
  a cancelled or no-op run leaves the database untouched. A forward `apply`
  without `--yes` on a non-interactive stdin fails fast instead of silently
  cancelling.
- **Configuration precedence is CLI flags → `MIGRAINE_*` environment → YAML.**
  `--config` / `MIGRAINE_CONFIG` selects the config path (implicit discovery
  still loads `migraine.yaml` or `migraine.yml` when neither is set), nested
  keys map with underscores (e.g. `MIGRAINE_LOGGER_HANDLER`), and `--source`
  accepts only `file`.
- **`migrate goose` writes the current changelog format**, with `h2` hashes,
  explicit transactionality and saved DOWN snapshots for applied revisions.
- **Full-history and worktree secret scanning with Gitleaks v8.30.1.**
  `scripts/install-gitleaks.sh` installs the pinned official CLI after
  verifying the SHA-256 of the upstream checksums manifest and the release
  archive. `scripts/scan-secrets.sh` scans every Git ref (`--log-opts=--all`)
  and the current tree with `--redact=100`, emitting redacted JSON/SARIF
  reports. `.github/workflows/secret-scan.yml` gates every push and pull
  request with `fetch-depth: 0` and a read-only token (no Gitleaks Action
  license dependency), `release.yml` repeats the scan in `verify-candidate`,
  and `scripts/test-secret-scan.sh` proves synthetic leaks and tampered
  archives are rejected without leaking raw values. Run locally with
  `task secrets-scan` and `task secrets-test`.

### Fixed

- **Documentation and license accuracy.** Corrected the stated license in
  `README.md`, `CONTRIBUTING.md`, and `docs/comparison.md` from Apache 2.0 to
  MIT, matching `LICENSE`, `.goreleaser.yaml`, and image labels. Removed the
  stale claim in `docs/concurrency.md` that `apply` syncs local files into
  `changelog.yml` (it has been read-only since v1.4.0), updated the Operator
  CRD example to `migraine.gorangers.dev/v1` with a pinned CLI image, added
  relative-link/anchor validation (`TestDocsRelativeLinks`), and marked the
  removed `docs/plans/` roadmap references in v1.0.0 notes as historical.

- **Post-release workflow verifies attestations cryptographically.**
  `release-verify.yml` now verifies the cosign keyless image signatures, SLSA
  provenance v1 and SPDX SBOM attestations against the immutable multi-arch
  index digests (checking the attested subjects and matching the release SBOM
  assets), and the `checksums.txt` Sigstore bundle rather than checking SBOM
  JSON well-formedness alone. `scripts/test-release-verification.sh` asserts
  the workflow wiring statically.
- **Release dry-run covers the full artifact set and pre-existing tags.**
  `scripts/release-dry-run.sh` now strips the `dist/` prefix from GoReleaser
  v2 artifact paths, includes `.deb`/`.rpm` (`Linux Package`) entries under
  `set -e`, and replaces an inherited candidate tag in its disposable clone so
  re-running the dry-run after an earlier `-rc.1` tag still verifies the
  exact HEAD commit.
- **Release self-tests no longer depend on global Git identity.** The
  temporary commit/annotated-tag fixtures in `scripts/test-release-verification.sh`
  and the disposable tag in `scripts/release-dry-run.sh` now set an explicit
  repository-local or per-command identity, and the self-test runs that block
  with `GIT_CONFIG_GLOBAL=/dev/null` and `GIT_CONFIG_SYSTEM=/dev/null` to
  reproduce a clean CI runner.

### Security

- **`github.com/klauspost/compress` v1.19.2 → v1.20.2** — fixes HIGH
  CVE-2026-116591 (denial of service via crafted zstd compressed input),
  pulled in indirectly through testcontainers' `moby/go-archive` compression
  support. Verified clean with Trivy 0.70.0 and `govulncheck` v1.7.0.
- **Alpine image built from a multi-stage `Dockerfile.alpine` on pinned
  `alpine:3.23`** (multi-arch index `sha256:469c9ea4...`, 3.23.8). Because the
  2026-11-08 base snapshot still ships busybox 1.37.0-r30 and OpenSSL
  3.5.9-r0, the runtime stage runs `apk upgrade --no-cache` to pull current
  Alpine v3.23 security fixes (clearing the 3.21.10 busybox CVE-2026-140044
  findings and subsequent base advisories with 0 HIGH/CRITICAL in Trivy).
  Both `release.yml` (`linux/amd64,linux/arm64`, pushed with BuildKit SBOM and
  SLSA provenance) and `scripts/release-dry-run.sh` (non-publishing
  `linux/amd64` tarball checked for exact binary version and non-root
  `65532:65532` user) build the same Dockerfile, and static release self-tests
  assert the wiring.

### Documentation

- Added `docs/compatibility.md` (tracking schema, Operator pairing, image
  variants, semver and 30-day minor support window, backup boundary) and
  `docs/troubleshooting.md` (hash finalization, non-interactive DSN handling,
  plaintext `migraine.yaml` warning, repair workflow, rollback-source rules).
  Updated `docs/comparison.md` for CRD `v1` and operator HA/namespaced modes.

### Removed

- Removed the Taskfile aliases `run-up`, `run-down` and `run-rollout-undo`;
  their underlying `up`, `down` and `rollout undo` commands do not exist. Use
  `apply --tag` (and `repair` for non-transactional recovery) instead.

### Release notes

- The clean-room-accepted production candidate will be tagged `v2.0.0-rc.1`
  (default in `scripts/check-candidate-tag.sh`), followed by stable `v2.0.0`.
  Under the published semver policy, `apply` rejecting previously accepted
  catalogues with unfilled `h2` hashes is a breaking behavior change and
  requires a major version bump. The earlier `v1.4.0-rc.1` tag points to the
  pre-readiness baseline commit `af6f880`. Go runtime code is unchanged since
  the accepted commit `2837fe87`.

## [v2.0.0] - TBD

Release notes for the `v2.0.0` line are staged under `[Unreleased]` above;
this heading satisfies the candidate changelog gate (`[v2.0.0]` for tag
`v2.0.0-rc.N`) and will be dated when stable `v2.0.0` is released.

## [v1.4.0] - 2026-09-06

### Changed

- **`apply` no longer writes `changelog.yml`.** Its first phase used to
  reconcile the migration directory into the changelog, rewriting a recorded
  hash to match whatever was on disk — which destroys the very claim the hash
  exists to make. It now verifies the directory against the changelog instead
  and reports what it found. Filling a hash is `migraine fmt`, which runs in a
  repository; `apply` only reads.

  Severities differ from `lint` on purpose, because `apply` runs in a pod whose
  migration directory dies with the Job and cannot be fixed there: a hash that
  disagrees with its file, a file with no entry, an entry with no file and a
  duplicated name stop the run; an unfilled hash and a rollback that cannot be
  replayed only warn. *(Update: unfilled hashes became a hard error in the
  unreleased production-readiness changes above; only an unsafe non-transactional
  rollback replay still warns.)*

  A rollback is not checked at all: it legitimately carries the catalogue of
  the version being rolled back to, and takes its SQL from the archive or from
  the database.

  **`migraine apply -d <dir>` without a database now checks and reports rather
  than writing.** If you were using it to fill hashes, that is `migraine fmt`.

### Removed

- The `localtochangelog` reconciler and `changelogtodb`'s `FileMigrationExecutor`,
  both unreachable once `apply` stopped writing. The executor mattered: tests
  wired through `WithExecutor` went green against it while the live path went
  unexercised.

## [v1.3.0] - 2026-09-04

### Fixed

- **`apply` could not apply a `CREATE INDEX CONCURRENTLY` migration at all.**
  The up path decided on transactions from the `transactional:` block and
  defaulted to wrapping when none was written, so PostgreSQL rejected the
  statement with `cannot run inside a transaction block`. Every such migration
  failed on its first run until someone hand-wrote `transactional: {up: false}`
  into `changelog.yml`.

  `ShouldUseTransactionForUpSQL` now reads the statements, mirroring what the
  rollback path already does. Wrapping remains the default for ordinary DDL, so
  a failure halfway still leaves nothing behind, and an explicit
  `transactional:` block still wins over detection.

  Found by rehearsing recovery from a partial apply against a live PostgreSQL —
  the rollback fix below came from a linter, this one only shows up when you
  run it.

  Note that a `CONCURRENTLY` statement must be alone in its migration file:
  PostgreSQL wraps a multi-statement batch in an implicit transaction block
  regardless of what migraine asks for.

- **A rollback of a CONCURRENTLY statement no longer runs inside a
  transaction.** `RollbackMigration` asked `ShouldUseTransactionForDown()`,
  which reads the `transactional:` block recorded beside a migration in
  `changelog.yml`. On the rollback path the SQL comes out of the database and
  that changelog entry is often gone; with no block the method answers `true`,
  so replaying `DROP INDEX CONCURRENTLY` was wrapped in a transaction
  PostgreSQL refuses to run it in.

  The decision now comes from the statements being executed, via
  `ShouldUseTransactionForDownSQL(downSQL)` — written for this case, and the
  deprecation note on the old method described exactly this failure. An
  explicit `transactional:` block still wins over detection.

  Found by running golangci-lint over the repository for the first time in a
  while: the deprecated call was reported as `SA1019` and nothing in CI had
  been looking.

### Changed

- **Integration tests run in CI.** Eleven tests across four files carry the
  `integration` build tag and stand up a real PostgreSQL through
  testcontainers — rollback atomicity, apply modes, concurrent invocations,
  rollback source selection. They were excluded with a comment saying they
  "run locally", which meant migraine's behaviour against an actual database
  was verified only on whichever machine someone chose to run them by hand.

  They now run as their own job, so a container image pull never delays unit
  feedback while still gating the merge. The job runs the whole tree under the
  tag rather than just the tagged packages: that build-tag combination is
  otherwise never compiled in CI and can rot unnoticed.

- **The linter runs in CI, over the whole repository.** `.golangci.yml` existed
  and `task lint` existed, but no workflow ran either, so unlinted code could
  merge. `pkg/` — the public API and the whole PostgreSQL linter, the largest
  body of code here — was additionally excluded from linting by a "temporary
  exclusion" with no expiry.

  Both are gone: `.github/workflows/lint.yml` gates every push and pull
  request, and the repository lints clean with `pkg/` included. The pin in
  `Taskfile.yml` moved from v2.0.2 to v2.12.2 and now matches CI; the old pin
  predated the Go 1.26 upgrade, and golangci-lint refuses to start when it was
  built with an older Go than `go.mod` targets.

  Getting there took 303 findings. Most were mechanical, but several linters
  are excluded where satisfying them would make the code worse, each with the
  reason written in `.golangci.yml` — notably `dupword`, whose autofix
  shortened the deliberately repetitive fixtures that make a line long enough
  for the long-line rule to have anything to test.

- **`go mod tidy` is now a gate.** The test workflow ran it and moved on, so it
  could never fail. It now fails on the resulting diff, matching the check that
  already guards the generated sqlc code.

## [v1.2.1] - 2026-08-30

### Changed

- Internal planning documents (`docs/plans/`, `docs/superpowers/`) were removed
  from the repository and from its history: they described the fleet this tool
  was built for, which does not belong in a public repository. They are now
  ignored so they cannot return.

  This release exists because that rewrite changed every commit SHA. The
  artifacts published for v1.2.0 refer to commits that no longer exist, so
  their provenance cannot be checked against this repository; v1.2.1 is
  identical in behaviour and is signed against history that does.

## [v1.2.0] - 2026-08-28

### Changed

- `create` names migrations `NNNN_<name>`, where `NNNN` is one past the highest
  counter anywhere in the catalogue, and places them in the directory named by
  `migrations/VERSION`. Previously it stamped a timestamp and used the root
  unless `--folder` said otherwise, so every service that wanted per-release
  directories wrote its own Makefile target — and each numbered differently.
  The counter spans the whole tree, which is what stops two version directories
  from both containing `0001_init`.

  A prefix longer than six digits is not treated as a counter, so a catalogue
  holding a timestamped migration is not dragged back onto that scheme. The
  width of a new name follows the widest counter already in use, because
  migrations are applied in name order: `0007` written beside `000010` would
  run first.

  `--folder` still overrides the destination, and a catalogue with no `VERSION`
  file keeps creating migrations at the root.

## [v1.1.0] - 2026-08-27

### Added

- **`migraine lint` now checks the migration directory against its changelog.**
  It fails when a migration file changed and its hash was not recomputed, and
  reports entries without files, files without entries, unknown hashes and two
  migrations claiming one name. No database and no config file are involved, so
  it reads the same on a laptop, in CI and inside the operator's pod. The check
  runs always, not as an opt-in linter: only two services of fifteen ship a
  `migraine.yaml`.

- **`h2` hashes, and a way to reach them.** `h2` is sha256 of the file's raw
  bytes. `h1` stripped every whitespace byte, which made `'read only'` and
  `'readonly'` hash identically and mangled UTF-8, since the whitespace test ran
  per byte rather than per rune. A hash is verified with the algorithm named by
  its own prefix, so `h1` keeps verifying and no flag day is needed; `fmt
  --rehash` converts when convenient.

- **Rollbacks can read the catalogue that was actually applied.** Undoing a
  migration needs the file that introduced it, and that file arrived in a
  release later than the one being rolled back to — the artifact being deployed
  cannot contain it. When migraine-operator provides that catalogue, the
  reviewed file is used; the copy recorded at apply time remains the fallback,
  and which one answered is logged.

### Changed

- **`fmt` never refuses, and says what it did.** Replacing a migration on
  purpose has to stay possible, or an incident cannot be resolved — so there is
  no `--force`. Filling an unknown hash and recomputing a finalised one are
  opposite events and are reported separately. `fmt` also adopts `.up.sql`
  files that have no changelog entry, which is what the error message told
  people to do while the command did nothing of the sort.

- **`--check` exit codes start at 10.** `1` already meant the command itself
  failed — missing directory, unparseable YAML, bad usage — and teaching CI that
  `1` is routine would make it swallow those.

- **`create` writes an empty `.down.sql`.** The placeholder comment it used to
  write is not empty, so it survived every guard: apply snapshotted it as the
  rollback, and a later rollback executed the comment, retired the revision and
  reported success with the schema untouched.

### Fixed

- **A rollback commits its bookkeeping with its SQL**, the way apply always
  did. Splitting them left a rolled-back schema behind an active revision row;
  the next run replayed the same down migration, and a `DROP` without
  `IF EXISTS` then failed on every attempt with no way forward.

- **Transactionality is derived from the SQL.** It used to be read from
  `changelog.yml`, which on a rollback describes the release being rolled back
  *to* and does not mention the migration at all — so the lookup fell back to
  "transactional", and a `DROP INDEX CONCURRENTLY` rollback failed every time.

- **`apply` decides its direction before changing anything.** Baselining
  untagged revisions ran first and moved the anchor past the very rows that were
  newer than the target tag, so a rollback reported "Database is up to date" and
  rolled back nothing.

- **A tag unknown to the database is refused only when the database is ahead of
  the catalogue.** Every release carries a tag the database has not seen — that
  is what a release is — so refusing on that alone blocked all of them.

- **A recorded hash is verified by the algorithm it names, everywhere.** The
  local state provider computed `h1` while the changelog recorded `h2`, and the
  comparison was a string compare, so every `h2` entry looked changed. The phase
  that syncs disk to changelog reacts to that by replacing the whole revision
  with one rebuilt from disk — which carries no `transactional` block. A
  migration declared non-transactional then ran inside a transaction and failed.

- **A down migration holding only comments is not a rollback.** It is neither
  recorded at apply time nor accepted at rollback time.


### Security

- **Pinned the build toolchain to `go1.25.12`.** `go.mod` declared `go 1.25.0`
  and both CI workflows resolve their Go version via
  `go-version-file: go.mod`, so releases were built with a toolchain carrying
  19 reachable stdlib advisories (`crypto/x509`, `crypto/tls`, `net/url`,
  `encoding/pem`, `encoding/asn1`, `net`). Added as a separate `toolchain`
  directive rather than raising the `go` directive, so the minimum Go version
  for downstream consumers of `pkg/lint` stays at 1.25.0.
- **`golang.org/x/text` v0.34.0 → v0.40.0** — GO-2026-5970 (infinite loop on
  invalid input in `norm.Form`). Reachable: `Repo.AcquireApplySessionLock` →
  `pgxpool.Pool.Acquire` → `norm.Form.Transform`.
- **`golang.org/x/crypto` v0.48.0 → v0.54.0** — clears 13 Dependabot alerts
  against `x/crypto/ssh`. Not reachable from any shipped code path: x/crypto
  enters the graph only via `testcontainers-go`, used by the
  `integration`-tagged concurrency test.
- `golang.org/x/sync` v0.19.0 → v0.22.0 and `golang.org/x/sys` v0.42.0 →
  v0.47.0, pulled in as compatible upgrades by the above.

`govulncheck ./...` now reports no vulnerabilities.

## [v1.0.0] - 2026-05-25

First stable release. No code changes since v0.5.0; this rebrands the OSS
contract from "early access" to "stable" after passing the pre-v1.0 launch
gates documented in `docs/plans/2026-05-17-oss-v1.0-roadmap-design.md`
(historical plan, removed from the public repository in v1.2.1).

### Added

- **`docs/comparison.md`** — honest comparison vs Atlas, Flyway, Liquibase,
  goose, sqitch, and golang-migrate. Hybrid format: 12×7 feature matrix +
  per-tool "when to pick X instead" sections + an explicit "When NOT to use
  migraine" list with the PostgreSQL-only-today caveat as the first bullet.
  External review pass complete.
- **README rewrite** (~60 lines, awesome-style) with the kubectl-deployments
  hook, a 30-second demo (two migrations + a real rollback), and a teaser
  link to `docs/comparison.md`.
- **Quickstart UX fixes** (from the pre-v1 smoke test): `--version` root
  flag; `migraine apply` fails fast on closed stdin instead of silently
  cancelling; `migraine create --name X` no longer prompts when name is
  supplied; README rollback example walks a scenario that actually rolls
  back.
- **12-month post-v1.0 roadmap** (historical plans under
  `docs/plans/2026-05-25-*`, removed from the public repository in v1.2.1) —
  tracked via GitHub Milestones across migraine + migraine-operator +
  migraine-postgresql-grammar.

### Changed

- `SECURITY.md` disclosure mailbox corrected to `security@gorangers.dev`
  (the `thegorangers.com` domain never existed).
- `docs/user_guide.md` Kubernetes example apiVersion bumped to
  `migraine.gorangers.dev/v1alpha1` to match the operator v1.3.0 CRD
  group rename.

## [v0.5.0] - 2026-05-22

### Added

- **`SECURITY.md`** — vulnerability reporting policy, supported versions, and scope.
- **CI test workflow** (`.github/workflows/test.yml`) — runs `go test -race` with coverage on every push/PR and uploads to Codecov. `codecov.yml` enforces no-regression on total coverage and an 80% bar on new (patch) code.
- **Release images are cosign-signed.** `release.yml` keyless-signs both the chainguard and alpine multi-arch images via Sigstore (GitHub Actions OIDC → Fulcio → Rekor) — no long-lived signing key. Each image gets a signed SPDX SBOM attestation, and the SBOMs are attached to the GitHub release.
- **`release-verify.yml`** runs after every published release and independently asserts the cosign signature, the SBOM attestation, and the well-formedness of the attached SBOM asset.
- `migraine apply` now serializes concurrent invocations against the same database via a session-scoped PostgreSQL advisory lock (key `7392040847`). A concurrent loser blocks until the winner finishes, then re-reads the changelog and exits as a no-op. See [`docs/concurrency.md`](docs/concurrency.md). Integration test in `internal/usecases/apply/concurrent_test.go` (build tag `integration`, testcontainers-based).

## [v0.4.0] - 2026-05-17

### Added

- Three new policy linters under `pkg/lint/drivers/postgresql/policy/`, opt-in via the `linters:` config or force-enabled by `--strict`:
  - `policy.no_dml` (**PG01**): rejects `INSERT` / `UPDATE` / `DELETE` / `MERGE` / `COPY ... FROM`. `COPY ... TO` is allowed. CTE-nested and `EXPLAIN`-wrapped DML are caught.
  - `policy.no_triggers` (**PG02**): rejects `CREATE TRIGGER` and `CREATE CONSTRAINT TRIGGER`. `CREATE EVENT TRIGGER` is out of scope for v0.4.0.
  - `policy.no_stored_routines` (**PG03**): rejects `CREATE FUNCTION` / `CREATE PROCEDURE` (any return type, any language). Closes the loophole where DML inside a function's `$$..$$` body is opaque to the no-dml AST walker.
- `migraine fmt` subcommand: walks `migrations/<version>/*.sql`, computes h1 hashes via `internal/utils.CalcH1`, and rewrites `changelog.yml` in place. `--check` mode exits 1 if hashes would change, for CI use.
- `--strict` flag in `migraine lint` (previously declared but inert) now force-enables all three policy linters regardless of `linters:` config. Layout-rule semantics unchanged.

### Internal

- New `pkg/lint/drivers/postgresql/policy/` subpackage with shared `ErrorChecker` + ANTLR4 listener pattern; keeps policy rules cleanly separated from style/layout rules.
- `postgresql.PolicyLinters` slice exported so the CLI can iterate without duplicating rule-key string constants.
- `internal/usecases/fmt/` reuses `internal/reconciler/states/local.StateProvider` for SQL-file discovery + h1 computation — no new walker logic.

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