# User Guide

This guide describes how to use migraine CLI commands to manage your database migrations.

## Table of Contents

- [Overview](#overview)
- [Configuration](#configuration)
- [Non-Interactive Mode](#non-interactive-mode)
- [Command Reference](#command-reference)
  - [init](#init)
  - [create](#create)
  - [diff](#diff)
  - [apply](#apply)
  - [rollout undo](#rollout-undo)
  - [lint](#lint)
  - [migrate](#migrate)
- [Workflow Examples](#workflow-examples)

## Overview

Migraine provides a Kubernetes-style approach to database migrations. The main workflow revolves around three commands:

- `diff` - Show differences between local files, changelog, and database
- `apply` - Synchronize migrations (similar to `kubectl apply`)
- `rollout undo` - Rollback migrations (similar to `kubectl rollout undo`)

## Configuration

Before using migraine, configure your project via `migraine.yaml`:

```yaml
dsn: postgres://postgres:postgres@localhost:5432/service_db?sslmode=disable
mode: change-set # or plain
source: file
strategy: migraine
dir: migrations # directory with migration files
linters:
  layout.spacing: # LT01 - Inappropriate spacing
    align_types: false         # Allow multi-space alignment of column types
    align_default: false       # Allow multi-space alignment of DEFAULT clauses
    align_nullabilities: false # Allow multi-space alignment of NOT NULL/NULL keywords
  layout.indent: # LT02
    indent_unit: space
    tab_space_size: 4
  layout.operators: # LT03
    line_position: leading
  layout.commas: # LT04
    line_position: trailing
  layout.long_lines: # LT05
    max_line_length: 80
logger:
  handler: json # or text
  level: -4 # see log/slog.Level
```

Configuration precedence: CLI flags > environment variables (MIGRAINE_ prefix) > migraine.yaml

## Non-Interactive Mode

For automation and CI/CD pipelines, you can use non-interactive mode to bypass user prompts. This is useful when you need to run commands in scripts or automated environments.

**Using echo to provide input:**

```bash
# Auto-confirm apply command
echo 'y' | migraine apply --change-set v0.0.3

# Auto-confirm rollout undo
echo 'y' | migraine rollout undo

# Provide migration name for create command
echo 'create_users_table' | migraine create --change-set v1.0.0
```

**Using printf for multiple inputs:**

```bash
# Provide multiple answers (migration name, directory, version)
printf "create_users_table\nmigrations\nv1.0.0\n" | migraine create

# Provide DSN for diff command
echo 'postgres://user:pass@localhost:5432/mydb' | migraine diff
```

**Using yes command:**

```bash
# Auto-confirm with 'yes' (sends 'y' repeatedly)
yes | migraine apply

# More explicit - send specific number of confirmations
yes | head -n 1 | migraine rollout undo
```

**Recommended for CI/CD:**

For production CI/CD pipelines, it's better to use explicit flags and environment variables instead of piping input:

```bash
# Set DSN via environment variable
export MIGRAINE_DSN="postgres://user:pass@localhost:5432/mydb"

# Use flags for explicit values
migraine create -n create_users_table -d migrations --change-set v1.0.0

# For commands requiring confirmation, use echo
echo 'y' | migraine apply --change-set v1.0.0
```

## Command Reference

### init

Initialize migraine by creating the migration tracking table in your database.

```bash
migraine init
```

This command:
- Creates `migraine_revisions` table in your database
- Generates `migraine.yaml` config file if it doesn't exist
- Must be run once before applying any migrations

**Flags:**
- `-c, --config` - Config file path (default: migraine.yaml)
- `--dsn` - Database connection string

**Example:**
```bash
migraine init --dsn "postgres://user:pass@localhost:5432/mydb?sslmode=disable"
```

### create

Create new migration files.

```bash
migraine create [flags]
```

Creates a pair of migration files (up/down) in the specified directory. In change-set mode, migrations are grouped by version.

**Flags:**
- `-n, --name` - Migration name (e.g., 'create_users_table')
- `-d, --dir` - Target directory for migration files (default: migrations)
- `--change-set` - Change set identifier/version (e.g., 'v1.0.0') (default: v0.0.1)
- `--changelog` - Changelog file name (default: changelog.yml)

**Interactive mode:**
If flags are not provided, the command will prompt for required values.

**Example:**
```bash
# With flags (recommended)
migraine create -n create_users_table -d migrations --change-set v1.0.0

# Interactive mode
migraine create
# What do you name the migration file? create_users_table
# What do you name the migration directory? [migrations]:
# What do you version of migration? v1.0.0

# Non-interactive mode (for scripts/CI)
echo 'create_users_table' | migraine create --change-set v1.0.0
# Or provide all inputs
printf "create_users_table\nmigrations\nv1.0.0\n" | migraine create
```

**Migration file structure (change-set mode):**
```
migrations/
└── v1.0.0/
    ├── create_users_table.up.sql
    └── create_users_table.down.sql
```

**Migration file structure (plain mode):**
```
migrations/
└── v1.0.0-123123/
    ├── create_users_table.up.sql
    └── create_users_table.down.sql
```

**Transaction control:**
Add headers to control transaction behavior:
- `-- +tx` - Run in transaction (default)
- `-- -tx` - Run without transaction (useful for CREATE INDEX CONCURRENTLY)

### diff

Show differences in migration states across three sources: local files, changelog.yml, and database.

```bash
migraine diff [flags]
```

This command helps you understand what changes need to be synchronized before running `apply`.

**Flags:**
- `-d, --dir` - Directory containing migrations (default: migrations)
- `--changelog` - Changelog file name (default: changelog.yml)
- `-v, --verbose` - Show detailed information about each difference
- `--dsn` - Database connection string (will prompt if not provided)

**Example:**
```bash
migraine diff -d migrations

# With verbose output
migraine diff -v

# With explicit DSN
migraine diff --dsn "postgres://user:pass@localhost:5432/mydb"

# Non-interactive mode (provide DSN via pipe)
echo 'postgres://user:pass@localhost:5432/mydb' | migraine diff
```

**Output interpretation:**
- Shows new migrations in local files not in changelog
- Shows migrations in changelog not applied to database
- Shows migrations in database not in changelog

### apply

Apply migration changes to synchronize local files, changelog, and database.

```bash
migraine apply [flags]
```

This command performs reconciliation between three states:
1. Local migration files (source of truth for new migrations)
2. changelog.yml (tracked state)
3. Database (applied migrations)

The apply command will:
- Auto-update changelog.yml with new local files
- Show migration plan for changelog-to-database changes
- Apply migrations after user confirmation

**Flags:**
- `-d, --dir` - Directory containing migrations (default: migrations)
- `--changelog` - Changelog file name (default: changelog.yml)
- `--change-set` - Target change-set version to apply (e.g., v0.0.2)
- `--dsn` - Database connection string

**Example:**
```bash
# Apply all pending migrations
migraine apply

# Apply specific change-set
migraine apply --change-set v1.0.0

# With explicit directory and DSN
migraine apply -d migrations --dsn "postgres://user:pass@localhost:5432/mydb"

# Non-interactive mode (auto-confirm)
echo 'y' | migraine apply --change-set v0.0.3

# Using yes for automation
yes | migraine apply
```

**Interactive confirmation:**
The command will show a migration plan and ask for confirmation before applying:
```
Do you want to apply these migrations? [y/N]:
```

### rollout undo

Rollback all migrations from the database.

```bash
migraine rollout undo [flags]
```

This command performs a complete rollback of all migrations by executing down migrations in reverse order. Similar to `kubectl rollout undo` in Kubernetes.

**Warning:** This will remove ALL migrations from the database!

**Flags:**
- `-d, --dir` - Directory containing migrations (default: migrations)
- `--dsn` - Database connection string

**Example:**
```bash
migraine rollout undo -d migrations

# Non-interactive mode (auto-confirm)
echo 'y' | migraine rollout undo

# Using yes for automation
yes | head -n 1 | migraine rollout undo -d migrations
```

**Interactive confirmation:**
The command will ask for confirmation before proceeding:
```
Do you want to rollback ALL migrations? This cannot be undone! [y/N]:
```

### lint

Lint SQL migration files according to configured rules.

```bash
migraine lint [flags]
```

Validates SQL syntax and style using PostgreSQL grammar parsing (ANTLR4) and configurable linting rules.

**Flags:**
- `-d, --dir` - Directory to lint (default: migrations)

**Example:**
```bash
migraine lint -d migrations
```

**Available linting rules:**
- LT01: Inappropriate spacing
- LT02: Indentation (spaces/tabs, size)
- LT03: Operator positioning (leading/trailing)
- LT04: Comma positioning (leading/trailing)
- LT05: Line length limits
- LT06: Function formatting
- LT07: CTE bracket positioning
- LT08: CTE newlines
- LT09: SELECT target wildcards
- LT10: SELECT modifiers
- LT11: Set operators
- LT12: End of file formatting
- LT13: Start of file formatting
- LT14: Keyword newlines
- LT15: General newline rules

Configure rules in `migraine.yaml` under the `linters` section (see [Configuration](#configuration)).

### migrate

Migrate from other migration tools to migraine.

```bash
migraine migrate [tool] [flags]
```

Currently supports migrating from:
- goose

**Example:**
```bash
migraine migrate goose
```

This command:
1. Reads the existing migration tracking table (e.g., goose_db_version)
2. Parses migration files (supports goose-specific syntax)
3. Moves files to a subdirectory (e.g., goose_migrations/)
4. Creates migraine-compatible structure

## Workflow Examples

### Basic Workflow

1. Initialize migraine in your project:
```bash
migraine init
```

2. Create your first migration:
```bash
migraine create -n create_users_table --change-set v1.0.0
```

3. Edit the generated SQL files:
```sql
-- migrations/v1.0.0/create_users_table.up.sql
-- +tx
CREATE TABLE users (
    id SERIAL PRIMARY KEY,
    email VARCHAR(255) UNIQUE NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

```sql
-- migrations/v1.0.0/create_users_table.down.sql
-- +tx
DROP TABLE users;
```

4. Lint your migrations:
```bash
migraine lint
```

5. Check what will be applied:
```bash
migraine diff
```

6. Apply migrations:
```bash
migraine apply
```

### Adding New Migrations

1. Create a new migration:
```bash
migraine create -n add_user_roles --change-set v1.1.0
```

2. Check differences:
```bash
migraine diff
```

3. Apply the new migration:
```bash
migraine apply --change-set v1.1.0
```

### Rolling Back Changes

To rollback all migrations:
```bash
migraine rollout undo
```

### Migrating from Goose

1. Backup your database
2. Run the migration command:
```bash
migraine migrate goose
```
3. Verify the new structure in `migrations/` directory
4. Initialize migraine:
```bash
migraine init
```
5. Apply migrations with new structure:
```bash
migraine apply
```

### Change-Set Mode vs Plain Mode

**Change-set mode (default):**
- Groups migrations by version/tag
- Ideal for versioned releases
- Structure:
```
migrations/
├── v1.0.0/
│   ├── migration1.up.sql
│   └── migration1.down.sql
└── v1.1.0/
    ├── migration2.up.sql
    └── migration2.down.sql
```

**Plain mode:**
- Sequential migrations without grouping
- Each migration gets a unique timestamp
- Structure:
```
migrations/
├── v1.0.0-123123/
│   ├── migration1.up.sql
│   └── migration1.down.sql
└── v1.0.0-123456/
    ├── migration2.up.sql
    └── migration2.down.sql
```

Configure mode in `migraine.yaml`:
```yaml
mode: change-set # or plain
```

### Using Environment Variables

Override configuration with environment variables (MIGRAINE_ prefix):

```bash
export MIGRAINE_DSN="postgres://user:pass@localhost:5432/mydb"
export MIGRAINE_MODE="change-set"

migraine apply
```

### CI/CD Integration

Example GitHub Actions workflow with non-interactive mode:

```yaml
- name: Install migraine
  run: go install github.com/thegorangers/migraine@latest

- name: Lint migrations
  run: migraine lint -d migrations

- name: Check migration diff
  run: migraine diff --dsn "${{ secrets.DATABASE_URL }}"

- name: Apply migrations (non-interactive)
  run: echo 'y' | migraine apply --dsn "${{ secrets.DATABASE_URL }}"
  env:
    MIGRAINE_DSN: ${{ secrets.DATABASE_URL }}
```

Example GitLab CI workflow:

```yaml
migrate:
  stage: deploy
  script:
    - go install github.com/thegorangers/migraine@latest
    - migraine lint
    - echo 'y' | migraine apply --change-set ${CI_COMMIT_TAG}
  environment:
    name: production
  variables:
    MIGRAINE_DSN: ${DATABASE_URL}
  only:
    - tags
```

**Best practices for CI/CD:**

1. Always run `lint` before applying migrations
2. Use `diff` to preview changes in review/staging environments
3. Use environment variables for sensitive data (DSN)
4. Auto-confirm with `echo 'y'` for automated deployments
5. Consider running migrations in a dedicated job/stage
6. Add proper error handling and rollback strategies
7. Test migrations in staging environment first