# Compatibility and versioning policy

This page defines the supported formats, tracking schema, container variants,
platforms, and support windows for the Migraine v2 line (`v2.0.0`, candidate
`v2.0.0-rc.1`; the earlier `v1.4.0-rc.1` tag points to baseline `af6f880`).

## Compatibility matrix

| Surface | Supported versions / formats | Notes |
| --- | --- | --- |
| Migraine CLI | `v2.0.0` line (candidate will be tagged `v2.0.0-rc.1`); upgrade from `v1.3.0` verified | Strict `h2` catalogue verification and the durable repair journal are standard in the v2.0 line. |
| `migraine-operator` | Operator `v2.0.0` (CRD `v1` storage + conversion hub); works with Operator `v1.6.0` | Pin `spec.migraineImage` to an explicit released CLI tag or `@sha256:` digest rather than the floating `:alpine` default. |
| Changelog format (`changelog.yml`) | `h2:` hashes (SHA-256 of raw file bytes, base64-encoded); optional top-level `version:` tag fallback | `apply` is strict and read-only: unfilled hashes, stale hashes, orphan files, or duplicate names stop the run. Run `migraine fmt` in the repository before building the artifact. |
| Tracking schema (PostgreSQL) | `migraine_revisions` + `migraine_repair_operations` | Auto-created by CLI `>= v1.4.0`. Existing `v1.3.x` / `v1.4.0-rc.1` revision rows are preserved. Do not edit tracking tables manually. |
| PostgreSQL | `14+` (verified on `16-alpine`) | PostgreSQL only; other databases are not supported. Uses advisory locks for single-writer serialization. |
| Go toolchain (building from source) | Go `1.26+` (`toolchain go1.26.12` in `go.mod`); `sqlc` version in `.sqlc-version` (`v1.30.0`) | Older Go toolchains are not supported for building this release. |
| Secret-scanning toolchain (contributors/CI) | Gitleaks `v8.30.1` (`.gitleaks-version`) | Installed via `scripts/install-gitleaks.sh` with pinned checksums-manifest + archive SHA-256 verification; no Gitleaks Action license required. |

## Release artifacts and image variants

- **Linux `amd64`:** `.tar.gz`, `.deb`, and `.rpm`.
- **macOS `amd64` and `arm64`:** `.tar.gz`.
- **Windows:** build from source (see [installation.md](installation.md#windows)).
- **Linux `arm64` container images:** built by `ko` for multi-arch clusters,
  but Linux `arm64` is excluded from the binary archive matrix in
  `.goreleaser.yaml`.
- **Chainguard static** (`:<version>`, and `:latest` for stable releases):
  minimal distroless-style image; default for production.
- **Alpine** (`:<version>-alpine`, and `:alpine` for stable releases): includes
  a shell, useful for debugging and Helm/Kubernetes init-container tooling.
  Built from `Dockerfile.alpine` (pinned `alpine:3.23` base + `apk upgrade
  --no-cache`, runs as non-root UID/GID `65532:65532`).

Every release archive and image is accompanied by a SHA-256 `checksums.txt`,
SPDX SBOM, and SLSA provenance. Release candidates (any version containing a
hyphen) never move the floating `:latest` or `:alpine` tags. Verification
commands are in [release-verification.md](release-verification.md).

## Semver and support windows

- **Patch (`2.0.x`)** — bug fixes only; no breaking CLI flag, output, exit-code,
  changelog, or tracking-schema changes.
- **Minor (`2.x.0`)** — additive, backward-compatible commands or flags.
- **Major (`2.0.0`, future `3.0.0`)** — breaking CLI or tracking-schema changes,
  with a tested migration path from the previous major. Under this published
  policy, `apply` rejecting previously accepted catalogues with unfilled
  hashes is a breaking behavior change and therefore ships as `v2.0.0`.

Security fixes are provided for the latest minor release and for the
immediately preceding minor release during a **30-day** overlap after a new
minor ships. Older releases are unsupported. To report a vulnerability
privately, follow [SECURITY.md](../SECURITY.md).

## Backup warning

Migraine does not replace PostgreSQL backups or point-in-time recovery (PITR).
Before applying or rolling back migrations in production, confirm a recent,
restorable backup and test your recovery procedure. For recovery from a
partial non-transactional migration, see [repair.md](repair.md) and
[troubleshooting.md](troubleshooting.md).
