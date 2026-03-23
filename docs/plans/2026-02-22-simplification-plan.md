# Migraine v2 Simplification — Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Simplify migraine by removing dead code, consolidating dual architectures, and implementing deploy-time tagging with name-based reconcile.

**Architecture:** Remove legacy `internal/app/updown.go` + `internal/datastruct/` + `internal/utils/lock/`, keep and evolve `internal/usecases/` + `internal/domains/` + `internal/reconciler/`. Change `domains.Migration` to use `TxConfig{Up,Down bool}` instead of enum. Remove hashes and tags from changelog.yml. Add `--tag` flag to apply command.

**Tech Stack:** Go, pgx/v5, cobra, viper, sqlc, yaml.v3

**Design Doc:** `docs/plans/2026-02-22-simplification-design.md`

---

## Phase 1: Remove Dead Code (Safe, No Behavior Changes)

### Task 1: Remove Strategy Abstraction

**Files:**
- Modify: `internal/datastruct/consts.go:54-55`

**Step 1: Remove strategy type and constant**

Delete these lines from `internal/datastruct/consts.go`:

```go
type Strategy string
const StrategyMigraine Strategy = "migraine"
```

**Step 2: Run tests**

Run: `task test`
Expected: All tests pass (strategy is never used anywhere)

**Step 3: Run linter**

Run: `task lint`
Expected: No errors

**Step 4: Commit**

```bash
git add internal/datastruct/consts.go
git commit -m "Remove unused Strategy abstraction"
```

---

### Task 2: Remove Deprecated `up` and `down` Commands

**Files:**
- Delete: `cmd/cli/up/up.go`
- Delete: `cmd/cli/down/down.go`
- Modify: `cmd/cli/main.go` — remove up/down registration

**Step 1: Delete command files**

Delete `cmd/cli/up/up.go` and `cmd/cli/down/down.go`.

**Step 2: Remove registrations from main.go**

In `cmd/cli/main.go`, remove the imports for `up` and `down` packages and their `NewCommand` registrations. The file registers commands in a slice — remove the `up` and `down` entries.

**Step 3: Run tests**

Run: `task test`
Expected: All tests pass

**Step 4: Run linter**

Run: `task lint`
Expected: No errors

**Step 5: Commit**

```bash
git add -A
git commit -m "Remove deprecated up/down commands"
```

---

### Task 3: Remove `rollout undo` Command

**Files:**
- Delete: `cmd/cli/rollout/` directory entirely
- Delete: `internal/usecases/rollout/` directory entirely
- Modify: `cmd/cli/main.go` — remove rollout registration

**Step 1: Delete rollout command and usecase**

Delete `cmd/cli/rollout/` and `internal/usecases/rollout/`.

**Step 2: Remove rollout from main.go**

Remove the rollout import and registration from `cmd/cli/main.go`.

**Step 3: Run tests**

Run: `task test`
Expected: All tests pass

**Step 4: Run linter**

Run: `task lint`
Expected: No errors

**Step 5: Commit**

```bash
git add -A
git commit -m "Remove rollout undo command (replaced by apply --tag)"
```

---

### Task 4: Remove Legacy `internal/app/updown.go`

**Files:**
- Delete: `internal/app/updown.go`
- Modify: `internal/app/app.go` — remove methods referencing updown (MigrateUp, MigrateDown, PrepareForMigration)

**Step 1: Check what `app.go` exports from updown**

Read `internal/app/app.go` and identify which methods call into `updown.go`. The `MigraineRepository` interface in `app.go` has methods used by updown (`GetMigraineRevisions`, `SaveDbChangeSet`, `DeleteDbChangeSet`). These can be removed since no CLI command references them anymore (up/down/rollout were deleted in Tasks 2-3).

**Step 2: Delete updown.go**

Delete `internal/app/updown.go`.

**Step 3: Clean up app.go MigraineRepository interface**

Remove `GetMigraineRevisions`, `SaveDbChangeSet`, `DeleteDbChangeSet` from the `MigraineRepository` interface in `app.go` since they were only used by updown.go.

**Step 4: Run tests**

Run: `task test`
Expected: All tests pass

**Step 5: Run linter**

Run: `task lint`
Expected: No errors (may need to remove unused imports)

**Step 6: Commit**

```bash
git add -A
git commit -m "Remove legacy updown.go migration path"
```

---

### Task 5: Remove `internal/utils/lock/` Package

**Files:**
- Delete: `internal/utils/lock/lock.go`
- Verify: no other files import this package

**Step 1: Verify no imports remain**

Search for `"github.com/thegorangers/migraine/internal/utils/lock"` across the codebase. After removing updown.go (Task 4), there should be no remaining imports.

**Step 2: Delete lock package**

Delete `internal/utils/lock/`.

**Step 3: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 4: Commit**

```bash
git add -A
git commit -m "Remove changelog.lock parser (only changelog.yml supported)"
```

---

### Task 6: Remove Legacy `internal/app/create.go`

**Files:**
- Delete: `internal/app/create.go`
- Verify: `cmd/cli/create/create.go` uses `internal/usecases/create/`, not `internal/app/`

**Step 1: Verify CLI create uses new usecase**

Read `cmd/cli/create/create.go` to confirm it imports `internal/usecases/create/`, not `internal/app/`.

**Step 2: Delete legacy create**

Delete `internal/app/create.go`.

**Step 3: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 4: Commit**

```bash
git add -A
git commit -m "Remove legacy app/create.go (usecases/create/ is the active path)"
```

---

### Task 7: Remove `internal/datastruct/` Package

**Files:**
- Delete: `internal/datastruct/common.go`
- Delete: `internal/datastruct/consts.go`
- Delete: `internal/datastruct/errors.go`
- Modify: all files importing datastruct — migrate constants to appropriate locations

**Step 1: Identify all datastruct imports**

Search for `"github.com/thegorangers/migraine/internal/datastruct"`. The remaining importers after Tasks 1-6 should be:
- `cmd/cli/apply/apply.go` — uses `datastruct.DirFlag`, `datastruct.DSNFlag`, `datastruct.DefaultMigrationDir`, `datastruct.ChangeLogFileName`
- `cmd/cli/root/root.go` — uses `datastruct.DSNFlag`, `datastruct.ModeFlag`, `datastruct.EnvPrefix`, mode/strategy constants
- `cmd/cli/create/create.go` — uses `datastruct.DirFlag`, `datastruct.ChangeLogFileName`, `datastruct.ChangeSetFlag`, `datastruct.DefaultMigrationDir`
- `cmd/cli/diff/diff.go` — uses `datastruct.DirFlag`, `datastruct.DSNFlag`, `datastruct.DefaultMigrationDir`, `datastruct.ChangeLogFileName`
- `cmd/cli/initcmd/init.go` — uses `datastruct.DSNFlag`, `datastruct.MigraineConfigFileName`
- `internal/config/option.go` — uses `datastruct.MigraineConfigFileName`
- `internal/repositories/migraine/migraine.go` — uses `datastruct.MigraineRevisions`, `datastruct.ChangeSet`, `datastruct.Migration`
- `internal/repositories/goose/goose.go` — uses `datastruct.GooseRevision`
- `internal/usecases/apply/option.go` — uses `datastruct.DefaultMigrationDir`, `datastruct.ChangeLogFileName`
- `internal/app/migrate.go` — uses goose-related types

**Step 2: Create constants in appropriate packages**

Move needed constants to a new minimal file. The cleanest approach: create `internal/consts/consts.go` with only the constants that are actively used (flag names, defaults, env prefix, filenames, templates). DO NOT move Mode, Strategy, or changelog.lock-related constants.

```go
// internal/consts/consts.go
package consts

const (
    EnvPrefix    = "MIGRAINE"
    DSNFlag      = "dsn"
    DirFlag      = "dir"
    NameFlag     = "name"
    ChangeSetFlag = "change-set"

    DefaultMigrationDir = "migrations"
    ChangeLogFileName   = "changelog.yml"
    MigraineConfigFileName = "migraine.yaml"

    MigrationTemplate     = "-- SQL migration goes here\n"

    LoggerHandlerJSON = "json"
    LoggerHandlerTEXT = "text"
)
```

**Step 3: Update all imports**

Replace `datastruct.XxxFlag` with `consts.XxxFlag` in all CLI commands and option files.

**Step 4: Remove legacy repo methods**

In `internal/repositories/migraine/migraine.go`, remove `GetMigraineRevisions()`, `SaveDbChangeSet()`, `DeleteDbChangeSet()` methods that return/accept `datastruct.*` types. Keep only methods that use `domains.*` types.

**Step 5: Move GooseRevision to goose repo**

Move `GooseRevision` struct to `internal/repositories/goose/goose.go` since it's only used there.

**Step 6: Delete datastruct package**

Delete `internal/datastruct/` entirely.

**Step 7: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 8: Commit**

```bash
git add -A
git commit -m "Remove datastruct package, consolidate constants"
```

---

## Phase 2: Simplify Domain Model

### Task 8: Change Transactional Strategy to TxConfig

**Files:**
- Modify: `internal/domains/migration.go`
- Modify: all files using `TransactionalStrategy`

**Step 1: Write failing test**

Create `internal/domains/migration_test.go`:

```go
package domains

import (
    "testing"
    "github.com/stretchr/testify/assert"
)

func TestMigration_ShouldUseTransactionForUp_Defaults(t *testing.T) {
    m := &Migration{Name: "test"}
    assert.True(t, m.ShouldUseTransactionForUp())
    assert.True(t, m.ShouldUseTransactionForDown())
}

func TestMigration_ShouldUseTransactionForUp_Explicit(t *testing.T) {
    m := &Migration{
        Name: "test",
        Transactional: &TxConfig{Up: true, Down: false},
    }
    assert.True(t, m.ShouldUseTransactionForUp())
    assert.False(t, m.ShouldUseTransactionForDown())
}

func TestMigration_ShouldUseTransactionForDown_Only(t *testing.T) {
    m := &Migration{
        Name: "test",
        Transactional: &TxConfig{Up: false, Down: true},
    }
    assert.False(t, m.ShouldUseTransactionForUp())
    assert.True(t, m.ShouldUseTransactionForDown())
}
```

**Step 2: Run test to verify it fails**

Run: `task test`
Expected: FAIL — `TxConfig` not defined

**Step 3: Implement TxConfig**

Replace `TransactionalStrategy` in `internal/domains/migration.go`:

```go
// TxConfig controls transaction behavior independently for UP and DOWN.
type TxConfig struct {
    Up   bool `yaml:"up"`
    Down bool `yaml:"down"`
}

type Migration struct {
    Name          string    `yaml:"name"`
    Transactional *TxConfig `yaml:"transactional,omitempty"`
    Hash          *MigrationHash `yaml:"hash,omitempty"`
}

func (m *Migration) ShouldUseTransactionForUp() bool {
    if m.Transactional == nil {
        return true
    }
    return m.Transactional.Up
}

func (m *Migration) ShouldUseTransactionForDown() bool {
    if m.Transactional == nil {
        return true
    }
    return m.Transactional.Down
}
```

Remove: `MigrationType`, `TransactionalStrategy`, and their constants. Remove `Type` field from `Migration`.

**Step 4: Update all references**

Search for `TransactionalStrategy`, `TransactionalBoth`, `TransactionalUp`, `TransactionalDown`, `TransactionalNone`, `MigrationType`, `MigrationTypeSQL` across the codebase and update callers.

Key files to update:
- `internal/reconciler/poviders/changelogtodb/file_executor.go` — uses `ShouldUseTransactionForUp/Down`
- `internal/reconciler/states/database/state.go` — same
- Any code creating `Migration` structs with `Type: MigrationTypeSQL`

**Step 5: Run tests**

Run: `task test`
Expected: All pass

**Step 6: Commit**

```bash
git add -A
git commit -m "Replace TransactionalStrategy enum with TxConfig{Up,Down bool}"
```

---

### Task 9: Remove Hashes from changelog.yml

**Files:**
- Modify: `internal/domains/migration.go` — remove Hash from YAML serialization intent
- Modify: `internal/domains/changelog.go` — remove hash computation in `Add()`
- Modify: `internal/reconciler/states/local/state.go` — don't compute hashes during local scan
- Modify: `internal/reconciler/reconcile.go` — adapt ComputeDiff to work without hashes in changelog

**Step 1: Update changelog.yml format**

The new format has no hashes. Hashes are computed at runtime from files only when needed (apply/diff with DB). Update `domains.Migration` YAML tag for `Hash` to be internal-only (not serialized to changelog.yml but still usable in memory).

The simplest approach: keep `Hash` field but add `yaml:"-"` tag so it's not persisted to changelog.yml. Runtime code can still populate it from files when needed.

```go
type Migration struct {
    Name          string     `yaml:"name"`
    Transactional *TxConfig  `yaml:"transactional,omitempty"`
    Hash          *MigrationHash `yaml:"-"` // computed at runtime, not persisted
}
```

**Step 2: Update Changelog.Add() method**

In `internal/domains/changelog.go`, simplify `Add()` to not compute hashes. It just registers the migration name:

```go
func (c *Changelog) Add(name string) {
    c.Revisions = append(c.Revisions, &Migration{Name: name})
}
```

Note: The current `Add()` method (lines 64-114) parses path structure assuming `tag/name.up.sql` format. This needs a full rewrite since we no longer have tag directories. The new signature just takes a name.

**Step 3: Update local state provider**

In `internal/reconciler/states/local/state.go`, the `GetState()` method walks the filesystem and computes hashes. Update to still compute hashes (needed for DB comparison) but build a flat list instead of tag-based grouping.

**Step 4: Update ComputeDiff**

`internal/reconciler/reconcile.go` `ComputeDiff()` currently uses a nested `map[tag]map[name]` structure. Flatten this since there are no more tags in the changelog — just `map[name]*Migration`.

**Step 5: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 6: Commit**

```bash
git add -A
git commit -m "Remove hashes from changelog.yml, compute at runtime"
```

---

### Task 10: Remove Tags from changelog.yml / Flatten Revisions

**Files:**
- Modify: `internal/domains/revision.go` — simplify or remove Revision type
- Modify: `internal/domains/changelog.go` — flat list of migrations instead of grouped revisions
- Modify: all reconciler and usecase code that accesses `Revisions[i].Tag`

**Step 1: Simplify Changelog structure**

The current structure is:
```go
type Changelog struct {
    Revisions []*Revision `yaml:"revisions"`
}
type Revision struct {
    Tag        string       `yaml:"tag"`
    Migrations []*Migration `yaml:"migrations"`
}
```

The new structure is flat:
```go
type Changelog struct {
    Revisions []*Migration `yaml:"revisions"`
}
```

No more `Revision` type. No more `Tag` grouping. `Revisions` is a flat ordered list of `Migration`.

**Step 2: Update all Changelog methods**

- `GetCurrentVersion()` — remove (no versions in changelog)
- `FindVersionIndex()` — remove
- `FilterUpToIndex()` — remove
- `Add()` — simplified (just append)
- `Difference()` — update to compare flat lists by name
- `ReadFrom()` / `WriteTo()` — work as-is with new YAML structure

**Step 3: Update reconciler code**

All reconciler code that iterates `Revisions[i].Migrations` now iterates `Revisions` directly. All references to `.Tag` in reconciler context are removed.

Key files:
- `internal/reconciler/reconcile.go` — `ComputeDiff()` flatten nested loops
- `internal/reconciler/poviders/changelogtodb/reconciler.go` — remove version targeting logic (will be re-implemented with DB tags in a later task)
- `internal/reconciler/poviders/localtochangelog/reconciler.go` — flatten logic
- `internal/reconciler/action.go` — remove `Tag` field from Action

**Step 4: Update usecases**

- `internal/usecases/apply/apply.go` — remove `targetChangeSet` handling (will be re-added as `--tag` later)
- `internal/usecases/create/create.go` — remove changeSet handling, just create files and append to changelog
- `internal/usecases/diff/diff.go` — update to work with flat changelog

**Step 5: Update CLI commands**

- `cmd/cli/apply/apply.go` — remove `--change-set` flag (will be replaced by `--tag`)
- `cmd/cli/create/create.go` — remove `--change-set` flag and prompt

**Step 6: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 7: Commit**

```bash
git add -A
git commit -m "Flatten changelog.yml: remove tags, flat migration list"
```

---

## Phase 3: Implement Deploy-Time Tagging

### Task 11: Add `--tag` Flag to Apply Command

**Files:**
- Modify: `cmd/cli/apply/apply.go`
- Modify: `internal/usecases/apply/option.go`
- Modify: `internal/usecases/apply/apply.go`

**Step 1: Add `--tag` flag to CLI**

In `cmd/cli/apply/apply.go`, replace `--change-set` with `--tag`:

```go
const tagFlag = "tag"

// In NewCommand():
cmd.Flags().String(tagFlag, "", "Deploy tag for this migration run (e.g., v1.1.2)")
```

**Step 2: Add tag to usecase options**

In `internal/usecases/apply/option.go`, add:

```go
type options struct {
    migrationDir  string
    changelogFile string
    tag           string  // deploy-time tag
    confirmFunc   changelogtodb.PromptFunc[bool]
    repo          MigraineRepo
    logger        *slog.Logger
}

func WithTag(tag string) Option {
    return optionFunc(func(o *options) { o.tag = tag })
}
```

**Step 3: Pass tag through to reconciler**

In `internal/usecases/apply/apply.go`, pass the tag to the changelogtodb reconciler so it's used when recording migrations in the DB.

**Step 4: Update repo to accept tag**

Ensure `RecordMigration` in the repository accepts and stores the tag with each migration.

**Step 5: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 6: Commit**

```bash
git add -A
git commit -m "Add --tag flag to apply command for deploy-time tagging"
```

---

### Task 12: Implement Tag-Based Rollback in Apply

**Files:**
- Modify: `internal/usecases/apply/apply.go`
- Modify: `internal/reconciler/poviders/changelogtodb/reconciler.go`
- Modify: `internal/repositories/migraine/migraine.go`
- Modify: `internal/datasource/revisions.sql` — add query to get migrations by tag

**Step 1: Add DB query: get migrations newer than a tag**

In `internal/datasource/revisions.sql`, add:

```sql
-- name: GetMigraineRevisionsByTag :many
select id, tag, name, checksum, created_at, deleted_at
from migraine_revisions
where tag = @tag and deleted_at is null
order by created_at;

-- name: GetMigraineRevisionsNewerThanTag :many
select id, tag, name, checksum, created_at, deleted_at
from migraine_revisions
where deleted_at is null
  and created_at > (
    select max(created_at) from migraine_revisions
    where tag = @tag and deleted_at is null
  )
order by created_at desc;
```

**Step 2: Regenerate sqlc**

Run: `task generate`

**Step 3: Add repo method for tag-based rollback**

In `internal/repositories/migraine/migraine.go`, add method:

```go
func (r *Repo) GetRevisionsNewerThanTag(ctx context.Context, tag string) ([]*domains.Migration, error) {
    // Uses new sqlc query to get migrations applied AFTER the target tag
}
```

**Step 4: Implement tag comparison in apply usecase**

In the apply usecase `Execute()`:

```go
func (uc *UseCase) Execute(ctx context.Context) error {
    // 1. Sync local → changelog (existing)
    // 2. If tag provided:
    //    a. Get current DB state
    //    b. If tag already applied and nothing newer → no-op
    //    c. If migrations exist newer than tag → rollback them
    //    d. If pending migrations exist → apply and stamp with tag
    // 3. If no tag: apply all pending
}
```

**Step 5: Run tests**

Run: `task test`
Expected: All pass

**Step 6: Commit**

```bash
git add -A
git commit -m "Implement tag-based rollback in apply command"
```

---

## Phase 4: Implement Recursive Migration Scan

### Task 13: Update Local State Provider for Recursive Scan

**Files:**
- Modify: `internal/reconciler/states/local/state.go`
- Test: `internal/reconciler/states/local/state_test.go`

**Step 1: Write failing test**

Create `internal/reconciler/states/local/state_test.go`:

```go
package local

import (
    "context"
    "os"
    "path/filepath"
    "testing"

    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func TestStateProvider_RecursiveScan(t *testing.T) {
    // Create temp dir with nested structure
    dir := t.TempDir()

    // Create migrations/users/20260220_create_users.up.sql
    usersDir := filepath.Join(dir, "users")
    require.NoError(t, os.MkdirAll(usersDir, 0o755))
    require.NoError(t, os.WriteFile(
        filepath.Join(usersDir, "20260220120000_create_users.up.sql"),
        []byte("CREATE TABLE users (id int);"), 0o644,
    ))
    require.NoError(t, os.WriteFile(
        filepath.Join(usersDir, "20260220120000_create_users.down.sql"),
        []byte("DROP TABLE users;"), 0o644,
    ))

    // Create migrations/orders/20260221_add_orders.up.sql
    ordersDir := filepath.Join(dir, "orders")
    require.NoError(t, os.MkdirAll(ordersDir, 0o755))
    require.NoError(t, os.WriteFile(
        filepath.Join(ordersDir, "20260221150000_add_orders.up.sql"),
        []byte("CREATE TABLE orders (id int);"), 0o644,
    ))
    require.NoError(t, os.WriteFile(
        filepath.Join(ordersDir, "20260221150000_add_orders.down.sql"),
        []byte("DROP TABLE orders;"), 0o644,
    ))

    sp := New(WithMigrationDir(dir))
    changelog, err := sp.GetState(context.Background())

    require.NoError(t, err)
    assert.Len(t, changelog.Revisions, 2)
    assert.Equal(t, "20260220120000_create_users", changelog.Revisions[0].Name)
    assert.Equal(t, "20260221150000_add_orders", changelog.Revisions[1].Name)
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/reconciler/states/local/ -run TestStateProvider_RecursiveScan -v`
Expected: FAIL

**Step 3: Implement recursive scan**

Update `internal/reconciler/states/local/state.go` `GetState()` to:
1. Walk the migration directory recursively (`filepath.WalkDir`)
2. Collect all `.up.sql` files regardless of depth
3. Extract migration name from filename (strip `.up.sql` suffix)
4. Sort by name (timestamp prefix ensures correct order)
5. Build flat `Changelog.Revisions` list

**Step 4: Run test to verify it passes**

Run: `go test ./internal/reconciler/states/local/ -run TestStateProvider_RecursiveScan -v`
Expected: PASS

**Step 5: Run all tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 6: Commit**

```bash
git add -A
git commit -m "Implement recursive migration scan (folders as visual organization)"
```

---

## Phase 5: Simplify Create Command

### Task 14: Update Create Usecase for New Format

**Files:**
- Modify: `internal/usecases/create/create.go`
- Modify: `cmd/cli/create/create.go`

**Step 1: Simplify create usecase**

The create usecase currently:
1. Creates a tag directory (e.g., `migrations/v0.0.1/`)
2. Creates `name.up.sql` and `name.down.sql` inside it
3. Computes hashes
4. Updates changelog.yml with tag, name, hashes

New behavior:
1. Generates timestamp prefix: `YYYYMMDDHHMMSS`
2. Creates `YYYYMMDDHHMMSS_name.up.sql` and `.down.sql` in migration dir root (or a subfolder if specified)
3. Appends migration name to changelog.yml (no hash, no tag)

**Step 2: Update CLI create command**

Remove `--change-set` flag. Add optional `--folder` flag for specifying a subfolder within migrations/.

**Step 3: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 4: Commit**

```bash
git add -A
git commit -m "Simplify create command: timestamp naming, no tags, no hashes in changelog"
```

---

## Phase 6: Clean Up Remaining Legacy

### Task 15: Remove `internal/app/` Package Entirely

**Files:**
- Modify: `internal/app/app.go` — check what's still used
- Delete: `internal/app/migrate.go` or move goose migration logic
- Delete: `internal/app/` entirely if possible

**Step 1: Analyze remaining `app` usage**

After Tasks 1-7, `internal/app/` should have:
- `app.go` — App struct used by init, lint, and goose migrate commands
- `migrate.go` — goose migration logic

Check if init and lint commands still depend on `app.App`. If so, either:
- Move the minimal needed code into the CLI commands directly
- Or keep `app.go` with only the methods still needed (Lint, CreateInitTable)

**Step 2: Move goose migration to usecases**

Move `internal/app/migrate.go` logic into `internal/usecases/migrate/` package if keeping the goose migration feature.

**Step 3: Remove `internal/app/` or minimize it**

**Step 4: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 5: Commit**

```bash
git add -A
git commit -m "Remove or minimize internal/app package"
```

---

### Task 16: Remove Mode from Config

**Files:**
- Modify: `internal/config/config.go` — remove Mode and Strategy fields
- Modify: `cmd/cli/root/root.go` — remove `--mode` and `--strategy` flags
- Modify: `internal/config/option.go` — remove mode-related options

**Step 1: Remove Mode and Strategy from config**

In `internal/config/config.go`:

```go
type Config struct {
    DSN     string                         `yaml:"dsn,omitempty"`
    Source  string                         `yaml:"source,omitempty"`
    Dir     string                         `yaml:"dir,omitempty"`
    Strict  bool                           `yaml:"strict,omitempty"`
    Logger  *LoggerConfig                  `yaml:"logger,omitempty"`
    Linters map[string]map[string]any      `yaml:"linters,omitempty"`
}
```

**Step 2: Remove flags from root command**

In `cmd/cli/root/root.go`, remove `--mode` and `--strategy` flags and their viper bindings.

**Step 3: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 4: Commit**

```bash
git add -A
git commit -m "Remove mode and strategy from config"
```

---

### Task 17: Clean Up Repository — Remove Legacy Methods

**Files:**
- Modify: `internal/repositories/migraine/migraine.go`

**Step 1: Audit remaining methods**

After all previous tasks, remove any methods from `migraine.Repo` that:
- Accept or return `datastruct.*` types
- Are unused by the current codebase

Keep:
- `CreateMigraineRevisionsTable()`
- `GetRevisions()` (returns `*domains.Changelog`)
- `ApplyMigrationFromFile()`
- `RollbackMigrationFromFile()`
- `InsertRevision()`
- `DeleteRevision()`
- `ExecMigration()` / `ExecSQL()`
- `RecordMigration()` / `DeleteMigration()`
- `WithTx()`
- Any new methods added in Task 12

**Step 2: Run tests and lint**

Run: `task test && task lint`
Expected: All pass

**Step 3: Commit**

```bash
git add -A
git commit -m "Clean up repository: remove legacy methods"
```

---

## Phase 7: Final Integration

### Task 18: Update CLAUDE.md and Documentation

**Files:**
- Modify: `CLAUDE.md`
- Modify: `docs/brain_storming.md` (mark resolved items)

**Step 1: Update CLAUDE.md**

Update the following sections:
- Remove references to `mode` (plain vs change-set)
- Remove references to `strategy`
- Update CLI commands (remove up/down/rollout undo, document --tag)
- Update changelog format description
- Update migration file structure (flat + folders for organization)
- Update config format (no mode/strategy)

**Step 2: Commit**

```bash
git add -A
git commit -m "Update documentation for v2 simplification"
```

---

### Task 19: End-to-End Verification

**Step 1: Run full test suite**

Run: `task test`
Expected: All pass with -race

**Step 2: Run linter**

Run: `task lint`
Expected: No errors

**Step 3: Build binary**

Run: `task build`
Expected: Binary builds successfully

**Step 4: Manual smoke test**

```bash
# Initialize
task run -- init

# Create a migration
task run -- create --name create_users_table

# Check changelog.yml was updated
cat migrations/changelog.yml

# Verify lint works
task run -- lint -d migrations
```

**Step 5: Commit any fixes**

If anything broke, fix and commit.

---

## Task Dependency Graph

```
Phase 1 (Sequential — each removes code used by previous):
  Task 1 → Task 2 → Task 3 → Task 4 → Task 5 → Task 6 → Task 7

Phase 2 (After Phase 1):
  Task 8 → Task 9 → Task 10

Phase 3 (After Phase 2):
  Task 11 → Task 12

Phase 4 (After Phase 2):
  Task 13 (can run parallel with Phase 3)

Phase 5 (After Phase 2):
  Task 14 (can run parallel with Phase 3)

Phase 6 (After Phases 3-5):
  Task 15 → Task 16 → Task 17

Phase 7 (After Phase 6):
  Task 18 → Task 19
```

## Parallelization Opportunities

- Tasks 13, 14 can run in parallel with Tasks 11, 12 (different files)
- Phase 1 tasks must be sequential (each depends on previous removal)
