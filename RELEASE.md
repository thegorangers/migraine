# Release process

1. All changes since last tag have CHANGELOG.md entries under `[Unreleased]`.
2. Move `[Unreleased]` → `[vX.Y.Z] - YYYY-MM-DD` in CHANGELOG.
3. Commit + push to master.
4. Tag: `git tag -a vX.Y.Z -m "..." && git push origin vX.Y.Z`.
5. `release.yml` auto-builds, signs, attaches SBOM.
6. (When `release-verify.yml` lands, it will also confirm signatures.)

**No release on Friday.**

## Semver discipline
- Patch — bug fixes only.
- Minor — additive backward-compat.
- Major — breaking; conversion path required from previous major.
