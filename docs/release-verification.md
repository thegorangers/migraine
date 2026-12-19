# Release verification

This page describes how `migraine` CLI release candidates are verified before publication and how consumers verify the published archives and container images. Verification always binds to an exact 40-character git commit and a `@sha256:` image digest. Floating tags such as `latest` or `alpine` are never verification input.

## Published artifacts

- CLI archives `migraine_<version>_<os>_<arch>.tar.gz` for Linux amd64, Linux arm64 (via `.goreleaser.yaml` ignore rules as applicable), macOS amd64, and macOS arm64, plus `.deb` and `.rpm` packages built by nFPM.
- `checksums.txt` (SHA-256) covering every archive, package, and source tarball, signed by GoReleaser's `signs` pipe with keyless cosign (`checksums.txt.sig` and `checksums.txt.pem`). GitHub artifact attestations are also recorded with `actions/attest` against `./dist/checksums.txt`.
- Container images `ghcr.io/thegorangers/migraine:<version>` (Chainguard static base) and `ghcr.io/thegorangers/migraine:<version>-alpine` (digest-pinned Alpine 3.21 base). Both multi-arch index digests are keyless-signed with cosign, carry SPDX SBOM attestations, and have GitHub SLSA build-provenance attestations (`actions/attest-build-provenance`).
- SPDX SBOMs (`sbom.spdx.json` and `sbom-alpine.spdx.json`) attached to the GitHub release.

A release candidate (`vX.Y.Z-rcN`) is marked as a GitHub prerelease (`prerelease: auto` in `.goreleaser.yaml`) and never moves the floating `:latest` or `:alpine` image tags.

## Pre-publication gate

`release.yml` runs `verify-candidate` before the `release` and `docker` jobs:

1. Checks out the exact commit and, on a tag push, verifies `git rev-list -n 1 <tag>` equals `github.sha`.
2. Regenerates `internal/datasource` with `sqlc generate` (pinned via `.sqlc-version`) and fails on any diff. Runs `go mod tidy` and fails if `go.mod` or `go.sum` changes.
3. Runs `scripts/test-release-verification.sh`. The intentionally invalid fixtures must all fail with a clear diagnostic before any publish step:
   - altered archive bytes or a changed checksum;
   - a release candidate tagged as `latest` or `alpine`;
   - a tag or commit mismatch against the checked-out source;
   - a missing archive declared in the candidate manifest.
4. Runs `scripts/release-dry-run.sh`, which builds from a clean `git archive HEAD` copy using `goreleaser release --snapshot` (archives, syft SPDX SBOMs, and `checksums.txt`), signs the checksums with an ephemeral throwaway cosign key, extracts the Linux binary, and checks that `migraine version` reports the expected version and short commit. Snapshot mode never publishes artifacts or creates a GitHub release.
5. Scans Go dependencies with `govulncheck` and the source tree, Dockerfiles, and manifests with Trivy (CRITICAL and HIGH findings with available fixes fail the job).

The same dry-run and negative fixtures run in `test.yml` on every pull request.

## Verifying a published release as a consumer

Replace `<tag>` (for example `v1.4.0-rc.1`) and `<version>` (`1.4.0-rc.1`) with the release you are installing.

### 1. Verify the checksum signature and archive checksums

```bash
gh release download <tag> --repo thegorangers/migraine \
  --pattern 'migraine_*.tar.gz' \
  --pattern 'checksums.txt*'

cosign verify-blob --new-bundle-format=false \
  --certificate checksums.txt.pem \
  --certificate-identity-regexp '^https://github.com/thegorangers/migraine/\.github/workflows/release\.yml@refs/tags/v.*$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --signature checksums.txt.sig \
  checksums.txt

sha256sum --strict --check checksums.txt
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
scripts/test-release-verification.sh   # positive + negative fixtures
scripts/release-dry-run.sh             # non-publishing snapshot build and verification
go run golang.org/x/vuln/cmd/govulncheck@v1.7.0 ./...
```

The full snapshot dry-run builds all configured targets (Linux and macOS). On machines with less than ~1 GB of free disk space, run the self-test script and a single-target build instead, since cross-compiling the standard library for all targets needs several hundred MB of linker scratch space.

## Scanning and triage process

- `govulncheck` (pinned to `v1.7.0` in the workflows) runs in `lint.yml` (`security-scan`) and `release.yml` (`verify-candidate`). A reachable vulnerability fails the build.
- Trivy (`aquasecurity/trivy-action@0.36.0`) scans Go modules, Dockerfiles, deployment manifests, and secrets on the same jobs. CRITICAL and HIGH findings with an available fix fail the job (`ignore-unfixed: true`).
- Dependabot (`.github/dependabot.yml`) opens weekly update PRs for Go modules and GitHub Actions. The Alpine base image in `release.yml` is pinned by index digest; the Chainguard static base should be pinned by digest once the registry is reachable from the release runner.
- A finding that cannot be fixed immediately may be added to `.trivyignore` only with an owner, a linked issue explaining why the vulnerable path is unreachable or the risk is accepted, and an expiry date at most 30 days out. Expired or unexplained suppressions must be removed and the release blocked.
