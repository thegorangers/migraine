#!/bin/sh
set -e

# Migraine installer script
# Usage:
#   curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s -- -b /usr/local/bin v0.1.0
#   curl -sSfL https://raw.githubusercontent.com/thegorangers/migraine/master/scripts/install.sh | sh -s v0.1.0

REPO="thegorangers/migraine"
BINARY="migraine"
INSTALL_DIR="${INSTALL_DIR:-./bin}"
VERSION=""

usage() {
    cat <<EOF
Usage: $0 [-b install_dir] [version]

Options:
    -b <dir>    Install binary to <dir> (default: ./bin)
    version     Version to install (e.g., v0.1.0). If not specified, installs latest.

Examples:
    # Install latest to ./bin
    $0

    # Install specific version to /usr/local/bin
    $0 -b /usr/local/bin v0.1.0

    # Install latest to \$(go env GOPATH)/bin
    $0 -b \$(go env GOPATH)/bin
EOF
    exit 1
}

# Parse arguments
while [ $# -gt 0 ]; do
    case "$1" in
        -b)
            INSTALL_DIR="$2"
            shift 2
            ;;
        -h|--help)
            usage
            ;;
        v*)
            VERSION="$1"
            shift
            ;;
        *)
            echo "Unknown option: $1"
            usage
            ;;
    esac
done

# Detect OS
detect_os() {
    OS="$(uname -s)"
    case "$OS" in
        Linux*)  echo "linux" ;;
        Darwin*) echo "darwin" ;;
        MINGW*|MSYS*|CYGWIN*) echo "windows" ;;
        *)       echo "Unsupported OS: $OS" >&2; exit 1 ;;
    esac
}

# Detect architecture
detect_arch() {
    ARCH="$(uname -m)"
    case "$ARCH" in
        x86_64|amd64) echo "amd64" ;;
        arm64|aarch64) echo "arm64" ;;
        *)            echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
    esac
}

# Get latest version from GitHub
get_latest_version() {
    curl -sSfL "https://api.github.com/repos/${REPO}/releases/latest" | \
        grep '"tag_name":' | \
        sed -E 's/.*"([^"]+)".*/\1/'
}

# Download and install
install() {
    OS="$(detect_os)"
    ARCH="$(detect_arch)"

    if [ -z "$VERSION" ]; then
        VERSION="$(get_latest_version)"
        if [ -z "$VERSION" ]; then
            echo "Error: Could not determine latest version" >&2
            exit 1
        fi
    fi

    VERSION_NUM="${VERSION#v}"

    # Determine file extension
    EXT="tar.gz"
    if [ "$OS" = "windows" ]; then
        EXT="zip"
    fi

    FILENAME="${BINARY}_${VERSION_NUM}_${OS}_${ARCH}.${EXT}"
    URL="https://github.com/${REPO}/releases/download/${VERSION}/${FILENAME}"

    echo "Downloading ${BINARY} ${VERSION} for ${OS}/${ARCH}..."
    echo "URL: ${URL}"

    TMPDIR="$(mktemp -d)"
    trap 'rm -rf "$TMPDIR"' EXIT

    cd "$TMPDIR"

    # Download
    if command -v curl >/dev/null 2>&1; then
        curl -sSfL -o "$FILENAME" "$URL"
    elif command -v wget >/dev/null 2>&1; then
        wget -q -O "$FILENAME" "$URL"
    else
        echo "Error: curl or wget is required" >&2
        exit 1
    fi

    # Extract
    if [ "$EXT" = "zip" ]; then
        unzip -q "$FILENAME"
    else
        tar -xzf "$FILENAME"
    fi

    # Install
    mkdir -p "$INSTALL_DIR"

    if [ "$OS" = "windows" ]; then
        mv "${BINARY}.exe" "$INSTALL_DIR/"
        echo "Installed ${INSTALL_DIR}/${BINARY}.exe"
    else
        mv "$BINARY" "$INSTALL_DIR/"
        chmod +x "$INSTALL_DIR/$BINARY"
        echo "Installed ${INSTALL_DIR}/${BINARY}"
    fi

    echo ""
    echo "Done! Run '${BINARY} version' to verify installation."
}

install