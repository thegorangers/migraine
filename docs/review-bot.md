# Automated review bot

`scripts/automated_review.py` and `.github/workflows/automated-review.yml`
approve pull requests with a dedicated GitHub App once CI is green. The bot
never merges and never checks out or executes pull request code.

## How an approval is decided

The workflow listens for `workflow_run` (`completed`) events from `Tests`,
`Lint`, and `Secret scan`. GitHub runs the workflow definition and script from
the repository's default branch, never from the pull request.

The script approves only when all of these hold:

1. The workflow run concluded `success`, was triggered by `pull_request`, and
   both the run and its head repository belong to the current repository.
2. The pull request is open, is not a draft, targets the current repository,
   and has a head repository and exact head SHA matching the workflow run.
3. The required status checks loaded live from
   `GET /repos/{owner}/{repo}/branches/{base}/protection/required_status_checks`,
   combined with the known baseline (`test`, `Integration (testcontainers)`,
   `release-verification`, `lint`, `security-scan`, `gitleaks`), are all
   `completed` with conclusion `success` on that exact head SHA. If a check
   was re-run, the run with the highest monotonic check-run `id` decides;
   nullable `started_at` timestamps are never used to pick the winner.
   Unavailable or empty branch protection fails closed rather than falling
   back to a static list.
4. Each accepted check-run carries the exact non-empty `head_sha` and a
   valid unique `id`, was reported by the GitHub Actions app (`app.id`
   `15368`), and links to a check suite whose API record confirms the same
   head SHA and app ID. Same-name check-runs from any other app or with
   missing linkage are rejected.
5. If the diff touches a sensitive release or security path, each authorized
   reviewer's latest review on that exact head SHA is evaluated by monotonic
   review `id`. A later `CHANGES_REQUESTED` blocks, and at least one
   non-author human login listed in `vars.REVIEW_APPROVERS` must have an
   `APPROVED` latest review on that head SHA.
6. The App's bot account (`<app-slug>[bot]`) has not already approved this
   exact head SHA. An approval left on an older commit never suppresses a
   new approval after a push.

The `POST` review call passes `commit_id` set to the verified head SHA, so
the approval is recorded against that exact commit. If a new commit is
pushed, the next workflow run evaluates the new head.

API errors, malformed responses, or incomplete check/file pagination abort
without approving (non-zero exit). Ordinary policy refusals (fork, draft,
stale SHA, failed or missing checks, missing independent approval) log the
reason and exit 0 without approving.

## Permissions

GitHub App repository permissions:

| Permission | Access | Why |
|---|---|---|
| Metadata | Read (mandatory) | Required by GitHub for all apps |
| Contents | Read | Read installation metadata and repository contents |
| Pull requests | Read and write | Read PR state/files/reviews; submit `APPROVE` reviews |
| Checks | Read | Read commit check-runs and verify check suites for the exact head SHA |
| Administration | Read | Read base-branch protection and required status check rules |

GitHub requires `administration: read` on App installation tokens to read
`/branches/{branch}/protection/required_status_checks`. This access is
read-only: the token can inspect protection settings and cannot change
branch protection, add admins, or modify repository settings.

The installation token is minted per run with
`repositories: ["<repo>"]` and downscoped to `contents: read`,
`pull_requests: write`, `checks: read`, and `administration: read`. The
workflow's own `GITHUB_TOKEN` has only `contents: read` (and
`persist-credentials: false` on checkout); the App token performs the
review write, and nothing can push or merge.

## Register and install the GitHub App

1. Open GitHub > Settings > Developer settings > GitHub Apps > New GitHub
   App (or the organization's Settings > GitHub Apps).
2. Set a name (for example `migraine-review-bot`) and homepage URL. Leave
   "Webhook active" unchecked: the bot is driven by Actions, not webhooks.
3. Under Repository permissions, set Contents to Read-only, Pull requests to
   Read and write, Checks to Read-only, and Administration to Read-only.
   After changing App permissions, approve the updated permissions on the
   repository's GitHub App installation page.
4. Leave account and organization permissions unset. Choose "Only on this
   account" for installation scope and create the App.
5. On the App's settings page, record the numeric App ID.
6. Under Private keys, click "Generate a private key" and save the
   downloaded `.pem` file securely.

## Configure repository secrets and variables

1. In the repository (or organization), add an Actions variable named
   `REVIEW_APP_ID` with the numeric App ID.
2. Add an Actions secret named `REVIEW_APP_PRIVATE_KEY` containing the
   full PEM contents (`-----BEGIN RSA PRIVATE KEY-----` or
   `-----BEGIN PRIVATE KEY-----` through the matching `END` line).
3. Add an Actions variable named `REVIEW_APPROVERS` with a comma-separated
   list of human GitHub logins allowed to approve sensitive changes (for
   example `alice,bob`). Do not include the App's `[bot]` login or a PR
   author whose changes need independent review.
4. Confirm classic branch protection on the default branch defines required
   status checks. The bot reads that live configuration on every run and
   refuses to approve if the endpoint is unavailable or lists no contexts.
5. Merge `.github/workflows/automated-review.yml` and
   `scripts/automated_review.py` into the default branch. `workflow_run`
   workflows only trigger once they exist on the default branch.
6. Open Settings > GitHub Apps > Install App (or Installed GitHub Apps >
   Configure) and install the App on the Migraine repository.

## Fork and untrusted-code security

- Never switch the trigger to `pull_request_target` with PR checkout. On
  `pull_request_target`, untrusted fork code could read the App private key
  from the runner environment.
- With `workflow_run`, GitHub executes the default-branch workflow. The job
  checks out `github.event.repository.default_branch` explicitly and only
  reads PR metadata, check-runs, and changed filenames through the API.
- Both the workflow `if:` condition and `validate_pr` require the PR head
  repository to equal the current repository. Fork PRs are refused before
  the App token is exchanged.
- All shell-facing values in the workflow are passed through `env:` or
  `GITHUB_EVENT_PATH`; none are interpolated directly into `run:` scripts.
- The script uses only the Python standard library and `openssl`. Plain
  `http://` API URLs are rejected except for loopback addresses used by the
  local test mock.

## Sensitive changes and independent approval

For sensitive release and security paths, the bot looks at each authorized
reviewer's latest review on the current PR head SHA (by monotonic review
`id`). A later `CHANGES_REQUESTED` from an authorized reviewer overrides an
earlier approval and blocks; otherwise at least one non-author human login
listed in `vars.REVIEW_APPROVERS` must have `APPROVED` as their latest state
on that head SHA. The App's own `[bot]` account never satisfies this
requirement, and dismissed reviews or approvals on older commits do not
count. Malformed review or file-list responses fail closed.

PR body text is never trusted as review evidence: anyone who can edit the
PR description could write a marker claiming review passed, so the earlier
`Independent review: passed` marker is not accepted. The bot does not edit
the PR body and does not replace a second maintainer's review when branch
protection requires one.

Sensitive paths currently cover every `.github/workflows/` file,
`.goreleaser.yaml`, `Dockerfile` and `Dockerfile.alpine`,
`.golangci.yml`, `codecov.yml`, the scanner and suppression configs
`.trivyignore`, `.gitleaks.toml`, `.gitleaksignore`, and `.gitleaks-version`
(including copies in subdirectories), plus the release/signing/secret-scan
scripts and `scripts/automated_review.py` itself. Renames check both the
old and new filename, and every file entry must carry a valid filename.

## Token lifetime and expiry

- The App JWT is signed with RS256 using the App private key. Its `iat` is
  set to 60 seconds before the current clock and `exp` to 10 minutes later
  (the maximum GitHub allows). A fresh JWT is generated on every run and
  never written to logs.
- The installation token is obtained per run from
  `GET /repos/{owner}/{repo}/installation` followed by
  `POST /app/installations/{id}/access_tokens` with
  `repositories: ["<repo>"]` and permissions `contents: read`,
  `pull_requests: write`, `checks: read`, `administration: read`. GitHub
  installation tokens expire after one hour; the script uses the token
  immediately in memory and discards it when the process exits. Expired or
  revoked tokens cause the API call to fail closed, and re-running the
  workflow mints a fresh token.

## Revoke or rotate access

- To rotate a leaked or expiring private key, generate a new private key in
  the App settings, update `REVIEW_APP_PRIVATE_KEY` in repository secrets,
  verify one workflow run, then delete the old key from the App settings.
- To revoke an active installation token immediately, call
  `DELETE /installation/token` with that token, or suspend or uninstall the
  App from the repository settings. Existing tokens cannot outlive the
  hour-long expiry even if unused.
- To disable the bot, remove or disable the `Automated review` workflow,
  uninstall the App from the repository, and delete `REVIEW_APP_ID`,
  `REVIEW_APP_PRIVATE_KEY`, and `REVIEW_APPROVERS`. Removing the App's
  `Pull requests: write` permission stops future approvals without
  affecting CI checks.

## Running tests locally

```bash
python3 scripts/test_automated_review.py -v
```

The suite generates a throwaway RSA key with `openssl` and exercises the JWT,
scoped token exchange, live branch-protection rules, GitHub Actions app and
check-suite verification, fork/draft/stale refusals, spoofed-check and
author-marker refusals, independent-approver checks on sensitive diffs,
same-head approval deduplication, and log redaction against a local mock
HTTP server. It performs no network writes to GitHub.
