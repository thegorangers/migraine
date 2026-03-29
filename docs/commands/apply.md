# APPLY

The `apply` command performs reconciliation between three states to synchronize migrations:
1. **Local migration files** (source of truth for new migrations)
2. **changelog.yml** (tracked state)
3. **Database** (applied migrations via `migraine_revisions` table)

This command is inspired by `kubectl apply` in Kubernetes and provides declarative migration management.

## Command Flow

```mermaid
---
config:
  theme: neo-dark
  look: neo
---
flowchart TD
    START([Start apply command]) --> PARSE_FLAGS[Parse CLI flags<br/>--change-set<br/>--changelog<br/>-d migrations dir]
    PARSE_FLAGS --> CONNECT_DB{Database<br/>connection<br/>available?}

    CONNECT_DB -->|Yes| PHASE1_START[Phase 1: Local to Changelog]
    CONNECT_DB -->|No| PHASE1_START

    %% PHASE 1: Local to Changelog Sync
    PHASE1_START --> READ_LOCAL[Read local migration files<br/>Walk directory for *.up.sql]
    READ_LOCAL --> BUILD_LOCAL_STATE[Build local state<br/>LocalStateProvider.GetState]

    BUILD_LOCAL_STATE --> READ_CHANGELOG[Read changelog.yml<br/>ChangelogStateProvider.GetState]

    READ_CHANGELOG --> COMPUTE_DIFF1[Compute diff<br/>reconciler.ComputeDiff<br/>local vs changelog]

    COMPUTE_DIFF1 --> HAS_LOCAL_CHANGES{Has local<br/>changes?}

    HAS_LOCAL_CHANGES -->|No| CHECK_DB_CONN{Database<br/>connected?}

    HAS_LOCAL_CHANGES -->|Yes| CREATE_ACTIONS1[Create reconcile actions<br/>- Added → AddToChangelog<br/>- Modified → UpdateChangelog]

    CREATE_ACTIONS1 --> UPDATE_CHANGELOG[Update changelog.yml<br/>Write new/modified migrations]

    UPDATE_CHANGELOG --> LOG_SYNC1[Log: Syncing local files to changelog]

    LOG_SYNC1 --> CHECK_DB_CONN

    %% Check if we should proceed to Phase 2
    CHECK_DB_CONN -->|No| END_NO_DB([End: Changelog updated])
    CHECK_DB_CONN -->|Yes| PHASE2_START[Phase 2: Changelog to Database]

    %% PHASE 2: Changelog to Database Sync
    PHASE2_START --> PARSE_TARGET{Target<br/>change-set<br/>specified?}

    PARSE_TARGET -->|Yes| LOG_TARGET[Log: Applying to target version]
    PARSE_TARGET -->|No| LOG_FULL[Log: Starting full sync]

    LOG_TARGET --> READ_CHANGELOG2[Read changelog.yml<br/>ChangelogStateProvider.GetState]
    LOG_FULL --> READ_CHANGELOG2

    READ_CHANGELOG2 --> READ_DB_STATE[Read database state<br/>DatabaseStateProvider.GetState<br/>FROM migraine_revisions]

    READ_DB_STATE --> FIND_VERSIONS[Find version indices<br/>currentIndex from DB<br/>targetIndex from changelog]

    FIND_VERSIONS --> COMPARE_VERSIONS{Compare<br/>versions}

    %% Version comparison branches
    COMPARE_VERSIONS -->|targetIndex > currentIndex| APPLY_UP[applyToVersion:<br/>Filter changelog up to target<br/>Compute diff: Added migrations]

    COMPARE_VERSIONS -->|targetIndex < currentIndex| APPLY_DOWN[rollbackToVersion:<br/>Filter changelog up to target<br/>Compute diff: Removed migrations<br/>Reverse order]

    COMPARE_VERSIONS -->|targetIndex == currentIndex| LOG_UP_TO_DATE[Log: Database already at target]

    LOG_UP_TO_DATE --> END_UP_TO_DATE([End: No changes needed])

    %% Create actions for up migrations
    APPLY_UP --> CREATE_ACTIONS_UP[Create actions:<br/>ActionTypeApplyMigration<br/>for each added migration]

    CREATE_ACTIONS_UP --> CHECK_WARNINGS_UP{Modified or<br/>Removed in diff?}

    CHECK_WARNINGS_UP -->|Yes| LOG_WARNINGS[Log warnings:<br/>Hash mismatches<br/>Orphaned migrations]
    CHECK_WARNINGS_UP -->|No| HAS_ACTIONS

    LOG_WARNINGS --> HAS_ACTIONS{Has<br/>actions?}

    %% Create actions for down migrations
    APPLY_DOWN --> CREATE_ACTIONS_DOWN[Create actions:<br/>ActionTypeRollbackMigration<br/>for each removed migration<br/>in reverse order]

    CREATE_ACTIONS_DOWN --> HAS_ACTIONS

    %% Action execution
    HAS_ACTIONS -->|No| END_NO_ACTIONS([End: Database up to date])

    HAS_ACTIONS -->|Yes| PRINT_PLAN[Print migration plan:<br/>List all actions<br/>with symbols ↑/↓]

    PRINT_PLAN --> PROMPT_USER{Confirm<br/>prompt}

    PROMPT_USER -->|No| CANCEL([End: User cancelled])

    PROMPT_USER -->|Yes| EXECUTE_ACTIONS[Execute actions loop]

    EXECUTE_ACTIONS --> ACTION_TYPE{Action<br/>type?}

    %% Apply migration path
    ACTION_TYPE -->|ApplyMigration| READ_UP_FILE[Read .up.sql file<br/>tag/name.up.sql]

    READ_UP_FILE --> EXECUTE_UP[repo.ApplyMigrationFromFile:<br/>BEGIN transaction<br/>Execute SQL<br/>INSERT INTO migraine_revisions<br/>COMMIT]

    EXECUTE_UP --> CHECK_ERROR_UP{Error?}

    CHECK_ERROR_UP -->|Yes| ROLLBACK_UP[ROLLBACK transaction]
    CHECK_ERROR_UP -->|No| LOG_SUCCESS_UP[Log: Migration applied]

    ROLLBACK_UP --> ERROR_END([End: Migration failed])

    LOG_SUCCESS_UP --> NEXT_ACTION{More<br/>actions?}

    %% Rollback migration path
    ACTION_TYPE -->|RollbackMigration| READ_DOWN_FILE[Read .down.sql file<br/>tag/name.down.sql]

    READ_DOWN_FILE --> EXECUTE_DOWN[repo.RollbackMigrationFromFile:<br/>BEGIN transaction<br/>Execute SQL<br/>DELETE FROM migraine_revisions<br/>COMMIT]

    EXECUTE_DOWN --> CHECK_ERROR_DOWN{Error?}

    CHECK_ERROR_DOWN -->|Yes| ROLLBACK_DOWN[ROLLBACK transaction]
    CHECK_ERROR_DOWN -->|No| LOG_SUCCESS_DOWN[Log: Migration rolled back]

    ROLLBACK_DOWN --> ERROR_END

    LOG_SUCCESS_DOWN --> NEXT_ACTION

    %% Loop or finish
    NEXT_ACTION -->|Yes| EXECUTE_ACTIONS
    NEXT_ACTION -->|No| LOG_COMPLETE[Log: All migrations executed]

    LOG_COMPLETE --> SUCCESS_END([End: Success])

    %% Styling
    classDef phaseClass fill:#2563eb,stroke:#1e40af,color:#fff
    classDef stateClass fill:#059669,stroke:#047857,color:#fff
    classDef actionClass fill:#dc2626,stroke:#b91c1c,color:#fff
    classDef decisionClass fill:#d97706,stroke:#b45309,color:#fff

    class PHASE1_START,PHASE2_START phaseClass
    class READ_LOCAL,READ_CHANGELOG,READ_CHANGELOG2,READ_DB_STATE,BUILD_LOCAL_STATE stateClass
    class EXECUTE_UP,EXECUTE_DOWN,UPDATE_CHANGELOG actionClass
    class HAS_LOCAL_CHANGES,CHECK_DB_CONN,PARSE_TARGET,COMPARE_VERSIONS,HAS_ACTIONS,PROMPT_USER,ACTION_TYPE,CHECK_ERROR_UP,CHECK_ERROR_DOWN,NEXT_ACTION decisionClass
```

## Key Components

### Phase 1: Local to Changelog Synchronization

**Purpose:** Automatically update `changelog.yml` with new or modified local migration files.

**Process:**
1. **LocalStateProvider** walks the migrations directory and finds all `.up.sql` files
2. **ChangelogStateProvider** reads the current `changelog.yml` state
3. **ComputeDiff** compares local files with changelog entries:
   - **Added**: New migration files not in changelog
   - **Modified**: Migration files with different hash (content changed)
4. If changes detected, **Apply** updates `changelog.yml` automatically

**Actions:**
- `ActionTypeAddToChangelog` - Add new migration to changelog
- `ActionTypeUpdateChangelog` - Update hash for modified migration

### Phase 2: Changelog to Database Synchronization

**Purpose:** Apply or rollback migrations to match database state with changelog.

**Process:**
1. **ChangelogStateProvider** reads `changelog.yml` (desired state)
2. **DatabaseStateProvider** queries `migraine_revisions` table (current state)
3. **Version Comparison**:
   - If `--change-set` flag provided: Find target version index in changelog
   - If no flag: Target is latest version (full sync)
   - Compare target with current database version:
     - `targetIndex > currentIndex` → **Apply migrations** (up)
     - `targetIndex < currentIndex` → **Rollback migrations** (down)
     - `targetIndex == currentIndex` → **No action** (already at target)
4. **ComputeDiff** calculates specific migrations to apply/rollback
5. **Print plan** and **prompt user** for confirmation
6. **Execute** each migration in order:
   - Read `.up.sql` or `.down.sql` file
   - Execute SQL in transaction
   - Record in `migraine_revisions` table

**Actions:**
- `ActionTypeApplyMigration` - Execute `.up.sql` and record in database
- `ActionTypeRollbackMigration` - Execute `.down.sql` and remove from database

### State Providers

| Provider | Purpose | Reads From | Writes To |
|----------|---------|------------|-----------|
| **LocalStateProvider** | Source of truth for files | `migrations/**/*.up.sql` | Read-only |
| **ChangelogStateProvider** | Tracked migration state | `changelog.yml` | `changelog.yml` |
| **DatabaseStateProvider** | Applied migrations | `migraine_revisions` table | `migraine_revisions` table |

### Reconciler Pattern

The `apply` command uses two reconcilers:

1. **LocalToChangelogReconciler**
   - Source: Local files (desired)
   - Target: Changelog (actual)
   - Automatic: Updates changelog without confirmation

2. **ChangelogToDBReconciler**
   - Source: Changelog (desired)
   - Target: Database (actual)
   - Interactive: Requires user confirmation

### Diff Algorithm

The `ComputeDiff` function compares two changelog states:

- **Added**: Migrations in source but not in target
- **Removed**: Migrations in target but not in source
- **Modified**: Migrations with different hash values

Uses map-based O(1) lookups while preserving migration order from slices.

## Usage Examples

### Apply all pending migrations

```bash
migraine apply
```

This will:
1. Update `changelog.yml` with any new local files
2. Apply all migrations from changelog to database

### Apply to specific version

```bash
migraine apply --change-set v1.2.0
```

This will:
1. Update `changelog.yml` with any new local files
2. Apply or rollback migrations to reach version `v1.2.0`

### Update changelog only (no database)

```bash
# Remove database connection from config
migraine apply
```

Without database connection, only Phase 1 executes (local → changelog sync).

## Tag Resolution

The `--tag` flag identifies the deploy version for migration tracking. It controls which revisions get tagged in `migraine_revisions` and enables rollback.

**Resolution chain:**
1. `--tag v0.0.5` — explicit flag (highest priority)
2. `changelog.yml` → `version: v0.0.5` — automatic fallback
3. Empty — migrations still apply but without tag (rollback will not work)

When running via migraine-operator, the operator always passes `--tag` from the `migrationTagFrom` ConfigMap key.

### Baseline of Untagged Revisions

If revisions exist in the database with an empty tag (from pre-operator era or manual runs), `apply --tag` automatically tags them before running the main migration logic:

```
INFO Baseline: tagged untagged revisions  count=14 tag=v0.0.5
```

This is a one-time operation per service that enables rollback for existing migrations.

## Rollback

Rollback is triggered when `--tag` points to a version that is OLDER than what was last applied.

**How it works:**
1. `migraine apply --tag v0.0.1` is called
2. CLI queries `GetRevisionsNewerThanTag("v0.0.1")` — finds all revisions with `created_at` after the last v0.0.1 revision
3. For each newer revision (in reverse order): reads `down_sql` from `migraine_revisions` table (stored at apply time)
4. Executes the down SQL, soft-deletes the revision record

**Key property:** Down SQL is read from the database, not from disk. This means rollback works even if the migration files on disk have changed or been removed.

```bash
# Rollback to v0.0.1
migraine apply --tag v0.0.1 --yes -d ./migrations

# Output:
# Rolling back migrations newer than target tag  tag=v0.0.1 count=2
#
# Migration Plan
# ==============
#   [<] Rollback migration 20260329_add_categories (tag: v0.0.1)
#   [<] Rollback migration 20260328_add_orders (tag: v0.0.1)
#
# Migration rolled back successfully  name=20260329_add_categories
# Migration rolled back successfully  name=20260328_add_orders
```

## Configuration

### Flags

- `--tag <version>` - Deploy tag for this migration run (e.g., v0.0.5). Falls back to `changelog.yml` `version:` field if not provided
- `--change-set <version>` - Target change-set version (e.g., v0.0.2)
- `--changelog <file>` - Changelog file name (default: changelog.yml)
- `-d, --dir <path>` - Directory containing migrations (default: migrations)
- `--yes, -y` - Automatic yes to prompts

### Config File (migraine.yaml)

```yaml
dsn: "postgres://user:pass@localhost:5432/db"
dir: "./migrations"
```

## Behavior Details

### Automatic vs Interactive

- **Phase 1 (local → changelog)**: Automatic, no confirmation needed
- **Phase 2 (changelog → database)**: Interactive, requires user confirmation

### Transaction Safety

Each migration executes in its own transaction:
- `BEGIN` transaction
- Execute SQL from file
- Record/remove in `migraine_revisions`
- `COMMIT` on success or `ROLLBACK` on error

### Error Handling

If a migration fails:
- Transaction is rolled back
- Process stops immediately
- Database remains in consistent state
- User can fix issue and re-run `apply`

### Hash Verification

The system detects:
- **Modified migrations**: Hash mismatch (warns but doesn't block)
- **Orphaned migrations**: Exist in DB but not in changelog (warns)

### Rollback Order

When rolling back to earlier version, migrations execute in **reverse order** to ensure proper dependency unwinding.

## Architecture Notes

The `apply` command implements a declarative approach similar to Kubernetes:
- **Desired state**: Defined by local files and changelog
- **Actual state**: Current database state
- **Reconciliation**: System calculates and executes necessary actions to align states

This pattern enables:
- Idempotent operations (running apply multiple times is safe)
- Clear separation of concerns (state vs execution)
- Predictable behavior (always shows plan before execution)
- Version targeting (apply/rollback to any version)