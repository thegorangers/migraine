# Quick Start

Get migraine running in 5 minutes.

## Prerequisites

- PostgreSQL database
- migraine binary ([installation](installation.md))

## 1. Initialize

Create the tracking table and config file:

```bash
migraine init --dsn "postgres://user:pass@localhost:5432/mydb?sslmode=disable"
```

This creates:
- `migraine_revisions` table in your database
- `migraine.yaml` config file (so you don't need `--dsn` every time)

## 2. Create a migration

```bash
migraine create --name create_users
```

This generates two files with a timestamp prefix:

```
migrations/
├── changelog.yml
├── 20260301120000_create_users.up.sql
└── 20260301120000_create_users.down.sql
```

## 3. Write SQL

Edit the generated files:

```sql
-- migrations/20260301120000_create_users.up.sql
CREATE TABLE users (
    id SERIAL PRIMARY KEY,
    email VARCHAR(255) UNIQUE NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

```sql
-- migrations/20260301120000_create_users.down.sql
DROP TABLE users;
```

## 4. Lint

Check your SQL for style issues:

```bash
migraine lint
```

## 5. Preview changes

See what will be applied:

```bash
migraine diff
```

## 6. Apply

Apply migrations with a deploy tag:

```bash
migraine apply --tag v1.0.0
```

The command shows a plan and asks for confirmation. Use `--yes` to skip the prompt (for CI/CD).

## What's next?

Add more migrations as your schema evolves:

```bash
# Create another migration
migraine create --name add_user_roles

# Organize with subfolders
migraine create --name add_billing_table --folder billing

# Apply with new version tag
migraine apply --tag v1.1.0
```

### Rollback

Rollback by redeploying a previous tag. Migraine will run DOWN migrations for everything applied after that tag:

```bash
migraine apply --tag v1.0.0
```

### CI/CD

```bash
# Non-interactive mode with deploy tag
migraine apply --yes --tag v1.2.0
```

See the [User Guide](user_guide.md) for full command reference, CI/CD examples, and advanced usage.
