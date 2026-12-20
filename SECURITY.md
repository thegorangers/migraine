# Security Policy

## Supported Versions

Migraine follows the support window in
[`docs/compatibility.md`](docs/compatibility.md): the latest minor release
receives all security fixes, and the immediately preceding minor release
receives critical/high fixes for **30 days** after a new minor ships. Release
candidates (`-rc.N`) receive fixes until the corresponding stable release or
successor candidate ships.

| Version | Supported |
|---|---|
| Latest minor (`2.0.x`, plus `1.4.x` until `v2.0.0` ships; includes active `-rc.N` candidates) | ✅ |
| Immediately preceding minor (30-day overlap after the next minor ships) | ✅ (critical/high) |
| Older releases (`< 1.3.x`, early access `0.x`) | ❌ |

## Reporting a Vulnerability

Email `security@gorangers.dev` (private). Acknowledgement within 48h. Public disclosure happens after a fix is shipped, with a 30-day grace period for users to upgrade.

**Do NOT open public GitHub issues for security reports.**

Include the affected version or commit SHA, a minimal migration/changelog
reproduction, and the observed impact. Please do not include production DSN
passwords or database contents in the report.

## Scope

In scope: the migration runtime, the changelog parser and `h2` integrity
checks, the non-transactional repair journal (`migraine_repair_operations`),
SQL lint rules, the CLI surface, and the published CLI container images.

Out of scope: database-engine bugs (forward those upstream to PostgreSQL),
the security of your own CI integration, and the safety of the migration SQL
you author. For Operator RBAC, webhook, and Job-construction issues, see the
[migraine-operator security policy](https://github.com/thegorangers/migraine-operator/blob/main/SECURITY.md).

## Supply-chain and secret scanning

- Every push, pull request, and release candidate (`release.yml`
  `verify-candidate`) runs a full Git history (`--log-opts=--all`) and
  current-worktree secret scan with the official **Gitleaks CLI v8.30.1**,
  installed by `scripts/install-gitleaks.sh` after verifying both the pinned
  SHA-256 of the upstream checksums manifest and the release archive.
  Reports are written as redacted JSON/SARIF (`--redact=100`); raw secret
  values never appear in CI logs or artifacts.
- Release archives, `.deb`/`.rpm` packages, checksums, and SPDX SBOMs are
  built reproducibly where possible, signed keyless with cosign (Sigstore
  OIDC), and attested with SLSA build provenance. See
  [docs/release-verification.md](docs/release-verification.md) for consumer
  verification commands.
