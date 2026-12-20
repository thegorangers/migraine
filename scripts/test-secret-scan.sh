#!/usr/bin/env bash
# Negative and redaction tests for scripts/scan-secrets.sh and
# scripts/install-gitleaks.sh. Uses synthetic credentials built from string
# fragments so no secret-shaped literal lives in this repository's tree.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="$(tr -d '[:space:]' < "${ROOT_DIR}/.gitleaks-version")"
VER_NUM="${VERSION#v}"

fail() {
  printf 'FAIL: %s\n' "$*" >&2
  exit 1
}

command -v jq >/dev/null 2>&1 || fail "jq is required for redaction assertions"

TMP_ROOT="$(mktemp -d)"
trap 'rm -rf "$TMP_ROOT"' EXIT

export GITLEAKS_BIN="${GITLEAKS_BIN:-${ROOT_DIR}/bin/gitleaks}"
if [[ ! -x "$GITLEAKS_BIN" ]]; then
  "${ROOT_DIR}/scripts/install-gitleaks.sh" -b "${ROOT_DIR}/bin"
fi

# Synthetic GitHub PAT: not a real credential, and split so this script does
# not itself trigger the scanner on the repository worktree.
SYNTHETIC_PAT="ghp_$(printf 'a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2')"

# 1. Clean repository passes both full-history and worktree scans.
CLEAN_REPO="${TMP_ROOT}/clean"
mkdir -p "$CLEAN_REPO"
git -C "$CLEAN_REPO" init -q
git -C "$CLEAN_REPO" config user.email "secret-scan-test@example.invalid"
git -C "$CLEAN_REPO" config user.name "Secret Scan Test"
printf 'SELECT 1;\n' > "${CLEAN_REPO}/query.sql"
git -C "$CLEAN_REPO" add query.sql
git -C "$CLEAN_REPO" commit -qm "clean fixture"

if ! "${ROOT_DIR}/scripts/scan-secrets.sh" --source "$CLEAN_REPO" \
  --report-dir "${TMP_ROOT}/reports-clean" --sarif >"${TMP_ROOT}/clean.log" 2>&1; then
  cat "${TMP_ROOT}/clean.log" >&2
  fail "clean repository was flagged by Gitleaks"
fi
jq -e 'length == 0' "${TMP_ROOT}/reports-clean/gitleaks-history.json" >/dev/null \
  || fail "clean history report was not empty"
[[ -s "${TMP_ROOT}/reports-clean/gitleaks-history.sarif" ]] \
  || fail "SARIF report was not generated"

# 2. Committed synthetic secret must fail the full-history scan and be redacted.
git -C "$CLEAN_REPO" checkout -qb feature/leak
printf 'token: %s\n' "$SYNTHETIC_PAT" > "${CLEAN_REPO}/leak.yml"
git -C "$CLEAN_REPO" add leak.yml
git -C "$CLEAN_REPO" commit -qm "add synthetic leak"

set +e
"${ROOT_DIR}/scripts/scan-secrets.sh" --history-only --sarif \
  --source "$CLEAN_REPO" --report-dir "${TMP_ROOT}/reports-leak" \
  >"${TMP_ROOT}/leak.log" 2>&1
LEAK_RC=$?
set -e
[[ "$LEAK_RC" -ne 0 ]] || fail "committed synthetic secret was not detected"
grep -q "$SYNTHETIC_PAT" "${TMP_ROOT}/leak.log" \
  && fail "raw synthetic secret leaked into console output"
jq -e --arg raw "$SYNTHETIC_PAT" '
  (length >= 1)
  and any(.[]; .RuleID == "github-pat" and .Secret == "REDACTED" and .Match == "REDACTED")
  and (tostring | contains($raw) | not)
' "${TMP_ROOT}/reports-leak/gitleaks-history.json" >/dev/null \
  || fail "history report did not redact the synthetic secret"
grep -q "$SYNTHETIC_PAT" "${TMP_ROOT}/reports-leak/gitleaks-history.sarif" \
  && fail "raw synthetic secret leaked into SARIF report"
printf 'PASS: committed synthetic secret blocked and redacted\n'

# 3. Uncommitted synthetic secret must fail the current-tree scan.
git -C "$CLEAN_REPO" checkout -q -- .
rm -f "${CLEAN_REPO}/leak.yml"
git -C "$CLEAN_REPO" clean -fdq
printf 'token: %s\n' "$SYNTHETIC_PAT" > "${CLEAN_REPO}/uncommitted.yml"

set +e
"${ROOT_DIR}/scripts/scan-secrets.sh" --worktree-only \
  --source "$CLEAN_REPO" --report-dir "${TMP_ROOT}/reports-worktree" \
  >"${TMP_ROOT}/worktree.log" 2>&1
WT_RC=$?
set -e
[[ "$WT_RC" -ne 0 ]] || fail "uncommitted synthetic secret was not detected"
grep -q "$SYNTHETIC_PAT" "${TMP_ROOT}/worktree.log" \
  && fail "raw synthetic secret leaked into worktree console output"
printf 'PASS: uncommitted synthetic secret blocked\n'

# 4. Installer must reject a tampered archive served from a local mirror.
# Ask the installer for the current host's asset name so the same check runs
# on Linux/macOS and amd64/arm64 without duplicating the OS/arch mapping.
MIRROR="${TMP_ROOT}/mirror"
mkdir -p "$MIRROR"
TARBALL="$("${ROOT_DIR}/scripts/install-gitleaks.sh" --print-asset-name)"
CHECKSUMS="gitleaks_${VER_NUM}_checksums.txt"
curl -sSfL -o "${MIRROR}/${CHECKSUMS}" \
  "https://github.com/gitleaks/gitleaks/releases/download/${VERSION}/${CHECKSUMS}"
printf 'tampered payload\n' > "${MIRROR}/payload"
tar -czf "${MIRROR}/${TARBALL}" -C "${MIRROR}" payload

set +e
GITLEAKS_RELEASE_BASE="file://${MIRROR}" \
  "${ROOT_DIR}/scripts/install-gitleaks.sh" -b "${TMP_ROOT}/tampered-bin" \
  >"${TMP_ROOT}/tampered.log" 2>&1
TAMPER_RC=$?
set -e
[[ "$TAMPER_RC" -ne 0 ]] || fail "tampered Gitleaks archive was installed"
[[ ! -e "${TMP_ROOT}/tampered-bin/gitleaks" ]] \
  || fail "tampered binary was written to the target directory"
grep -q "SHA-256 mismatch" "${TMP_ROOT}/tampered.log" \
  || fail "tampered archive failed for an unexpected reason: $(cat "${TMP_ROOT}/tampered.log")"
printf 'PASS: tampered Gitleaks archive rejected\n'

printf 'All secret-scan negative tests passed.\n'
