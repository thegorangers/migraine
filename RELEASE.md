# Release process

1. All changes since last tag have CHANGELOG.md entries under `[Unreleased]`.
2. Move `[Unreleased]` → `[vX.Y.Z] - YYYY-MM-DD` in CHANGELOG.
3. Commit + push to master.
4. Tag: `git tag -a vX.Y.Z -m "..." && git push origin vX.Y.Z`.
5. `release.yml` auto-builds, signs, attaches SBOMs and SLSA provenance, and
   publishes the `.tar.gz`, `.deb`, and `.rpm` artifacts listed in
   [docs/compatibility.md](docs/compatibility.md).
6. `release-verify.yml` re-checks the published release: signatures, SBOM
   attestation and that the tags resolve to the digests just built.

Before tagging, run the local non-publishing gates on a clean checkout:

```bash
task lint                                # golangci-lint (pinned v2.12.2)
task test                                # unit tests under the race detector
task sqlc-check                          # committed sqlc output matches .sql sources
task secrets-scan                        # full Git history (all refs) + worktree Gitleaks scan
task secrets-test                        # negative/redaction fixtures for the secret scanner
./scripts/test-release-verification.sh   # positive + negative consumer fixtures
./scripts/release-dry-run.sh             # real GoReleaser + ko build, ephemeral signing, consumer verification
```

`release.yml` repeats the full-history Gitleaks scan (with `fetch-depth: 0`)
in `verify-candidate` before any publish job can start. Release artifacts are
signed keyless with cosign, and `release-verify.yml` independently verifies
the image signatures, SLSA provenance and SPDX SBOM attestations against
immutable image digests, plus the signed `checksums.txt` bundle.

`release-dry-run.sh` tags a disposable local clone with the exact candidate
tag (replacing any inherited ref in that clone only) and never pushes images,
tags, or releases. Homebrew cask publication is disabled by default
(`skip_upload: true` in `.goreleaser.yaml`) and requires separate explicit
approval before flipping to `false`.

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
