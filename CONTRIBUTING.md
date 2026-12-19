# Contributing to Migraine

Thanks for your interest! Migraine is a small project maintained in spare time, so contributions — bug reports, docs fixes, features — are very welcome. This guide is intentionally short: read it once, then file the PR.

## Before you start

- **Search existing [issues](https://github.com/thegorangers/migraine/issues) and [PRs](https://github.com/thegorangers/migraine/pulls)** to avoid duplicate work.
- **Open an issue first** for anything bigger than a small bugfix or docs tweak — it saves you from writing code that won't be merged.
- For **major changes** (new commands, breaking flag changes, new storage backends, public-API additions), open an issue with the prefix `rfc:` and let the discussion settle before writing code. There's no formal RFC document — the issue thread is enough.

## Local development

### Prerequisites

- **Go** — version pinned in `go.mod` (`go 1.26.0`, `toolchain go1.26.12`).
- **[Task](https://taskfile.dev/)** — task runner.
- **golangci-lint v2.12.2** — `task lint` installs this pinned version automatically when needed.
- **Docker** — required for integration tests (testcontainers spins up Postgres).
- **sqlc** — only if you touch SQL in `internal/datasource/` (version pinned in `.sqlc-version`).
- **Gitleaks v8.30.1** — `task secrets-install` / `task secrets-scan` install the pinned, checksum-verified binary automatically.

### Build & test

```bash
go mod download
task build         # builds ./bin/migraine
task test          # unit tests under the race detector (integration: go test -tags=integration ./...)
task lint          # golangci-lint
task sqlc-check    # verify committed sqlc output matches .sql sources
task secrets-scan  # full Git history + worktree secret scan (redacted reports)
task secrets-test  # negative/redaction fixtures for the secret scanner
```

If any of these fail on `master`, that's a bug — please file an issue.

## Code style

- **`gofmt -s`** — non-negotiable. CI rejects unformatted code.
- **`golangci-lint`** — config in `.golangci.yml`. All enabled linters must pass. Don't disable linters in PRs without discussion.
- **Naming** — standard Go conventions. Exported identifiers need doc comments. Acronyms are uppercase (`URL`, `ID`, `SQL`).
- **Imports** — three groups: stdlib, third-party, `github.com/thegorangers/migraine/...`. `goimports` order, enforced by the linter.
- **Errors** — wrap with `fmt.Errorf("context: %w", err)`; combine with `errors.Join`. No bare `err.Error()` log lines.
- **Logging** — structured `log/slog`; no `fmt.Println` in library code.

## Pull request process

1. **Link an issue.** Every PR description must reference one (`Fixes #123` / `Refs #456`). Exception: trivial typo fixes.
2. **TDD encouraged.** Write the failing test first, then the fix. Bug PRs without a regression test will usually be asked to add one.
3. **CHANGELOG entry required** for anything user-visible. Add a line under `[Unreleased]` in `CHANGELOG.md` following the [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format (`Added` / `Changed` / `Fixed` / `Removed` / `Deprecated` / `Security`). Internal refactors and test-only changes can skip this.
4. **Keep PRs focused** — one logical change per PR. Split mechanical refactors from behavioral changes.
5. **Conventional Commits** for commit subjects (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `chore:`). Body optional.
6. **Pass CI** — tests, lint, build. If CI is flaky, say so in the PR; don't just re-push.

### Breaking changes

If a change alters CLI flags, command output, exit codes, file formats (changelog YAML, migration directory layout), or the `migraine_revisions` table schema, **call it out explicitly** in the PR description and CHANGELOG. Migraine follows semver post-v1.0; breaking changes need a major bump and a migration note.

## Reporting security issues

**Do not file public issues for vulnerabilities.** See [`SECURITY.md`](SECURITY.md) for the private-disclosure process.

## Getting help

- Questions: [GitHub Discussions](https://github.com/thegorangers/migraine/discussions).
- Bugs / feature requests: open an issue using the templates.

## License

By contributing, you agree your contribution is licensed under the project's MIT license (see [`LICENSE`](LICENSE)).
