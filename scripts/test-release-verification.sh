#!/usr/bin/env bash
# Behavioral tests for scripts/verify-release-candidate.sh. Runs a valid
# candidate plus intentionally invalid fixtures (altered checksum, RC tagged
# latest/alpine, tag mismatch) and asserts each invalid fixture is rejected.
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
expect_pass "valid release candidate" --dir "$VALID" --commit "$COMMIT" --tag "$TAG"

BAD_SUM="$TMP_ROOT/altered-checksum"
make_fixture "$BAD_SUM"
printf 'tampered\n' >> "$BAD_SUM/migraine_1.4.0-rc.1_linux_amd64.tar.gz"
expect_fail "altered checksum" "checksum verification failed" --dir "$BAD_SUM" --commit "$COMMIT" --tag "$TAG"

BAD_LATEST="$TMP_ROOT/rc-latest"
make_fixture "$BAD_LATEST"
jq '.images[0].tags = ["1.4.0-rc.1", "latest", "alpine"]' "$BAD_LATEST/candidate.json" > "$BAD_LATEST/candidate.json.new"
mv "$BAD_LATEST/candidate.json.new" "$BAD_LATEST/candidate.json"
expect_fail "RC tagged as latest/alpine" "must not publish floating stable tags" --dir "$BAD_LATEST" --commit "$COMMIT" --tag "$TAG"

expect_fail "tag mismatch" "tag mismatch" --dir "$VALID" --commit "$COMMIT" --tag "v1.4.0-rc.2"

BAD_COMMIT="$TMP_ROOT/commit-mismatch"
make_fixture "$BAD_COMMIT"
jq '.commit = "0000000000000000000000000000000000000000"' "$BAD_COMMIT/candidate.json" > "$BAD_COMMIT/candidate.json.new"
mv "$BAD_COMMIT/candidate.json.new" "$BAD_COMMIT/candidate.json"
expect_fail "commit mismatch" "tag/commit mismatch" --dir "$BAD_COMMIT" --commit "$COMMIT" --tag "$TAG"

BAD_BIN="$TMP_ROOT/binary-mismatch"
make_fixture "$BAD_BIN"
jq '.artifacts = ["missing.tar.gz"]' "$BAD_BIN/candidate.json" > "$BAD_BIN/candidate.json.new"
mv "$BAD_BIN/candidate.json.new" "$BAD_BIN/candidate.json"
expect_fail "missing declared archive" "declared archive is missing" --dir "$BAD_BIN" --commit "$COMMIT" --tag "$TAG"

printf 'All CLI release-verification self-tests passed.\n'
