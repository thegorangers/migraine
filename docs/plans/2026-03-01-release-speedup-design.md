# Release Workflow Speedup Design

**Date:** 2026-03-01
**Goal:** Reduce release workflow time from ~7:44 to ~3-4 minutes on GitHub Actions free tier

## Problem

The current release workflow runs as a single job with GoReleaser handling everything:
binaries, packages, Docker images, and distribution. On free tier runners (2 cores, 7GB RAM),
this takes ~7:44 — primarily due to sequential execution and unnecessary artifacts.

## Approach: Parallel Jobs + Artifact Trimming

### Artifact Changes

**Remove:**
- Alpine Docker image (chainguard/static is sufficient for production; Alpine can be built locally for debugging)
- Windows binaries (no real users)
- Scoop bucket (depends on Windows)

**Keep:**
- 4 binaries (linux/darwin x amd64/arm64)
- .deb, .rpm packages
- Homebrew cask
- 1 Docker image (chainguard/static) x 2 architectures
- GitHub Release with changelog

### Workflow Architecture

Split into 2 parallel jobs:

```
┌─────────────────────────┐   ┌─────────────────────────┐
│     Job: release        │   │     Job: docker         │
│  (runs in parallel)     │   │  (runs in parallel)     │
├─────────────────────────┤   ├─────────────────────────┤
│ 1. checkout             │   │ 1. checkout             │
│ 2. setup-go (cached)    │   │ 2. setup-go (cached)    │
│ 3. install sqlc binary  │   │ 3. install sqlc binary  │
│ 4. sqlc generate        │   │ 4. sqlc generate        │
│ 5. go mod tidy          │   │ 5. go mod tidy          │
│ 6. goreleaser --skip=ko │   │ 6. login GHCR           │
│                         │   │ 7. setup ko             │
│ Artifacts:              │   │ 8. ko build + push      │
│ - 4 binaries            │   │                         │
│ - .deb/.rpm             │   │ Artifacts:              │
│ - Homebrew              │   │ - chainguard image      │
│ - GitHub Release        │   │   (amd64 + arm64)       │
└─────────────────────────┘   └─────────────────────────┘
```

Jobs run in parallel — wall time = max(job1, job2).

### Implementation Details

#### sqlc: Pre-built Binary Instead of go install

Replace `go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0` (~40s, compiles from source)
with downloading a pre-built binary from GitHub Releases (~3s):

```yaml
- name: Install sqlc
  run: |
    curl -sSL https://github.com/sqlc-dev/sqlc/releases/download/v1.30.0/sqlc_1.30.0_linux_amd64.tar.gz | tar xz -C /usr/local/bin sqlc
```

#### .goreleaser.yaml Changes

1. Remove `before.hooks` — sqlc install, generate, and go mod tidy move to workflow steps
2. Remove `kos` section — Docker images built by separate job via ko CLI
3. Remove `windows` from `goos`
4. Remove `scoops` section
5. Remove `format_overrides` for windows/zip

#### Docker Job: ko CLI Directly

```yaml
- name: Build and push images
  env:
    KO_DOCKER_REPO: ghcr.io/thegorangers/migraine
  run: |
    VERSION=${GITHUB_REF_NAME#v}
    ko build ./cmd/cli \
      --bare \
      --platform=linux/amd64,linux/arm64 \
      --tags="${VERSION},latest" \
      --sbom=spdx \
      --base-image=cgr.dev/chainguard/static:latest \
      --image-label="org.opencontainers.image.source=https://github.com/thegorangers/migraine" \
      --image-label="org.opencontainers.image.description=Database migration tool for PostgreSQL" \
      --image-label="org.opencontainers.image.licenses=MIT" \
      --image-label="org.opencontainers.image.version=${VERSION}"
```

### Expected Results

| Metric          | Before      | After (estimate) |
|-----------------|-------------|-------------------|
| Binaries        | 6           | 4                 |
| Docker images   | 4 (2x2arch) | 2 (1x2arch)       |
| sqlc install    | ~40s        | ~3s               |
| Wall time       | ~7:44       | ~3-4 min          |

### Files to Modify

1. `.github/workflows/release.yml` — split into 2 jobs, add sqlc step, restructure
2. `.goreleaser.yaml` — remove before hooks, kos, windows, scoop