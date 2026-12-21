#!/usr/bin/env bash
# Let a duplicated tag delivery finish cleanly only after a complete release.
set -euo pipefail

GH_BIN=${GH_BIN:-gh}
TAG=${RELEASE_TAG:?RELEASE_TAG is required}
SHA=${GITHUB_SHA:?GITHUB_SHA is required}
REPO=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}
RUN_ID=${GITHUB_RUN_ID:?GITHUB_RUN_ID is required}
OUTPUT=${GITHUB_OUTPUT:?GITHUB_OUTPUT is required}

if ! [[ "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([-][0-9A-Za-z.-]+)?$ && "$SHA" =~ ^[0-9a-f]{40}$ && "$RUN_ID" =~ ^[0-9]+$ && "$REPO" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]]; then
  echo 'Malformed release identity' >&2
  exit 1
fi

RELEASE_ERROR=$(mktemp)
trap 'rm -f "$RELEASE_ERROR"' EXIT
if ! "$GH_BIN" api "repos/${REPO}/releases/tags/${TAG}" --jq '.tag_name' >/dev/null 2>"$RELEASE_ERROR"; then
  if grep -q 'Not Found' "$RELEASE_ERROR"; then
    echo 'already_completed=false' >> "$OUTPUT"
    exit 0
  fi
  echo 'Could not determine whether the release already exists' >&2
  exit 1
fi

if ! RUNS=$("$GH_BIN" api "repos/${REPO}/actions/workflows/release.yml/runs?event=push&status=success&head_sha=${SHA}&per_page=100"); then
  echo 'Could not verify a previous successful release run' >&2
  exit 1
fi

if jq -e --arg tag "$TAG" --arg sha "$SHA" --argjson run_id "$RUN_ID" \
  'any(.workflow_runs[]?; .id != $run_id and .head_branch == $tag and .head_sha == $sha and .conclusion == "success")' \
  <<<"$RUNS" >/dev/null; then
  echo "Release ${TAG} already completed successfully; skipping duplicate run"
  echo 'already_completed=true' >> "$OUTPUT"
  exit 0
fi

echo "Release ${TAG} exists without a prior successful run for ${SHA}; refusing to treat a partial release as complete" >&2
exit 1
