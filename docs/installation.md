# Install

## Quick install (Linux/macOS)

```shell
# Install to ./bin/
curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s

# Install to $(go env GOPATH)/bin
curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s -- -b $(go env GOPATH)/bin

# Install specific version to /usr/local/bin
curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s -- -b /usr/local/bin v0.1.0

# Alpine Linux (wget)
wget -O- -nv https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s
```

## macOS (Homebrew)

```shell
brew install thegorangers/tap/migraine
```

## Windows (Scoop)

```shell
scoop bucket add thegorangers https://github.com/thegorangers/scoop-bucket.git
scoop install migraine
```

## Linux (Debian/Ubuntu)

```shell
# Download latest .deb
curl -LO "https://github.com/thegorangers/migraine/releases/latest/download/migraine_$(curl -s https://api.github.com/repos/thegorangers/migraine/releases/latest | grep tag_name | cut -d '"' -f 4 | tr -d 'v')_amd64.deb"

# Install
sudo dpkg -i migraine_*.deb
```

## Linux (RHEL/Fedora/CentOS)

```shell
# Download latest .rpm
curl -LO "https://github.com/thegorangers/migraine/releases/latest/download/migraine_$(curl -s https://api.github.com/repos/thegorangers/migraine/releases/latest | grep tag_name | cut -d '"' -f 4 | tr -d 'v')_amd64.rpm"

# Install
sudo rpm -i migraine_*.rpm
```

## Docker

```shell
# Apply migrations
docker run --rm \
  -v $(pwd)/migrations:/work/migrations \
  -e MIGRAINE_DSN="postgres://user:pass@host:5432/db?sslmode=disable" \
  ghcr.io/thegorangers/migraine:latest apply

# Rollback migrations
docker run --rm \
  -v $(pwd)/migrations:/work/migrations \
  -e MIGRAINE_DSN="postgres://user:pass@host:5432/db?sslmode=disable" \
  ghcr.io/thegorangers/migraine:latest rollout undo

# With config file
docker run --rm \
  -v $(pwd)/migrations:/work/migrations \
  -v $(pwd)/migraine.yaml:/work/migraine.yaml \
  ghcr.io/thegorangers/migraine:latest apply
```

**Available tags:**
- `latest`, `v0.1.0` — Chainguard static (minimal, CVE-less)
- `alpine`, `v0.1.0-alpine` — Alpine Linux (has shell for debugging)

**CI/CD Examples:**

```yaml
# GitHub Actions (with Docker)
- name: Run migrations
  run: |
    docker run --rm \
      -v ${{ github.workspace }}/migrations:/work/migrations \
      -e MIGRAINE_DSN="${{ secrets.DATABASE_URL }}" \
      ghcr.io/thegorangers/migraine:latest apply -d /work/migrations --yes
```

```yaml
# GitHub Actions (with binary)
- name: Install migraine
  run: |
    curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s -- -b /usr/local/bin

- name: Run migrations
  run: migraine apply -d migrations --yes
  env:
    MIGRAINE_DSN: ${{ secrets.DATABASE_URL }}
```

```yaml
# GitLab CI
migrate:
  image: ghcr.io/thegorangers/migraine:latest
  script:
    - migraine apply -d migrations --yes
  variables:
    MIGRAINE_DSN: $DATABASE_URL
```

## Download binary

Download from [GitHub Releases](https://github.com/thegorangers/migraine/releases/latest).

| Platform | Architecture | Format |
|----------|--------------|--------|
| Linux    | amd64, arm64 | `.tar.gz`, `.deb`, `.rpm` |
| macOS    | amd64, arm64 | `.tar.gz` |
| Windows  | amd64, arm64 | `.zip` |

# Build from source

Prerequisites:
- Go 1.24.0 or later

```shell
# Install dependencies
go install github.com/go-task/task/v3/cmd/task@latest
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0

# Build
git clone https://github.com/thegorangers/migraine.git
cd migraine
task generate
task build

# Binary will be in ./bin/migraine
```