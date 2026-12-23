#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
SCRIPT="$REPO_ROOT/scripts/check-release-complete.sh"
TMP_ROOT=$(mktemp -d)
trap 'rm -rf "$TMP_ROOT"' EXIT

MOCK_GH="$TMP_ROOT/gh"
cat > "$MOCK_GH" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
case "$*" in
  *"releases/tags/"*)
    case "$RELEASE_MODE" in
      none) echo 'Not Found' >&2; exit 1 ;;
      error) echo 'API unavailable' >&2; exit 1 ;;
      existing) printf '{"tag_name":"%s"}\n' "$RELEASE_TAG" ;;
      *) echo 'unknown RELEASE_MODE' >&2; exit 2 ;;
    esac
    ;;
  *"actions/workflows/release.yml/runs"*)
    printf '%s\n' "$RUNS_JSON"
    ;;
  *"actions/runs/200/attempts/2"*)
    if [[ "$PREVIOUS_ATTEMPT_MODE" == error ]]; then echo 'attempt API failed' >&2; exit 1; fi
    printf '%s\n' "$ATTEMPT_TWO_JSON"
    ;;
  *"actions/runs/200/attempts/1"*)
    if [[ "$PREVIOUS_ATTEMPT_MODE" == error ]]; then echo 'attempt API failed' >&2; exit 1; fi
    printf '%s\n' "$PREVIOUS_ATTEMPT_JSON"
    ;;
  *) echo "unexpected gh invocation: $*" >&2; exit 2 ;;
esac
EOF
chmod +x "$MOCK_GH"

run_check() {
  local output="$TMP_ROOT/output"
  : > "$output"
  set +e
  GH_BIN="$MOCK_GH" GITHUB_OUTPUT="$output" GITHUB_REPOSITORY=thegorangers/migraine \
    GITHUB_RUN_ID=200 GITHUB_RUN_ATTEMPT="${RUN_ATTEMPT:-1}" GITHUB_SHA=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \
    RELEASE_TAG=v2.0.0-rc.2 "$SCRIPT" >"$TMP_ROOT/stdout" 2>"$TMP_ROOT/stderr"
  STATUS=$?
  set -e
}

RELEASE_MODE=none RUNS_JSON='{"workflow_runs":[]}' run_check
[[ "$STATUS" -eq 0 ]] || { echo 'FAIL: absent release must allow the release to start' >&2; exit 1; }
grep -qFx 'already_completed=false' "$TMP_ROOT/output" || { echo 'FAIL: absent release output mismatch' >&2; exit 1; }
printf 'PASS: absent release starts normally\n'

RELEASE_MODE=existing RUNS_JSON='{"workflow_runs":[{"id":100,"head_branch":"v2.0.0-rc.2","head_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","conclusion":"success"}]}' run_check
[[ "$STATUS" -eq 0 ]] || { echo 'FAIL: completed duplicate must be skipped successfully' >&2; exit 1; }
grep -qFx 'already_completed=true' "$TMP_ROOT/output" || { echo 'FAIL: completed duplicate output mismatch' >&2; exit 1; }
printf 'PASS: completed duplicate is skipped\n'

RELEASE_MODE=existing RUN_ATTEMPT=2 RUNS_JSON='{"workflow_runs":[]}' \
  PREVIOUS_ATTEMPT_MODE=ok PREVIOUS_ATTEMPT_JSON='{"id":200,"run_attempt":1,"head_branch":"v2.0.0-rc.2","head_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","conclusion":"success","status":"completed"}' run_check
[[ "$STATUS" -eq 0 ]] || { echo 'FAIL: successful previous attempt must allow rerun skip' >&2; cat "$TMP_ROOT/stderr"; exit 1; }
grep -qFx 'already_completed=true' "$TMP_ROOT/output" || { echo 'FAIL: previous-attempt output mismatch' >&2; exit 1; }
printf 'PASS: successful previous attempt allows rerun skip\n'

RELEASE_MODE=existing RUN_ATTEMPT=3 RUNS_JSON='{"workflow_runs":[]}' PREVIOUS_ATTEMPT_MODE=ok \
  ATTEMPT_TWO_JSON='{"id":200,"run_attempt":2,"head_branch":"v2.0.0-rc.2","head_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","conclusion":"failure","status":"completed"}' \
  PREVIOUS_ATTEMPT_JSON='{"id":200,"run_attempt":1,"head_branch":"v2.0.0-rc.2","head_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","conclusion":"success","status":"completed"}' run_check
[[ "$STATUS" -eq 0 ]] || { echo 'FAIL: earlier successful attempt must survive a later failed rerun' >&2; cat "$TMP_ROOT/stderr"; exit 1; }
grep -qFx 'already_completed=true' "$TMP_ROOT/output" || { echo 'FAIL: earlier-attempt output mismatch' >&2; exit 1; }
printf 'PASS: earlier successful attempt survives a later failed rerun\n'

RELEASE_MODE=existing RUN_ATTEMPT=2 RUNS_JSON='{"workflow_runs":[]}' \
  PREVIOUS_ATTEMPT_MODE=error PREVIOUS_ATTEMPT_JSON='{}' run_check
[[ "$STATUS" -ne 0 ]] || { echo 'FAIL: previous-attempt API error was accepted' >&2; exit 1; }
printf 'PASS: previous-attempt API errors fail closed\n'

for runs in \
  '{"workflow_runs":[]}' \
  '{"workflow_runs":[{"id":100,"head_branch":"v2.0.0-rc.1","head_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","conclusion":"success"}]}' \
  '{"workflow_runs":[{"id":200,"head_branch":"v2.0.0-rc.2","head_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","conclusion":"success"}]}' \
  '{"workflow_runs":[{"id":100,"head_branch":"v2.0.0-rc.2","head_sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","conclusion":"success"}]}' \
  '{"workflow_runs":[{"id":100,"head_branch":"v2.0.0-rc.2","head_sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","conclusion":"failure"}]}'
do
  RELEASE_MODE=existing RUNS_JSON="$runs" run_check
  [[ "$STATUS" -ne 0 ]] || { echo 'FAIL: partial/mismatched release was accepted' >&2; exit 1; }
  ! grep -q 'already_completed=true' "$TMP_ROOT/output" || { echo 'FAIL: unsafe skip emitted' >&2; exit 1; }
done
printf 'PASS: partial, stale, current-run, wrong-tag, and wrong-commit releases fail closed\n'

RELEASE_MODE=error RUNS_JSON='{"workflow_runs":[]}' run_check
[[ "$STATUS" -ne 0 ]] || { echo 'FAIL: GitHub API error was accepted' >&2; exit 1; }
printf 'PASS: GitHub API errors fail closed\n'
