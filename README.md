# Migraine

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="static/images/migraine-logo-dark.svg">
  <img src="static/images/migraine-logo.svg" alt="Migraine" width="420">
</picture>

PostgreSQL migrations that work like kubectl deployments: tag every migration with your release version, roll back by redeploying a previous version.

[![GoDoc](https://godoc.org/github.com/thegorangers/migraine?status.svg)](https://godoc.org/github.com/thegorangers/migraine)
[![Go Report Card](https://goreportcard.com/badge/github.com/thegorangers/migraine)](https://goreportcard.com/report/github.com/thegorangers/migraine)

## Install

```bash
curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s
brew install thegorangers/tap/migraine
docker pull ghcr.io/thegorangers/migraine:latest
```

See [Installation Guide](docs/installation.md) for Debian/RPM, Windows, build from source.

## 30-second demo

```bash
# Initialize a project (writes migraine.yaml)
migraine init --dsn "postgres://user:pass@localhost:5432/mydb?sslmode=disable"
# Create the first migration, edit .up.sql / .down.sql, then record h2 hashes
migraine create --name create_users
$EDITOR migrations/*_create_users.up.sql migrations/*_create_users.down.sql
migraine fmt
# Apply the finalized catalogue under a release tag
migraine apply --tag v1.0.0 -y
# Ship a second migration under a new release tag
migraine create --name add_users_email
$EDITOR migrations/*_add_users_email.up.sql migrations/*_add_users_email.down.sql
migraine fmt
migraine apply --tag v1.1.0 -y
# Roll back: re-apply the older tag, migraine runs v1.1.0 .down.sql.
migraine apply --tag v1.0.0 -y
```

> **Security & backup notes:** `migraine init --dsn` writes the DSN (including
> the password) to `migraine.yaml` — do not commit it; prefer `MIGRAINE_DSN`
> in CI. Always confirm a restorable PostgreSQL backup before production
> migrations or rollbacks.

## Why migraine

- **Deploy-time tagging** — rollback = redeploy an older tag; DOWN SQL is checked before the first change.
- **Strict, read-only apply** — `apply` verifies `h2` hashes and never rewrites `changelog.yml`; unfinalized catalogues stop before any migration runs.
- **Atomic per revision, no hidden global rollback** — SQL and revision bookkeeping commit together for transactional migrations; on a mid-set failure the applied prefix stays applied.
- **Safe non-transactional recovery** — an interrupted `CONCURRENTLY` migration leaves a durable marker and blocks blind retries until you reconcile it with `migraine repair list` / `repair resolve`.
- **SQL linting** — 18 rules plus opt-in policy linters, built for PostgreSQL.

See [Production guarantees](docs/guarantees.md) for the exact failure semantics and [Repair](docs/repair.md) for the recovery runbook. Migraine supports **PostgreSQL only**.

## How it compares

[Honest comparison](docs/comparison.md) vs Atlas, Flyway, Liquibase, goose, sqitch, and golang-migrate — including where migraine is worse.

## Kubernetes operator

For GitOps-native migrations with Flux/ArgoCD, see [migraine-operator](https://github.com/thegorangers/migraine-operator) — a K8s operator that runs migrations atomically with app releases via `MigraineRelease` CRD.

## Documentation

- [Quick Start](docs/quick_start.md)
- [User Guide](docs/user_guide.md)
- [Production Guarantees](docs/guarantees.md)
- [Recovering with `migraine repair`](docs/repair.md)
- [Troubleshooting and recovery runbook](docs/troubleshooting.md)
- [Compatibility and versioning policy](docs/compatibility.md)
- Command reference: [`apply`](docs/commands/apply.md), [`fmt`](docs/commands/fmt.md), [`lint`](docs/commands/lint.md)
- [Installation](docs/installation.md)
- [Release verification](docs/release-verification.md)
- [Logo and brand guidelines](docs/brand.md)
- [Instructions for coding agents](AGENTS.md) — and the [reasoning behind them](docs/agents.md)
- [Security](SECURITY.md)

## License

MIT — see [LICENSE](LICENSE).
