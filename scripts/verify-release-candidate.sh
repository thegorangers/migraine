#!/usr/bin/env bash
# Consumer-like verification of a migraine CLI release candidate before any
# publication. Checks the exact commit and tag, sha256 checksums of every
# archive, the version reported by the extracted binary, digest-pinned image
# references, SPDX SBOMs, SLSA provenance, and (optionally) a cosign signature
# on checksums.txt. Never publishes artifacts, tags, or GitHub releases.
#
# Usage:
#   scripts/verify-release-candidate.sh --dir DIR --commit SHA [--tag TAG]
#                                       [--cosign-key PUBLIC_KEY]
set -euo pipefail

fail() {
  printf 'FAIL: %s\n' "$*" >&2
  exit 1
}

CANDIDATE_DIR=""
EXPECTED_COMMIT=""
EXPECTED_TAG=""
COSIGN_KEY=""
COSIGN_IDENTITY=""

while (($# > 0)); do
  case "$1" in
    --dir) CANDIDATE_DIR="${2:-}"; shift 2 ;;
    --commit) EXPECTED_COMMIT="${2:-}"; shift 2 ;;
    --tag) EXPECTED_TAG="${2:-}"; shift 2 ;;
    --cosign-key) COSIGN_KEY="${2:-}"; shift 2 ;;
    --cosign-identity) COSIGN_IDENTITY="${2:-}"; shift 2 ;;
    -h|--help)
      sed -n '1,12p' "$0"
      exit 0
      ;;
    *) fail "unknown argument: $1" ;;
  esac
done

[[ -n "$CANDIDATE_DIR" && -d "$CANDIDATE_DIR" ]] || fail "--dir must point to an existing candidate directory"
[[ "$EXPECTED_COMMIT" =~ ^[0-9a-f]{40}$ ]] || fail "--commit must be an exact 40-character lowercase git SHA"
if [[ -z "$COSIGN_KEY" && -z "$COSIGN_IDENTITY" ]]; then
  fail "cryptographic trust configuration is required (--cosign-key for dry-runs or --cosign-identity for published releases)"
fi
if [[ -n "$COSIGN_KEY" && -n "$COSIGN_IDENTITY" ]]; then
  fail "pass either --cosign-key or --cosign-identity, not both"
fi
command -v jq >/dev/null 2>&1 || fail "jq is required to validate the candidate manifest and SBOM"
command -v cosign >/dev/null 2>&1 || fail "cosign is required for signature and attestation verification"

MANIFEST="$CANDIDATE_DIR/candidate.json"
[[ -f "$MANIFEST" ]] || fail "missing candidate manifest: $MANIFEST"
jq -e . "$MANIFEST" >/dev/null 2>&1 || fail "candidate manifest is not valid JSON: $MANIFEST"

# 1. Exact commit and tag identity.
CAND_COMMIT=$(jq -r '.commit // ""' "$MANIFEST")
CAND_TAG=$(jq -r '.tag // ""' "$MANIFEST")
CAND_VERSION=$(jq -r '.version // ""' "$MANIFEST")
CAND_PRERELEASE=$(jq -r '.prerelease // false' "$MANIFEST")

[[ "$CAND_COMMIT" == "$EXPECTED_COMMIT" ]] \
  || fail "tag/commit mismatch: candidate commit ${CAND_COMMIT:-<empty>} does not match checked-out commit ${EXPECTED_COMMIT}"
[[ -n "$CAND_TAG" && -n "$CAND_VERSION" ]] || fail "candidate manifest must set non-empty tag and version"
[[ "$CAND_TAG" == "v${CAND_VERSION}" ]] \
  || fail "tag mismatch: tag '${CAND_TAG}' does not match version 'v${CAND_VERSION}'"
if [[ -n "$EXPECTED_TAG" && "$CAND_TAG" != "$EXPECTED_TAG" ]]; then
  fail "tag mismatch: candidate tag '${CAND_TAG}' does not match requested tag '${EXPECTED_TAG}'"
fi

IS_PRERELEASE=false
[[ "$CAND_VERSION" == *-* ]] && IS_PRERELEASE=true
[[ "$CAND_PRERELEASE" == "$IS_PRERELEASE" ]] \
  || fail "release metadata mismatch: version '${CAND_VERSION}' prerelease=${IS_PRERELEASE} but manifest says prerelease=${CAND_PRERELEASE}"

# 2. Release candidates must not move the floating :latest or :alpine tags.
if [[ "$IS_PRERELEASE" == true ]]; then
  FLOATING=$(jq -r '[.images[]?.tags[]? | select(. == "latest" or . == "alpine" or . == "stable")] | join(",")' "$MANIFEST")
  [[ -z "$FLOATING" ]] || fail "release candidate ${CAND_TAG} must not publish floating stable tags: ${FLOATING}"
fi

# 3. Checksums must cover every declared archive and match its bytes.
CHECKSUMS_REL=$(jq -r '.checksums // "checksums.txt"' "$MANIFEST")
CHECKSUMS_FILE="$CANDIDATE_DIR/$CHECKSUMS_REL"
[[ -f "$CHECKSUMS_FILE" && -s "$CHECKSUMS_FILE" ]] || fail "missing or empty checksums file: $CHECKSUMS_FILE"

ARCHIVE_COUNT=0
CLI_ARCHIVE_COUNT=0
while IFS= read -r rel; do
  [[ -n "$rel" ]] || continue
  ARCHIVE_COUNT=$((ARCHIVE_COUNT + 1))
  [[ -f "$CANDIDATE_DIR/$rel" ]] || fail "declared artifact is missing: $rel"
  awk -v f="$rel" '$2 == f || $2 == "*" f { found=1 } END { exit !found }' "$CHECKSUMS_FILE" \
    || fail "checksums file does not cover declared artifact: $rel"
  base=$(basename "$rel")
  # Every CLI binary archive (not just the first) must carry the exact
  # candidate version in its release filename.
  if [[ "$base" == migraine_*_linux_*.tar.gz || "$base" == migraine_*_darwin_*.tar.gz ]]; then
    CLI_ARCHIVE_COUNT=$((CLI_ARCHIVE_COUNT + 1))
    [[ "$base" == migraine_"${CAND_VERSION}"_* ]] \
      || fail "archive version mismatch: '${base}' does not match candidate version '${CAND_VERSION}'"
  fi
done < <(jq -r '(.artifacts // [])[]' "$MANIFEST")
(( CLI_ARCHIVE_COUNT > 0 )) || fail "candidate manifest declares no CLI binary archives"

if ! (cd "$CANDIDATE_DIR" && sha256sum --strict --check "$CHECKSUMS_REL" >/dev/null 2>&1); then
  fail "checksum verification failed: $CHECKSUMS_REL does not match the candidate archives"
fi

# 4. Extract a host-native archive and check the binary's own version report
# against the verified commit and version. Cross-architecture archives in the
# same candidate (e.g. darwin/arm64 on a linux/amd64 host) are still verified
# by checksum above but cannot be executed locally.
HOST_OS=$(uname -s | tr '[:upper:]' '[:lower:]')
HOST_ARCH=$(uname -m)
case "$HOST_ARCH" in
  x86_64) HOST_ARCH=amd64 ;;
  aarch64|arm64) HOST_ARCH=arm64 ;;
esac
NATIVE_ARCHIVE=$(jq -r --arg os "$HOST_OS" --arg arch "$HOST_ARCH" \
  '[.artifacts[] | select(endswith("_\($os)_\($arch).tar.gz"))] | first // ""' "$MANIFEST")
if [[ -n "$NATIVE_ARCHIVE" ]]; then
  command -v tar >/dev/null 2>&1 || fail "tar is required to inspect the CLI archive"
  VERIFY_TMP=$(mktemp -d "${TMPDIR:-/tmp}/migraine-cli-verify.XXXXXX")
  trap 'rm -rf "$VERIFY_TMP"' EXIT
  tar -xzf "$CANDIDATE_DIR/$NATIVE_ARCHIVE" -C "$VERIFY_TMP"
  BIN_PATH=$(find "$VERIFY_TMP" -type f -name migraine | head -n1)
  [[ -n "$BIN_PATH" ]] || fail "archive $NATIVE_ARCHIVE does not contain the migraine binary"
  chmod +x "$BIN_PATH"
  VERSION_OUT=$("$BIN_PATH" version 2>&1) || fail "migraine binary failed to run 'version': $VERSION_OUT"
  SHORT_COMMIT=${EXPECTED_COMMIT:0:7}
  [[ "$VERSION_OUT" == *"Migraine ${CAND_VERSION} (git: ${SHORT_COMMIT})"* ]] \
    || fail "binary version mismatch: got '${VERSION_OUT}', expected Migraine ${CAND_VERSION} (git: ${SHORT_COMMIT})"
fi

# 5. Every image reference must be digest-pinned, with a valid SPDX SBOM and a
# SLSA provenance statement whose subject matches that digest.
IMAGE_COUNT=$(jq '.images | length' "$MANIFEST")
[[ "$IMAGE_COUNT" -gt 0 ]] || fail "candidate manifest declares no container images"

while IFS=$'\t' read -r ref sbom_rel prov_rel; do
  [[ "$ref" =~ @sha256:([0-9a-f]{64})$ ]] || fail "image reference '${ref}' must be pinned by @sha256 digest"
  digest="${BASH_REMATCH[1]}"
  [[ -n "$sbom_rel" && -f "$CANDIDATE_DIR/$sbom_rel" ]] || fail "missing SBOM '${sbom_rel}' for ${ref}"
  jq -e '.spdxVersion | startswith("SPDX-")' "$CANDIDATE_DIR/$sbom_rel" >/dev/null 2>&1 \
    || fail "SBOM ${sbom_rel} is not valid SPDX JSON"
  jq -e '(.packages | type == "array") and (.packages | length > 0)' "$CANDIDATE_DIR/$sbom_rel" >/dev/null 2>&1 \
    || fail "SBOM ${sbom_rel} contains no packages"

  [[ -n "$prov_rel" && -f "$CANDIDATE_DIR/$prov_rel" ]] || fail "missing provenance '${prov_rel}' for ${ref}"
  jq -e --arg d "$digest" '
    ((._type // "") | startswith("https://in-toto.io/Statement/"))
    and ((.predicateType // "") | contains("slsa.dev/provenance"))
    and any(.subject[]?; .digest.sha256 == $d)
  ' "$CANDIDATE_DIR/$prov_rel" >/dev/null 2>&1 \
    || fail "provenance ${prov_rel} is not a valid SLSA statement for image digest sha256:${digest}"

  if [[ -n "$COSIGN_KEY" ]]; then
    [[ -f "$CANDIDATE_DIR/${sbom_rel}.sig" ]] || fail "missing SBOM signature: ${sbom_rel}.sig"
    [[ -f "$CANDIDATE_DIR/${prov_rel}.sig" ]] || fail "missing provenance signature: ${prov_rel}.sig"
    cosign verify-blob --new-bundle-format=false --insecure-ignore-tlog \
      --key "$COSIGN_KEY" --signature "$CANDIDATE_DIR/${sbom_rel}.sig" "$CANDIDATE_DIR/$sbom_rel" >/dev/null 2>&1 \
      || fail "cosign signature verification failed for SBOM ${sbom_rel}"
    cosign verify-blob --new-bundle-format=false --insecure-ignore-tlog \
      --key "$COSIGN_KEY" --signature "$CANDIDATE_DIR/${prov_rel}.sig" "$CANDIDATE_DIR/$prov_rel" >/dev/null 2>&1 \
      || fail "cosign signature verification failed for provenance ${prov_rel}"
  fi
done < <(jq -r '.images[] | [.ref, (.sbom // ""), (.provenance // "")] | @tsv' "$MANIFEST")

# 6. Signature and authenticated attestation verification. Local dry-runs pass
# an ephemeral public key (--cosign-key); published releases verify keyless
# OIDC signatures and attestations against the GitHub Actions identity.
if [[ -n "$COSIGN_KEY" ]]; then
  [[ -f "$CHECKSUMS_FILE.sig" ]] || fail "missing checksum signature: ${CHECKSUMS_FILE}.sig"
  cosign verify-blob --new-bundle-format=false --insecure-ignore-tlog \
    --key "$COSIGN_KEY" --signature "${CHECKSUMS_FILE}.sig" "$CHECKSUMS_FILE" >/dev/null 2>&1 \
    || fail "cosign signature verification failed for ${CHECKSUMS_FILE}"
else
  [[ -f "${CHECKSUMS_FILE}.sigstore.json" ]] \
    || fail "published candidate must include ${CHECKSUMS_FILE}.sigstore.json"
  cosign verify-blob \
    --bundle "${CHECKSUMS_FILE}.sigstore.json" \
    --certificate-identity-regexp "$COSIGN_IDENTITY" \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    "$CHECKSUMS_FILE" >/dev/null 2>&1 \
    || fail "keyless cosign signature verification failed for ${CHECKSUMS_FILE}"
  while IFS= read -r ref; do
    cosign verify \
      --certificate-identity-regexp "$COSIGN_IDENTITY" \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      "$ref" >/dev/null 2>&1 \
      || fail "keyless cosign signature verification failed for ${ref}"
    cosign verify-attestation --type spdxjson \
      --certificate-identity-regexp "$COSIGN_IDENTITY" \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      "$ref" >/dev/null 2>&1 \
      || fail "authenticated SPDX SBOM attestation verification failed for ${ref}"
    cosign verify-attestation --type slsaprovenance1 \
      --certificate-identity-regexp "$COSIGN_IDENTITY" \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      "$ref" >/dev/null 2>&1 \
      || fail "authenticated SLSA provenance attestation verification failed for ${ref}"
  done < <(jq -r '.images[].ref' "$MANIFEST")
fi

printf 'OK: candidate %s (%s) verified: %d artifact(s) (%d CLI archives), %d image(s)\n' "$CAND_TAG" "$EXPECTED_COMMIT" "$ARCHIVE_COUNT" "$CLI_ARCHIVE_COUNT" "$IMAGE_COUNT"
