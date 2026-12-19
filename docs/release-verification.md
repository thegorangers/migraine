# Release verification

This page describes how `migraine` CLI release candidates are verified before publication and how consumers verify the published archives and container images. Verification always binds to an exact 40-character git commit and a `@sha256:` image digest. Floating tags such as `latest` or `alpine` are never verification input.

## Published artifacts

- CLI archives `migraine_<version>_<os>_<arch>.tar.gz` for Linux amd64, macOS amd64, and macOS arm64 (`linux/arm64` is excluded in `.goreleaser.yaml`), plus `.deb` and `.rpm` packages built by nFPM.
- `checksums.txt` (SHA-256) covering every archive, package, and source tarball, signed by GoReleaser's `signs` pipe with keyless cosign (`checksums.txt.sigstore.json`). GitHub artifact attestations are also recorded with `actions/attest` against `./dist/checksums.txt`.
- Container images `ghcr.io/thegorangers/migraine:<version>` (Chainguard static base, built with `ko`) and `ghcr.io/thegorangers/migraine:<version>-alpine` (digest-pinned Alpine 3.23 base, built from `Dockerfile.alpine` with `docker buildx` for `linux/amd64` and `linux/arm64`). Both multi-arch index digests are keyless-signed with cosign, carry SPDX SBOM attestations, and have GitHub SLSA build-provenance attestations (`actions/attest-build-provenance`).
- SPDX SBOMs (`sbom.spdx.json` and `sbom-alpine.spdx.json`) attached to the GitHub release.

A release candidate (`vX.Y.Z-rcN`) is marked as a GitHub prerelease (`prerelease: auto` in `.goreleaser.yaml`) and never moves the floating `:latest` or `:alpine` image tags.

**Verification scope:** the non-publishing dry-run builds the Chainguard tarball with `ko build --push=false --platform=linux/amd64` and the Alpine tarball from `Dockerfile.alpine` with `docker buildx build --platform=linux/amd64 --output type=docker,dest=...` (loaded locally to verify the exact candidate binary version/commit and non-root `65532:65532` user, never pushed). End-to-end consumer verification of the published multi-arch OCI image index (`linux/amd64` and `linux/arm64` manifest resolution and digest pinning) is PENDING for Task 7 clean-room acceptance.

### Alpine multi-stage build and reproducibility boundary

`Dockerfile.alpine` compiles the static Go binary on the builder's native platform (`--platform=$BUILDPLATFORM`, `GOOS`/`GOARCH` cross-compilation) and copies it into the pinned `alpine:3.23` runtime stage, which runs `apk upgrade --no-cache` before dropping to UID/GID `65532:65532`. Both `release.yml` and `scripts/release-dry-run.sh` build the Alpine artifact from this same Dockerfile, so PR and release Trivy image scans inspect the Dockerfile-built tarball (`cli-alpine.tar`) and the clean Kind smoke runs the same Dockerfile-built image.

The pinned base image digest fixes the starting rootfs, not the apk repository state: `apk upgrade --no-cache` resolves package updates from the Alpine v3.23 repository at build time, so a later rebuild of the same Git commit can pick up newer patched packages (and therefore produce a different image digest). Two consecutive clean builds against an unchanged repository state produce the same OCI manifest digest (verified locally on `linux/amd64`). The immutable contract for consumers is the **published image digest plus its cosign signature, SPDX SBOM, and SLSA provenance attestation**; run a clean-room two-build comparison on the final pipeline before each major release.

## Pre-publication gate

`release.yml` runs `verify-candidate` before the `release` and `docker` jobs:

1. Checks out the exact commit (`fetch-depth: 0`) and, on a tag push, verifies `git rev-list -n 1 <tag>` equals `github.sha`. Installs the pinned Gitleaks release via `scripts/install-gitleaks.sh` (verifying the pinned SHA-256 of the upstream checksums manifest and of the archive) and scans full Git history (`--log-opts=--all`) plus the current worktree with `scripts/scan-secrets.sh`; any finding fails closed before a publish job can start.
2. Regenerates `internal/datasource` with `sqlc generate` (pinned via `.sqlc-version`) and fails on any diff. Runs `go mod tidy` and fails if `go.mod` or `go.sum` changes.
3. Runs `scripts/test-release-verification.sh`. The intentionally invalid fixtures must all fail with a clear diagnostic before any publish step:
   - a candidate verified without a cryptographic trust root (`--cosign-key` or `--cosign-identity` is mandatory);
   - altered archive bytes or a changed checksum;
   - a release candidate tagged as `latest` or `alpine`;
   - a tag or commit mismatch against the checked-out source;
   - a missing archive, or a binary archive whose version does not match the candidate version;
   - an unsigned SBOM or provenance file, or a signed provenance file altered after signing.
4. Runs `scripts/release-dry-run.sh`, which clones the exact commit into an isolated temporary git repository, applies the candidate tag to that disposable clone, and runs the real `goreleaser release --skip=publish,announce,homebrew,sign` pipeline (binary archives, `.deb`/`.rpm` packages, syft SPDX SBOMs, and `checksums.txt`). It then builds the actual Chainguard and Alpine candidate images with `ko build --push=false`, records their real digests and SPDX SBOMs, signs the checksums, SBOMs, and provenance with an ephemeral throwaway cosign key, and verifies that `migraine version` reports the expected version and short commit. No artifact, tag, or release is ever published.
5. Scans Go dependencies with `govulncheck` and scans the source tree, Dockerfiles, manifests, and the built Chainguard and Alpine container image tarballs with Trivy (CRITICAL and HIGH findings fail the job even when no upstream fix exists yet).

The same dry-run and negative fixtures run in `test.yml` on every pull request.
Secret scanning also runs on every push and pull request in
`.github/workflows/secret-scan.yml` (checkout of the exact PR head with
`fetch-depth: 0`, read-only `contents: read` token, no Gitleaks Action license
required), uploading redacted JSON and SARIF reports as workflow artifacts
(`gitleaks-reports-<run_id>`, retained 14 days).

## Verifying a published release as a consumer

Replace `<tag>` (for example `v2.0.0-rc.1`) and `<version>` (`2.0.0-rc.1`) with the release you are installing.

### 1. Verify the checksum signature and archive checksums

```bash
set -euo pipefail
TARGET="migraine_<version>_linux_amd64.tar.gz"
gh release download <tag> --repo thegorangers/migraine \
  --pattern "$TARGET" \
  --pattern 'checksums.txt*'

cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/thegorangers/migraine/\.github/workflows/release\.yml@refs/tags/v.*$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt

# checksums.txt also lists .deb/.rpm/SBOMs; --ignore-missing skips entries not
# downloaded, and the explicit grep|sha256sum check proves the target archive
# itself was downloaded and matched its signed checksum line.
sha256sum --strict --ignore-missing --check checksums.txt
grep -E "  ${TARGET}$" checksums.txt | sha256sum --strict --check -
```

You can also verify the GitHub artifact attestation directly:

```bash
gh attestation verify --repo thegorangers/migraine migraine_<version>_linux_amd64.tar.gz
```

### 2. Check the binary version and source commit

```bash
tar xzf migraine_<version>_linux_amd64.tar.gz
./migraine version
```

The output must report the expected version and the first 7 characters of the tag commit (`git rev-list -n 1 <tag>`).

### 3. Verify the container image signature, SBOM, and provenance

```bash
cosign verify \
  --certificate-identity-regexp '^https://github.com/thegorangers/migraine/\.github/workflows/release\.yml@refs/tags/v.*$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/thegorangers/migraine:<version>

cosign verify \
  --certificate-identity-regexp '^https://github.com/thegorangers/migraine/\.github/workflows/release\.yml@refs/tags/v.*$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/thegorangers/migraine:<version>-alpine

cosign verify-attestation \
  --type spdxjson \
  --certificate-identity-regexp '^https://github.com/thegorangers/migraine/\.github/workflows/release\.yml@refs/tags/v.*$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  "ghcr.io/thegorangers/migraine:<version>"

gh attestation verify \
  --repo thegorangers/migraine \
  oci://ghcr.io/thegorangers/migraine:<version>
```

Deploy by digest rather than by tag:

```bash
docker buildx imagetools inspect ghcr.io/thegorangers/migraine:<version>
```

## Running the checks locally

```bash
task secrets-install                   # install pinned, checksum-verified Gitleaks into ./bin
task secrets-scan                      # full Git history (all refs) + worktree scan
task secrets-test                      # negative/redaction fixtures (must all be blocked)
scripts/test-release-verification.sh   # positive + negative release fixtures
scripts/release-dry-run.sh             # non-publishing snapshot build and verification
go run golang.org/x/vuln/cmd/govulncheck@v1.7.0 ./...
```

Local secret-scan reports are written to `tmp/gitleaks/` (override with
`--report-dir` or `GITLEAKS_REPORT_DIR`). All scans and artifacts use
`--redact=100`; never attach an unredacted finding to a public issue. If a
scan finds a real credential, do not rewrite history yourself — stop the
release and follow [SECURITY.md](../SECURITY.md) for private reporting and
credential rotation.

The full snapshot dry-run builds all configured targets (Linux and macOS). On machines with less than ~1 GB of free disk space, run the self-test script and a single-target build instead, since cross-compiling the standard library for all targets needs several hundred MB of linker scratch space.

## Scanning and triage process

- `govulncheck` (pinned to `v1.7.0` in the workflows) runs in `lint.yml` (`security-scan`) and `release.yml` (`verify-candidate`). A reachable vulnerability fails the build.
- Trivy (`aquasecurity/trivy-action@v0.36.0`) scans Go modules, Dockerfiles, deployment manifests, secrets, and the built container image tarballs on the same jobs. CRITICAL and HIGH findings fail the job even when no upstream fix has been published yet.
- Dependabot (`.github/dependabot.yml`) opens weekly update PRs for Go modules and GitHub Actions. Both container base images in `release.yml` are pinned by multi-arch index digest (Chainguard static and Alpine 3.23). The Go toolchain is pinned to `go1.26.12`, which clears the earlier standard library advisories.
- A finding that cannot be fixed immediately may be added to `.trivyignore` only with an owner, a linked issue explaining why the vulnerable path is unreachable or the risk is accepted, and an expiry date at most 30 days out. Expired or unexplained suppressions must be removed and the release blocked.
