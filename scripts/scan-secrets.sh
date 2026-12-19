#!/usr/bin/env bash
# Fail-closed secret scanning for full Git history (all refs) and the current
# worktree using the pinned, checksum-verified Gitleaks CLI.
#
# Every report and console summary is redacted (--redact=100): raw secret
# values never appear in logs, JSON, or SARIF artifacts.
#
# Usage:
#   scripts/scan-secrets.sh [--history-only|--worktree-only] [--sarif]
#                           [--report-dir DIR] [--source DIR]
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="$(tr -d '[:space:]' < "${ROOT_DIR}/.gitleaks-version")"

MODE="all"
SARIF=0
REPORT_DIR="${GITLEAKS_REPORT_DIR:-${ROOT_DIR}/tmp/gitleaks}"
SOURCE_DIR="${ROOT_DIR}"

while (($# > 0)); do
  case "$1" in
    --history-only) MODE="history"; shift ;;
    --worktree-only) MODE="worktree"; shift ;;
    --sarif) SARIF=1; shift ;;
    --report-dir) REPORT_DIR="${2:-}"; shift 2 ;;
    --source) SOURCE_DIR="${2:-}"; shift 2 ;;
    -h|--help)
      sed -n '2,13p' "$0"
      exit 0
      ;;
    *) printf 'FAIL: unknown argument: %s\n' "$1" >&2; exit 1 ;;
  esac
done

[[ -d "$SOURCE_DIR" ]] || { printf 'FAIL: source directory does not exist: %s\n' "$SOURCE_DIR" >&2; exit 1; }
SOURCE_DIR="$(cd "$SOURCE_DIR" && pwd)"

resolve_gitleaks() {
  local candidate=""
  for candidate in "${GITLEAKS_BIN:-}" "${ROOT_DIR}/bin/gitleaks"; do
    if [[ -n "$candidate" && -x "$candidate" ]] \
      && [[ "$("$candidate" version 2>/dev/null || true)" == "${VERSION#v}" ]]; then
      printf '%s\n' "$candidate"
      return 0
    fi
  done
  candidate="$(command -v gitleaks 2>/dev/null || true)"
  if [[ -n "$candidate" && -x "$candidate" ]] \
    && [[ "$("$candidate" version 2>/dev/null || true)" == "${VERSION#v}" ]]; then
    printf '%s\n' "$candidate"
    return 0
  fi

  "${ROOT_DIR}/scripts/install-gitleaks.sh" -b "${ROOT_DIR}/bin" >&2
  printf '%s\n' "${ROOT_DIR}/bin/gitleaks"
}

GITLEAKS="$(resolve_gitleaks)"
mkdir -p "$REPORT_DIR"

FAILED=0

report_failure() {
  local label="$1" report="$2"
  FAILED=1
  printf '::error::Gitleaks %s scan failed (redacted findings in %s)\n' "$label" "$report" >&2
  if command -v jq >/dev/null 2>&1 && [[ -s "$report" ]]; then
    jq -r '.[]? | "::error::\(.RuleID) at \(.File):\(.StartLine) (ref=\(.Commit // "worktree") fingerprint=\(.Fingerprint))"' \
      "$report" >&2 || true
  fi
}

if [[ "$MODE" == "all" || "$MODE" == "history" ]]; then
  HISTORY_JSON="${REPORT_DIR}/gitleaks-history.json"
  set +e
  "$GITLEAKS" detect --source "$SOURCE_DIR" --log-opts="--all" \
    --redact=100 --exit-code 1 --no-banner --no-color \
    --report-format json --report-path "$HISTORY_JSON"
  RC=$?
  set -e
  if [[ "$RC" -ne 0 ]]; then
    report_failure "full-history" "$HISTORY_JSON"
  else
    printf 'Gitleaks full-history scan (all refs): clean\n'
  fi
  if [[ "$SARIF" -eq 1 ]]; then
    "$GITLEAKS" detect --source "$SOURCE_DIR" --log-opts="--all" \
      --redact=100 --exit-code 0 --no-banner --no-color \
      --report-format sarif --report-path "${REPORT_DIR}/gitleaks-history.sarif" >/dev/null
  fi
fi

if [[ "$MODE" == "all" || "$MODE" == "worktree" ]]; then
  WORKTREE_JSON="${REPORT_DIR}/gitleaks-worktree.json"
  set +e
  "$GITLEAKS" detect --source "$SOURCE_DIR" --no-git \
    --redact=100 --exit-code 1 --no-banner --no-color \
    --report-format json --report-path "$WORKTREE_JSON"
  RC=$?
  set -e
  if [[ "$RC" -ne 0 ]]; then
    report_failure "worktree" "$WORKTREE_JSON"
  else
    printf 'Gitleaks worktree scan: clean\n'
  fi
  if [[ "$SARIF" -eq 1 ]]; then
    "$GITLEAKS" detect --source "$SOURCE_DIR" --no-git \
      --redact=100 --exit-code 0 --no-banner --no-color \
      --report-format sarif --report-path "${REPORT_DIR}/gitleaks-worktree.sarif" >/dev/null
  fi
fi

exit "$FAILED"
