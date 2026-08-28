# Migraine

<img src="static/images/migraine-logo.webp?sanitize=true" alt="Migraine" width="565">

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
# Create the first migration, edit .up.sql / .down.sql, then apply under a tag
migraine create --name create_users
$EDITOR migrations/*_create_users.up.sql migrations/*_create_users.down.sql
migraine apply --tag v1.0.0 -y
# Ship a second migration under a new release tag
migraine create --name add_users_email
$EDITOR migrations/*_add_users_email.up.sql migrations/*_add_users_email.down.sql
migraine apply --tag v1.1.0 -y
# Roll back: re-apply the older tag, migraine runs v1.1.0 .down.sql.
migraine apply --tag v1.0.0 -y
```

## Why migraine

- **Deploy-time tagging** — rollback = redeploy old tag.
- **SQL linting** — 18 rules, DDL-only enforcement.
- **Declarative reconcile** — files → changelog → DB sync, like `kubectl apply`.

## How it compares

[Honest comparison](docs/comparison.md) vs Atlas, Flyway, Liquibase, goose, sqitch, and golang-migrate — including where migraine is worse.

## Kubernetes operator

For GitOps-native migrations with Flux/ArgoCD, see [migraine-operator](https://github.com/thegorangers/migraine-operator) — a K8s operator that runs migrations atomically with app releases via `MigraineRelease` CRD.

## Documentation

- [Quick Start](docs/quick_start.md)
- [User Guide](docs/user_guide.md)
- [Installation](docs/installation.md)
- [Instructions for coding agents](AGENTS.md) — and the [reasoning behind them](docs/agents.md)
- [Security](SECURITY.md)

## License

Apache 2.0.
