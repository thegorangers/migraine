#!/usr/bin/env bash
# Install the pinned Gitleaks release with SHA-256 verification.
#
# The SHA-256 of the official gitleaks_<version>_checksums.txt manifest is
# pinned below (from the GitHub release metadata); the downloaded archive is
# then verified against that manifest. To upgrade, update .gitleaks-version
# and the pinned manifest digest together.
#
# Usage: scripts/install-gitleaks.sh [-b|--bindir DIR] [-f|--force]
#        scripts/install-gitleaks.sh --print-asset-name
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="$(tr -d '[:space:]' < "${ROOT_DIR}/.gitleaks-version")"

# Pinned SHA-256 of the upstream checksums.txt for the supported release.
case "$VERSION" in
  v8.30.1)
    CHECKSUMS_SHA256="061476c21adaf5441516f96f185c1a4706a83cd6329b9b38762271b3d4a52fae"
    ;;
  *)
    printf 'FAIL: Gitleaks %s has no pinned checksums.txt digest in %s\n' \
      "$VERSION" "$0" >&2
    exit 1
    ;;
esac

BINDIR="${ROOT_DIR}/bin"
FORCE=0
PRINT_ASSET=0
while (($# > 0)); do
  case "$1" in
    -b|--bindir) BINDIR="${2:-}"; shift 2 ;;
    -f|--force) FORCE=1; shift ;;
    --print-asset-name) PRINT_ASSET=1; shift ;;
    -h|--help)
      sed -n '2,13p' "$0"
      exit 0
      ;;
    *) printf 'FAIL: unknown argument: %s\n' "$1" >&2; exit 1 ;;
  esac
done

[[ -n "$BINDIR" ]] || { printf 'FAIL: --bindir must not be empty\n' >&2; exit 1; }

fail() {
  printf 'FAIL: %s\n' "$*" >&2
  exit 1
}

sha256_check() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum --strict --check -
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 --check -
  else
    fail "neither sha256sum nor shasum is available"
  fi
}

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in
  linux|darwin) ;;
  *) fail "unsupported OS: $OS" ;;
esac

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="x64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) fail "unsupported architecture: $ARCH" ;;
esac

ARCHIVE="gitleaks_${VERSION#v}_${OS}_${ARCH}.tar.gz"
if [[ "$PRINT_ASSET" -eq 1 ]]; then
  printf '%s\n' "$ARCHIVE"
  exit 0
fi

EXPECTED_BIN="${BINDIR}/gitleaks"
if [[ "$FORCE" -eq 0 && -x "$EXPECTED_BIN" ]] \
  && [[ "$("$EXPECTED_BIN" version 2>/dev/null || true)" == "${VERSION#v}" ]]; then
  printf 'Gitleaks %s is already installed at %s\n' "$VERSION" "$EXPECTED_BIN"
  exit 0
fi

BASE_URL="${GITLEAKS_RELEASE_BASE:-https://github.com/gitleaks/gitleaks/releases/download/${VERSION}}"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

curl -sSfL -o "${TMP_DIR}/checksums.txt" "${BASE_URL}/gitleaks_${VERSION#v}_checksums.txt" \
  || fail "could not download Gitleaks checksums manifest"
printf '%s  %s\n' "$CHECKSUMS_SHA256" "${TMP_DIR}/checksums.txt" \
  | sha256_check >/dev/null \
  || fail "Gitleaks checksums manifest SHA-256 mismatch (expected ${CHECKSUMS_SHA256})"

curl -sSfL -o "${TMP_DIR}/${ARCHIVE}" "${BASE_URL}/${ARCHIVE}" \
  || fail "could not download ${ARCHIVE}"
(cd "$TMP_DIR" && grep -E "  ${ARCHIVE}\$" checksums.txt | sha256_check >/dev/null) \
  || fail "SHA-256 mismatch for ${ARCHIVE}; refusing to install"

tar -xzf "${TMP_DIR}/${ARCHIVE}" -C "$TMP_DIR" gitleaks \
  || fail "could not extract gitleaks binary from ${ARCHIVE}"

mkdir -p "$BINDIR"
install -m 0755 "${TMP_DIR}/gitleaks" "$EXPECTED_BIN"
[[ "$("$EXPECTED_BIN" version)" == "${VERSION#v}" ]] \
  || fail "installed gitleaks reported an unexpected version"
printf 'Installed Gitleaks %s (checksum verified) to %s\n' "$VERSION" "$EXPECTED_BIN"
