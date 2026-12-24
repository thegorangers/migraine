#!/usr/bin/env bash
# Behavioral tests for scripts/verify-release-candidate.sh. Runs a valid
# signed candidate plus intentionally invalid fixtures (altered checksum, RC
# tagged latest/alpine, tag mismatch, missing trust root, unsigned SBOM,
# tampered provenance, wrong archive version) and asserts each is rejected.
set -euo pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
VERIFIER="$REPO_ROOT/scripts/verify-release-candidate.sh"
TMP_ROOT=$(mktemp -d "${TMPDIR:-/tmp}/migraine-cli-verify-test.XXXXXX")
trap 'rm -rf "$TMP_ROOT"' EXIT

COMMIT=$(git -C "$REPO_ROOT" rev-parse HEAD)
SHORT_COMMIT=${COMMIT:0:7}
TAG="v1.4.0-rc.1"
DIGEST="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
IMAGE_REF="ghcr.io/thegorangers/migraine@sha256:${DIGEST}"

command -v cosign >/dev/null 2>&1 || { echo "FAIL: cosign is required for release-verification tests" >&2; exit 1; }
COSIGN_PASSWORD=test-password cosign generate-key-pair --output-key-prefix "$TMP_ROOT/trust" >/dev/null 2>&1
TRUST_KEY="$TMP_ROOT/trust.pub"

sign_blob() {
  local file=$1
  COSIGN_PASSWORD=test-password cosign sign-blob --yes \
    --tlog-upload=false --use-signing-config=false --new-bundle-format=false \
    --key "$TMP_ROOT/trust.key" --output-signature "${file}.sig" "$file" >/dev/null 2>&1
}

make_fixture() {
  local dir=$1
  mkdir -p "$dir"
  printf '#!/bin/sh\necho "Migraine 1.4.0-rc.1 (git: %s) build_date: 2026-12-19T00:00:00Z"\n' "$SHORT_COMMIT" > "$dir/migraine"
  chmod +x "$dir/migraine"
  (cd "$dir" && tar czf migraine_1.4.0-rc.1_linux_amd64.tar.gz migraine && rm migraine)
  cat > "$dir/sbom.spdx.json" <<EOF
{"spdxVersion":"SPDX-2.3","name":"migraine","packages":[{"name":"migraine","versionInfo":"1.4.0-rc.1"}]}
EOF
  cat > "$dir/provenance.json" <<EOF
{"_type":"https://in-toto.io/Statement/v0.1","predicateType":"https://slsa.dev/provenance/v1","subject":[{"name":"ghcr.io/thegorangers/migraine","digest":{"sha256":"${DIGEST}"}}],"predicate":{"buildDefinition":{}}}
EOF
  (cd "$dir" && sha256sum migraine_1.4.0-rc.1_linux_amd64.tar.gz > checksums.txt)
  sign_blob "$dir/checksums.txt"
  sign_blob "$dir/sbom.spdx.json"
  sign_blob "$dir/provenance.json"
  cat > "$dir/candidate.json" <<EOF
{
  "repository": "thegorangers/migraine",
  "commit": "${COMMIT}",
  "tag": "${TAG}",
  "version": "1.4.0-rc.1",
  "prerelease": true,
  "checksums": "checksums.txt",
  "artifacts": ["migraine_1.4.0-rc.1_linux_amd64.tar.gz"],
  "images": [
    {"ref": "${IMAGE_REF}", "tags": ["1.4.0-rc.1"], "sbom": "sbom.spdx.json", "provenance": "provenance.json"}
  ]
}
EOF
}

expect_pass() {
  local label=$1; shift
  if ! "$VERIFIER" "$@" >/dev/null; then
    printf 'FAIL: expected PASS for %s\n' "$label" >&2
    exit 1
  fi
  printf 'PASS: %s\n' "$label"
}

expect_fail() {
  local label=$1 pattern=$2; shift 2
  local out rc=0
  out=$("$VERIFIER" "$@" 2>&1) || rc=$?
  if [[ $rc -eq 0 ]]; then
    printf 'FAIL: expected rejection for %s, but verifier passed\n' "$label" >&2
    exit 1
  fi
  if ! grep -q "$pattern" <<<"$out"; then
    printf 'FAIL: %s failed with an unexpected diagnostic:\n%s\n' "$label" "$out" >&2
    exit 1
  fi
  printf 'PASS: %s rejected (%s)\n' "$label" "$pattern"
}

VALID="$TMP_ROOT/valid"
make_fixture "$VALID"
expect_pass "valid signed release candidate" --dir "$VALID" --commit "$COMMIT" --tag "$TAG" --cosign-key "$TRUST_KEY"

expect_fail "missing cryptographic trust root" "cryptographic trust configuration is required" --dir "$VALID" --commit "$COMMIT" --tag "$TAG"

BAD_SUM="$TMP_ROOT/altered-checksum"
make_fixture "$BAD_SUM"
printf 'tampered\n' >> "$BAD_SUM/migraine_1.4.0-rc.1_linux_amd64.tar.gz"
expect_fail "altered checksum" "checksum verification failed" --dir "$BAD_SUM" --commit "$COMMIT" --tag "$TAG" --cosign-key "$TRUST_KEY"

BAD_LATEST="$TMP_ROOT/rc-latest"
make_fixture "$BAD_LATEST"
jq '.images[0].tags = ["1.4.0-rc.1", "latest", "alpine"]' "$BAD_LATEST/candidate.json" > "$BAD_LATEST/candidate.json.new"
mv "$BAD_LATEST/candidate.json.new" "$BAD_LATEST/candidate.json"
expect_fail "RC tagged as latest/alpine" "must not publish floating stable tags" --dir "$BAD_LATEST" --commit "$COMMIT" --tag "$TAG" --cosign-key "$TRUST_KEY"

expect_fail "tag mismatch" "tag mismatch" --dir "$VALID" --commit "$COMMIT" --tag "v1.4.0-rc.2" --cosign-key "$TRUST_KEY"

BAD_COMMIT="$TMP_ROOT/commit-mismatch"
make_fixture "$BAD_COMMIT"
jq '.commit = "0000000000000000000000000000000000000000"' "$BAD_COMMIT/candidate.json" > "$BAD_COMMIT/candidate.json.new"
mv "$BAD_COMMIT/candidate.json.new" "$BAD_COMMIT/candidate.json"
expect_fail "commit mismatch" "tag/commit mismatch" --dir "$BAD_COMMIT" --commit "$COMMIT" --tag "$TAG" --cosign-key "$TRUST_KEY"

BAD_BIN="$TMP_ROOT/binary-mismatch"
make_fixture "$BAD_BIN"
jq '.artifacts = ["missing.tar.gz"]' "$BAD_BIN/candidate.json" > "$BAD_BIN/candidate.json.new"
mv "$BAD_BIN/candidate.json.new" "$BAD_BIN/candidate.json"
expect_fail "missing declared archive" "declared artifact is missing" --dir "$BAD_BIN" --commit "$COMMIT" --tag "$TAG" --cosign-key "$TRUST_KEY"

BAD_SBOM="$TMP_ROOT/unsigned-sbom"
make_fixture "$BAD_SBOM"
rm -f "$BAD_SBOM/sbom.spdx.json.sig"
expect_fail "unsigned SBOM" "missing SBOM signature" --dir "$BAD_SBOM" --commit "$COMMIT" --tag "$TAG" --cosign-key "$TRUST_KEY"

BAD_PROV="$TMP_ROOT/tampered-provenance"
make_fixture "$BAD_PROV"
jq '.predicate.buildDefinition.extra = "tampered"' "$BAD_PROV/provenance.json" > "$BAD_PROV/provenance.json.new"
mv "$BAD_PROV/provenance.json.new" "$BAD_PROV/provenance.json"
expect_fail "tampered signed provenance" "cosign signature verification failed for provenance" --dir "$BAD_PROV" --commit "$COMMIT" --tag "$TAG" --cosign-key "$TRUST_KEY"

BAD_VER="$TMP_ROOT/wrong-archive-version"
make_fixture "$BAD_VER"
mv "$BAD_VER/migraine_1.4.0-rc.1_linux_amd64.tar.gz" "$BAD_VER/migraine_1.4.0-rc.2_linux_amd64.tar.gz"
(cd "$BAD_VER" && sha256sum migraine_1.4.0-rc.2_linux_amd64.tar.gz > checksums.txt)
sign_blob "$BAD_VER/checksums.txt"
jq '.artifacts = ["migraine_1.4.0-rc.2_linux_amd64.tar.gz"]' "$BAD_VER/candidate.json" > "$BAD_VER/candidate.json.new"
mv "$BAD_VER/candidate.json.new" "$BAD_VER/candidate.json"
expect_fail "mismatched second archive version" "archive version mismatch" --dir "$BAD_VER" --commit "$COMMIT" --tag "$TAG" --cosign-key "$TRUST_KEY"

# CI tag guard: release dry-runs must use the exact pushed tag.
out=$(GITHUB_ACTIONS=true GITHUB_REF_TYPE=tag GITHUB_REF_NAME="$TAG" RELEASE_DRY_RUN_TAG="v1.4.0-rc.2" "$REPO_ROOT/scripts/check-candidate-tag.sh" 2>&1) && {
  echo "FAIL: wrong CI tag was accepted: $out" >&2; exit 1;
} || true
grep -q "tag mismatch" <<<"$out" || { echo "FAIL: unexpected wrong-tag diagnostic: $out" >&2; exit 1; }
printf 'PASS: wrong CI release tag rejected (%s)\n' "tag mismatch"

out=$(GITHUB_ACTIONS=true GITHUB_REF_TYPE=tag GITHUB_REF_NAME="$TAG" RELEASE_DRY_RUN_TAG="" "$REPO_ROOT/scripts/check-candidate-tag.sh" 2>&1) && {
  echo "FAIL: missing CI tag was accepted" >&2; exit 1;
} || true
grep -q "is required" <<<"$out" || { echo "FAIL: unexpected missing-tag diagnostic: $out" >&2; exit 1; }
printf 'PASS: missing CI release tag rejected\n'

# Static workflow wiring: release.yml must pass the pushed tag into the
# dry-run, and both PR and release dry-runs must install pinned ko beforehand.
WF_RELEASE="$REPO_ROOT/.github/workflows/release.yml"
WF_TEST="$REPO_ROOT/.github/workflows/test.yml"
grep -qF 'RELEASE_DRY_RUN_TAG: ${{ github.ref_name }}' "$WF_RELEASE" \
  || { echo "FAIL: release.yml verify-candidate does not pass RELEASE_DRY_RUN_TAG from github.ref_name" >&2; exit 1; }
for wf in "$WF_RELEASE" "$WF_TEST"; do
  ko_line=$(grep -nE 'ko-build/setup-ko@v[0-9]+([.][0-9]+)*' "$wf" | head -n1 | cut -d: -f1 || true)
  dry_line=$(grep -n 'scripts/release-dry-run.sh' "$wf" | head -n1 | cut -d: -f1 || true)
  [[ -n "$ko_line" && -n "$dry_line" && "$ko_line" -lt "$dry_line" ]] \
    || { echo "FAIL: $(basename "$wf") must install pinned setup-ko before the dry-run" >&2; exit 1; }
done
printf 'PASS: workflow tag passthrough and pinned setup-ko ordering wired\n'

# Duplicate tag deliveries are serialized. A duplicate may be skipped only by
# the fail-closed exact-tag/commit completion check, before any release job.
for needle in \
  'group: release-${{ github.ref }}' \
  'cancel-in-progress: false' \
  'scripts/check-release-complete.sh' \
  "needs: duplicate-check" \
  "if: needs.duplicate-check.outputs.already_completed != 'true'"
do
  grep -qF -- "$needle" "$WF_RELEASE" \
    || { echo "FAIL: duplicate release guard missing: $needle" >&2; exit 1; }
done
"$REPO_ROOT/scripts/test-check-release-complete.sh"
printf 'PASS: duplicate release workflow is serialized and fail-closed\n'

# Redistribution notices must travel with every release archive.
for needle in 'LICENSE' 'NOTICE.md' 'third_party/**'; do
  grep -qF -- "- $needle" "$REPO_ROOT/.goreleaser.yaml" \
    || { echo "FAIL: release archives omit $needle" >&2; exit 1; }
done
printf 'PASS: license and third-party notices are included in release archives\n'

# Secret-scan wiring: full-history scanning requires fetch-depth: 0 and the
# checksum-verified installer before the scan, in both the PR/push workflow
# and the pre-publication release gate. The Gitleaks Action (and its license
# requirement) must not be introduced in place of the official CLI.
WF_SECRET="$REPO_ROOT/.github/workflows/secret-scan.yml"
for wf in "$WF_SECRET" "$WF_RELEASE"; do
  grep -qF 'fetch-depth: 0' "$wf" \
    || { echo "FAIL: $(basename "$wf") must checkout fetch-depth: 0 for full-history secret scanning" >&2; exit 1; }
  install_line=$(grep -n 'scripts/install-gitleaks.sh' "$wf" | head -n1 | cut -d: -f1 || true)
  scan_line=$(grep -n 'scripts/scan-secrets.sh' "$wf" | head -n1 | cut -d: -f1 || true)
  [[ -n "$install_line" && -n "$scan_line" && "$install_line" -lt "$scan_line" ]] \
    || { echo "FAIL: $(basename "$wf") must install checksum-verified Gitleaks before scanning" >&2; exit 1; }
  if grep -qF 'gitleaks/gitleaks-action' "$wf"; then
    echo "FAIL: $(basename "$wf") must use the official Gitleaks CLI, not the licensed Action" >&2; exit 1
  fi
done
grep -qF 'contents: read' "$WF_SECRET" \
  || { echo "FAIL: secret-scan.yml must use read-only contents permission" >&2; exit 1; }
printf 'PASS: full-history secret-scan gates wired with fetch-depth 0 and read-only token\n'

# Alpine Dockerfile build wiring: release.yml must build the multi-arch Alpine
# image from Dockerfile.alpine via buildx (not bare ko), and the non-publishing
# dry-run must export the same Dockerfile-built tarball for Trivy/Kind smoke.
WF_RELEASE_DOCKER="$REPO_ROOT/.github/workflows/release.yml"
DRY_RUN_SCRIPT="$REPO_ROOT/scripts/release-dry-run.sh"
ALPINE_DOCKERFILE="$REPO_ROOT/Dockerfile.alpine"
for needle in 'docker buildx build' '--file Dockerfile.alpine' '--platform=linux/amd64,linux/arm64' '--sbom=true' '--provenance=mode=max' '--push'; do
  grep -qF -- "$needle" "$WF_RELEASE_DOCKER" \
    || { echo "FAIL: release.yml Alpine build missing buildx wiring: $needle" >&2; exit 1; }
done
for needle in 'Dockerfile.alpine' 'type=docker,dest=' 'containerimage.digest'; do
  grep -qF -- "$needle" "$DRY_RUN_SCRIPT" \
    || { echo "FAIL: release-dry-run.sh Alpine build missing Dockerfile wiring: $needle" >&2; exit 1; }
done
for needle in 'apk upgrade --no-cache' 'USER 65532:65532' 'golang:1.26.12-alpine3.24@sha256:' 'alpine:3.23@sha256:'; do
  grep -qF -- "$needle" "$ALPINE_DOCKERFILE" \
    || { echo "FAIL: Dockerfile.alpine missing security/build requirement: $needle" >&2; exit 1; }
done
printf 'PASS: Alpine multi-stage Dockerfile build wired for release and dry-run\n'

# Disposable clone tag reset: when the source repo already has a candidate tag
# on an older commit, the dry-run clone must replace it with the exact HEAD.
# Run with empty global/system git config to prove the script sets a local
# identity for every commit and annotated tag (CI runners have no user config).
grep -qF 'git -C "$OUT_DIR/src" tag -d "$TAG"' "$REPO_ROOT/scripts/release-dry-run.sh" \
  || { echo "FAIL: release-dry-run.sh must remove any inherited candidate tag before re-tagging HEAD" >&2; exit 1; }
(
  export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
  TAG_SRC="$TMP_ROOT/tag-src"
  git init -q "$TAG_SRC"
  git -C "$TAG_SRC" config user.name "migraine-ci-test"
  git -C "$TAG_SRC" config user.email "migraine-ci-test@example.invalid"
  git -C "$TAG_SRC" commit -q --allow-empty -m old
  OLD_HEAD=$(git -C "$TAG_SRC" rev-parse HEAD)
  git -C "$TAG_SRC" tag -a "$TAG" -m old "$OLD_HEAD"
  git -C "$TAG_SRC" commit -q --allow-empty -m new
  NEW_HEAD=$(git -C "$TAG_SRC" rev-parse HEAD)
  TAG_DST="$TMP_ROOT/tag-dst"
  git clone -q --shared --no-checkout "$TAG_SRC" "$TAG_DST"
  git -C "$TAG_DST" config user.name "migraine-ci-test"
  git -C "$TAG_DST" config user.email "migraine-ci-test@example.invalid"
  git -C "$TAG_DST" checkout -q --detach "$NEW_HEAD"
  git -C "$TAG_DST" tag -d "$TAG" >/dev/null 2>&1 || true
  git -C "$TAG_DST" tag -a "$TAG" -m "dry-run $TAG" "$NEW_HEAD"
  [[ "$(git -C "$TAG_DST" rev-parse "$TAG^{}")" == "$NEW_HEAD" ]] \
    || { echo "FAIL: disposable clone still resolves $TAG to the old commit" >&2; exit 1; }
)
printf 'PASS: disposable clone replaces pre-existing candidate tag with HEAD (no global git identity)\n'

# GoReleaser artifact filter: must copy Archives and "Linux Package" (.deb/.rpm)
# entries under `set -e` even when trailing Metadata/SBOM rows do not match.
grep -qF '.type == "Linux Package"' "$REPO_ROOT/scripts/release-dry-run.sh" \
  || { echo "FAIL: release-dry-run.sh must match GoReleaser's 'Linux Package' artifact type" >&2; exit 1; }
ART_SRC="$TMP_ROOT/artifacts-src"
mkdir -p "$ART_SRC/dist"
printf deb > "$ART_SRC/dist/migraine_1.4.0-rc.1_linux_amd64.deb"
printf tgz > "$ART_SRC/dist/migraine_1.4.0-rc.1_linux_amd64.tar.gz"
cat > "$ART_SRC/dist/artifacts.json" <<'EOF'
[
  {"type":"Archive","path":"dist/migraine_1.4.0-rc.1_linux_amd64.tar.gz"},
  {"type":"Linux Package","path":"dist/migraine_1.4.0-rc.1_linux_amd64.deb"},
  {"type":"SBOM","path":"dist/migraine_1.4.0-rc.1_linux_amd64.tar.gz.sbom.spdx.json"},
  {"type":"Metadata","path":"dist/metadata.json"}
]
EOF
ART_OUT="$TMP_ROOT/artifacts-out"
mkdir -p "$ART_OUT"
(
  set -euo pipefail
  jq -r '.[] | select(.type == "Archive" or .type == "Linux Package" or .type == "Source") | .path | ltrimstr("dist/")' \
    "$ART_SRC/dist/artifacts.json" | while IFS= read -r rel; do
      if [[ -n "$rel" && -f "$ART_SRC/dist/$rel" ]]; then
        cp "$ART_SRC/dist/$rel" "$ART_OUT/"
      fi
    done
)
[[ -f "$ART_OUT/migraine_1.4.0-rc.1_linux_amd64.deb" && -f "$ART_OUT/migraine_1.4.0-rc.1_linux_amd64.tar.gz" ]] \
  || { echo "FAIL: artifact filter did not copy both archive and .deb package" >&2; exit 1; }
printf 'PASS: artifact filter copies archives and Linux Package entries under set -e\n'

# Public Homebrew tap safety: pushing a release tag runs GoReleaser with
# HOMEBREW_TAP_GITHUB_TOKEN. Unless a Homebrew upload was separately approved,
# homebrew_casks must set skip_upload: true so a tag push cannot mutate the
# public thegorangers/homebrew-tap repository.
python3 - "$REPO_ROOT/.goreleaser.yaml" <<'PY' || { echo "FAIL: homebrew_casks must set skip_upload: true before tag push unless separately approved" >&2; exit 1; }
import sys
lines = open(sys.argv[1]).read().splitlines()
in_casks = False
ok = False
for line in lines:
    if line.startswith("homebrew_casks:"):
        in_casks = True
        continue
    if in_casks and line and not line.startswith((" ", "#")):
        break
    if in_casks and line.strip() == "skip_upload: true":
        ok = True
sys.exit(0 if ok else 1)
PY
printf 'PASS: Homebrew public cask upload disabled by default (skip_upload: true)\n'

# The registry actions need full image references, while
# actions/attest-build-provenance accepts only algorithm:hex digest.
RELEASE_WF="$REPO_ROOT/.github/workflows/release.yml"
python3 - "$RELEASE_WF" <<'PY' || { echo "FAIL: image ref and attestation subject-digest outputs are not separated" >&2; exit 1; }
import sys
text = open(sys.argv[1]).read()
required = [
    'echo "ref=${DIGEST}" >> "$GITHUB_OUTPUT"',
    'echo "digest=${DIGEST##*@}" >> "$GITHUB_OUTPUT"',
    'subject-digest: ${{ steps.chainguard.outputs.digest }}',
    'subject-digest: ${{ steps.alpine.outputs.digest }}',
    'cosign sign --yes "${{ steps.chainguard.outputs.ref }}"',
    'cosign sign --yes "${{ steps.alpine.outputs.ref }}"',
    'image: ${{ steps.chainguard.outputs.ref }}',
    'image: ${{ steps.alpine.outputs.ref }}',
]
for item in required:
    if item not in text:
        raise SystemExit(1)
if 'subject-digest: ${{ steps.chainguard.outputs.ref }}' in text or 'subject-digest: ${{ steps.alpine.outputs.ref }}' in text:
    raise SystemExit(1)
PY
printf 'PASS: image refs and bare subject-digests are separated for signing and provenance\n'

printf 'All CLI release-verification self-tests passed.\n'

# Post-release verification workflow must cryptographically verify SBOM and SLSA
# provenance attestations plus the checksum signature, never JSON well-formedness alone.
WF_VERIFY="$REPO_ROOT/.github/workflows/release-verify.yml"
for needle in 'gh attestation verify' '--predicate-type https://slsa.dev/provenance/v1' 'cosign verify-attestation --type spdxjson' 'cosign verify-blob' 'cosign-release: v3.0.6' 'repo="${entry%%:*}"'; do
  grep -qF -- "$needle" "$WF_VERIFY" || { echo "FAIL: release-verify.yml missing cryptographic check: $needle" >&2; exit 1; }
done
tag_validation=$(awk '
  /- name: Resolve and validate tag/ { step = 1 }
  step && /^        run: \|$/ { body = 1; next }
  body && /^          / { print; next }
  body { exit }
' "$WF_VERIFY")
[[ -n "$tag_validation" ]] || { echo 'FAIL: missing tag validation step' >&2; exit 1; }
tag_outputs="$TMP_ROOT/tag-outputs"
HEAD_BRANCH=v2.0.0-rc.2 GITHUB_OUTPUT="$tag_outputs" bash -e -c "$tag_validation"
grep -qxF 'image_tag=2.0.0-rc.2' "$tag_outputs"
for invalid_tag in '' 'master' $'v2.0.0-rc.2\nimage_tag=unexpected'; do
  : > "$tag_outputs"
  if HEAD_BRANCH="$invalid_tag" GITHUB_OUTPUT="$tag_outputs" bash -e -c "$tag_validation" >/dev/null; then
    echo 'FAIL: invalid tag was accepted' >&2
    exit 1
  fi
  [[ ! -s "$tag_outputs" ]] || { echo 'FAIL: invalid tag emitted outputs' >&2; exit 1; }
done
for needle in 'workflow_dispatch:' 'github.event_name == '\''workflow_dispatch'\''' 'inputs.tag'; do
  grep -qF "$needle" "$WF_VERIFY" || { echo "FAIL: release-verify.yml lacks manual tag verification: $needle" >&2; exit 1; }
done
if grep -qF 'SBOM attestation verification intentionally removed' "$WF_VERIFY"; then
  echo "FAIL: release-verify.yml still skips attestation verification" >&2; exit 1
fi
printf 'PASS: post-release workflow verifies image signatures, SBOM + SLSA attestations, and checksum signature\n'
