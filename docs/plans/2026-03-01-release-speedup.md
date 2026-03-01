# Release Workflow Speedup Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Reduce release workflow from ~7:44 to ~3-4 min by splitting into parallel jobs and trimming unnecessary artifacts.

**Architecture:** Two parallel GitHub Actions jobs — `release` (GoReleaser for binaries/packages/GitHub Release) and `docker` (ko CLI for container images). Remove Windows, Scoop, and Alpine Docker image.

**Tech Stack:** GitHub Actions, GoReleaser v2, ko, sqlc

---

### Task 1: Trim .goreleaser.yaml

**Files:**
- Modify: `.goreleaser.yaml`

**Step 1: Remove `before.hooks` section (lines 5-9)**

These move to the workflow steps. Delete:
```yaml
before:
  hooks:
    - go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
    - sqlc generate
    - go mod tidy
```

**Step 2: Remove `windows` from `goos` (line 19)**

Change the `goos` list from:
```yaml
    goos:
      - linux
      - darwin
      - windows
```
to:
```yaml
    goos:
      - linux
      - darwin
```

**Step 3: Remove `format_overrides` for windows (lines 39-42)**

Delete from the `archives` section:
```yaml
    format_overrides:
      - goos: windows
        formats:
          - zip
```

**Step 4: Remove `scoops` section (lines 97-105)**

Delete the entire block:
```yaml
# Windows Scoop
scoops:
  - name: migraine
    repository:
      owner: thegorangers
      name: scoop-bucket
      token: "{{ .Env.HOMEBREW_TAP_GITHUB_TOKEN }}"
    homepage: "https://github.com/thegorangers/migraine"
    description: "Database migration tool for PostgreSQL with change-set management and SQL linting"
    license: MIT
```

**Step 5: Remove entire `kos` section (lines 107-148)**

Delete both ko image definitions (chainguard and alpine). Docker images move to a separate workflow job using ko CLI directly.

**Step 6: Validate YAML syntax**

Run: `python3 -c "import yaml; yaml.safe_load(open('.goreleaser.yaml'))"`
Expected: No output (valid YAML)

**Step 7: Commit**

```bash
git add .goreleaser.yaml
git commit -m "ci: trim goreleaser — remove Windows, Scoop, ko, before hooks"
```

---

### Task 2: Rewrite release.yml with parallel jobs

**Files:**
- Modify: `.github/workflows/release.yml`

**Step 1: Replace the entire file with the new workflow**

The new workflow has two parallel jobs: `release` and `docker`.

```yaml
name: Release

on:
  push:
    tags:
      - "v*"

permissions:
  contents: write
  packages: write

jobs:
  release:
    runs-on: ubuntu-latest
    steps:
      - name: Checkout
        uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version-file: go.mod

      - name: Install sqlc
        run: |
          curl -sSL https://github.com/sqlc-dev/sqlc/releases/download/v1.30.0/sqlc_1.30.0_linux_amd64.tar.gz | tar xz -C /usr/local/bin sqlc

      - name: Generate sqlc code
        run: sqlc generate

      - name: Tidy modules
        run: go mod tidy

      - name: Run GoReleaser
        uses: goreleaser/goreleaser-action@v6
        with:
          distribution: goreleaser
          version: "~> v2"
          args: release --clean -p 4
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
          HOMEBREW_TAP_GITHUB_TOKEN: ${{ secrets.HOMEBREW_TAP_GITHUB_TOKEN }}

  docker:
    runs-on: ubuntu-latest
    steps:
      - name: Checkout
        uses: actions/checkout@v4

      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version-file: go.mod

      - name: Install sqlc
        run: |
          curl -sSL https://github.com/sqlc-dev/sqlc/releases/download/v1.30.0/sqlc_1.30.0_linux_amd64.tar.gz | tar xz -C /usr/local/bin sqlc

      - name: Generate sqlc code
        run: sqlc generate

      - name: Tidy modules
        run: go mod tidy

      - name: Login to GitHub Container Registry
        uses: docker/login-action@v3
        with:
          registry: ghcr.io
          username: ${{ github.actor }}
          password: ${{ secrets.GITHUB_TOKEN }}

      - name: Install ko
        uses: ko-build/setup-ko@v0.7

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

**Step 2: Validate YAML syntax**

Run: `python3 -c "import yaml; yaml.safe_load(open('.github/workflows/release.yml'))"`
Expected: No output (valid YAML)

**Step 3: Commit**

```bash
git add .github/workflows/release.yml
git commit -m "ci: split release into parallel jobs (release + docker)"
```

---

### Task 3: Verify and clean up

**Step 1: Run `goreleaser check` to validate .goreleaser.yaml**

Run: `go run github.com/goreleaser/goreleaser/v2@latest check`
Expected: config is valid

If goreleaser is not installed, use: `docker run --rm -v $(pwd):/app -w /app goreleaser/goreleaser:v2 check`

**Step 2: Verify no stale references to removed artifacts**

Search for `windows`, `scoop`, `alpine` references in workflow and goreleaser files:

Run: `grep -rn 'windows\|scoop\|alpine' .github/workflows/ .goreleaser.yaml || echo "Clean"`
Expected: "Clean" (no matches)

**Step 3: Final commit if any fixes needed**

```bash
git add -A
git commit -m "ci: fix any issues found during verification"
```