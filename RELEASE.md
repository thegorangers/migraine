# Release process

1. All changes since last tag have CHANGELOG.md entries under `[Unreleased]`.
2. Move `[Unreleased]` → `[vX.Y.Z] - YYYY-MM-DD` in CHANGELOG.
3. Commit + push to master.
4. Tag: `git tag -a vX.Y.Z -m "..." && git push origin vX.Y.Z`.
5. `release.yml` auto-builds, signs, attaches SBOM.
6. `release-verify.yml` re-checks the published release: signatures, SBOM
   attestation and that the tags resolve to the digests just built.

**No release on Friday.**

## Release candidates

A change that alters what runs in a cluster gets smoke-tested there before the
real tag. Cut `vX.Y.Z-rcN`, deploy that image to dev, then tag `vX.Y.Z` once it
has run.

Any version with a hyphen is treated as a prerelease throughout: it is not
marked the latest GitHub release (`prerelease: auto` in `.goreleaser.yaml`) and
it does not move the floating `:latest` and `:alpine` image tags. That is the
whole point — `:alpine` has to keep resolving to the last real release while
the candidate is being tried, or every consumer of the floating tag is running
the candidate without having asked for it.

## Semver discipline
- Patch — bug fixes only.
- Minor — additive backward-compat.
- Major — breaking; conversion path required from previous major.
