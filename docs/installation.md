# Installation

## Quick install (Linux/macOS)

```shell
# Install to ./bin/
curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s

# Install to /usr/local/bin
curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s -- -b /usr/local/bin

# Install specific version
curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s -- -b /usr/local/bin v0.1.0

# Alpine Linux (wget)
wget -O- -nv https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s
```

## macOS (Homebrew)

```shell
brew install thegorangers/tap/migraine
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
  ghcr.io/thegorangers/migraine:latest apply --yes --tag v1.0.0

# With config file
docker run --rm \
  -v $(pwd)/migrations:/work/migrations \
  -v $(pwd)/migraine.yaml:/work/migraine.yaml \
  ghcr.io/thegorangers/migraine:latest apply --yes --tag v1.0.0
```

**Available tags:**
- `latest`, `v0.1.0` — Chainguard static (minimal, CVE-less)
- `alpine`, `v0.1.0-alpine` — Alpine Linux (has shell, useful for Helm hooks and debugging)

## CI/CD

### GitHub Actions

```yaml
migrate:
  runs-on: ubuntu-latest
  steps:
    - uses: actions/checkout@v4

    - name: Install migraine
      run: |
        curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s -- -b /usr/local/bin

    - name: Lint migrations
      run: migraine lint -d migrations

    - name: Apply migrations
      run: migraine apply -d migrations --yes --tag ${{ github.ref_name }}
      env:
        MIGRAINE_DSN: ${{ secrets.DATABASE_URL }}
```

Or with Docker:

```yaml
migrate:
  runs-on: ubuntu-latest
  steps:
    - uses: actions/checkout@v4

    - name: Apply migrations
      run: |
        docker run --rm \
          -v ${{ github.workspace }}/migrations:/work/migrations \
          -e MIGRAINE_DSN="${{ secrets.DATABASE_URL }}" \
          ghcr.io/thegorangers/migraine:latest apply -d /work/migrations --yes --tag ${{ github.ref_name }}
```

### GitLab CI

```yaml
migrate:
  stage: deploy
  image: ghcr.io/thegorangers/migraine:latest
  script:
    - migraine lint -d migrations
    - migraine apply -d migrations --yes --tag $CI_COMMIT_TAG
  variables:
    MIGRAINE_DSN: ${DATABASE_URL}
  only:
    - tags
```

## Windows

Prerequisites: [Go 1.24+](https://go.dev/dl/), [Git](https://git-scm.com/download/win)

```powershell
git clone https://github.com/thegorangers/migraine.git
cd migraine
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
sqlc generate
go build -o migraine.exe ./cmd/cli

# Move to a directory in your PATH
move migraine.exe $env:GOPATH\bin\
```

## Download binary

Download from [GitHub Releases](https://github.com/thegorangers/migraine/releases/latest).

| Platform | Architecture | Format                    |
|----------|--------------|---------------------------|
| Linux    | amd64, arm64 | `.tar.gz`, `.deb`, `.rpm` |
| macOS    | amd64, arm64 | `.tar.gz`                 |

## Build from source

Prerequisites: Go 1.24+

```shell
git clone https://github.com/thegorangers/migraine.git
cd migraine
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
sqlc generate
go build -o bin/migraine ./cmd/cli
```
