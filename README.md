# Migraine

<img src="static/images/migraine-logo.webp?sanitize=true" alt="Migraine" width="565">

Database migration tool for PostgreSQL with deploy-time tagging, SQL linting, and declarative state management. Inspired by `kubectl apply` — tag migrations at deploy time, rollback by redeploying a previous version.

---

[![GoDoc](https://godoc.org/github.com/thegorangers/migraine?status.svg)](https://godoc.org/github.com/thegorangers/migraine)
[![Go Report Card](https://goreportcard.com/badge/github.com/thegorangers/migraine)](https://goreportcard.com/report/github.com/thegorangers/migraine)

## Why Migraine?

- **Deploy-time tagging** — tag migrations with your release version (`--tag v1.2.0`), rollback by redeploying a previous tag
- **Declarative reconciliation** — three-layer sync (local files → changelog → database), like `kubectl apply`
- **SQL linting** — 15 PostgreSQL lint rules (based on SQLFluff conventions) with ANTLR4 grammar parsing
- **Simple file structure** — flat directory with timestamp prefixes, optional subfolders for organization
- **Transaction control** — independent UP/DOWN transaction settings per migration
- **Goose migration** — import existing goose migrations with one command

## Quick Start

```bash
# Install
curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s

# Initialize a project (writes migraine.yaml)
migraine init --dsn "postgres://user:pass@localhost:5432/mydb?sslmode=disable"

# Create the first migration, edit the generated .up.sql / .down.sql, then apply
migraine create --name create_users
$EDITOR migrations/*_create_users.up.sql migrations/*_create_users.down.sql
migraine apply --tag v1.0.0 -y

# Ship a second migration under a new release tag
migraine create --name add_users_email
$EDITOR migrations/*_add_users_email.up.sql migrations/*_add_users_email.down.sql
migraine apply --tag v1.1.0 -y

# Roll the database back to the v1.0.0 snapshot — migraine runs the
# v1.1.0 .down.sql to take you from v1.1.0 to v1.0.0.
migraine apply --tag v1.0.0 -y
```

> Rollback only undoes migrations that were previously applied under a later tag. Re-applying a tag that no version of the schema has ever sat at is a no-op (`Database is already up to date`).
>
> `--yes/-y` is required for non-interactive use; without it `apply` prompts for confirmation.

## Installation

```bash
# Linux/macOS (quick install)
curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s

# macOS (Homebrew)
brew install thegorangers/tap/migraine

# Docker
docker run ghcr.io/thegorangers/migraine:latest --help
```

See [Installation Guide](docs/installation.md) for all options (Debian/RPM packages, Windows, Docker, build from source).

## Kubernetes Operator

For GitOps-native migrations with Flux/ArgoCD, see [migraine-operator](https://github.com/thegorangers/migraine-operator) — a K8s operator that runs migrations atomically with app releases via `MigraineRelease` CRD.

## Documentation

- [Quick Start](docs/quick_start.md) — get running in 5 minutes
- [User Guide](docs/user_guide.md) — full command reference and workflow examples
- [Installation](docs/installation.md) — all installation methods

## Star History

<a href="https://www.star-history.com/#thegorangers/migraine&Timeline">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=thegorangers/migraine&type=Timeline&theme=dark" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=thegorangers/migraine&type=Timeline" />
   <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=thegorangers/migraine&type=Timeline" />
 </picture>
</a>
