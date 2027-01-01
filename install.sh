#!/bin/sh
# Copyright 2026 Jimmy Ma
# SPDX-License-Identifier: MIT

set -e

# Configuration
REPO="gosusnp/whackamole"
BINARY_NAME="whack"
INSTALL_DIR="/usr/local/bin"

# 1. Detect OS and Architecture
OS=$(uname -s)
ARCH=$(uname -m)

case "$ARCH" in
    x86_64) ARCH="x86_64" ;;
    arm64|aarch64) ARCH="arm64" ;;
    *) echo "Unsupported architecture: $ARCH"; exit 1 ;;
esac

# 2. Get latest release version from GitHub API
echo "Checking for latest release..."
TAG=$(curl -s "https://api.github.com/repos/$REPO/releases/latest" | grep '"tag_name":' | head -n 1 | cut -d'"' -f4)

if [ -z "$TAG" ]; then
    echo "Error: Could not find latest release tag."
    exit 1
fi

# 3. Construct Download URL
FILENAME="${BINARY_NAME}_${OS}_${ARCH}.tar.gz"
URL="https://github.com/$REPO/releases/download/$TAG/$FILENAME"

echo "Downloading $BINARY_NAME $TAG for ${OS}/${ARCH}..."
echo "URL: $URL"

# 4. Download, Verify and Extract
# We use a temp directory to keep things clean
TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT
trap 'exit 1' HUP INT TERM

fail() {
    echo "Error: $1 Nothing was installed."
    exit 1
}

# A failed install may have removed the previous binary, so this claims nothing about it.
fail_install() {
    echo "Error: Failed to install to $INSTALL_DIR."
    exit 1
}

download() {
    curl -sLf --proto '=https' --proto-redir '=https' -o "$2" "$1" || fail "Failed to download $1.${3:+ $3}"
}

ARCHIVE="$TMP_DIR/$FILENAME"
CHECKSUMS="$TMP_DIR/checksums.txt"
download "$URL" "$ARCHIVE" "Check if the version $TAG exists for ${OS}/${ARCH} on GitHub releases."
download "https://github.com/$REPO/releases/download/$TAG/checksums.txt" "$CHECKSUMS"

# This catches a corrupted download, not a tampered release: both files come from the same place.
EXPECTED=$(awk -v f="$FILENAME" '$2 == f { print $1 }' "$CHECKSUMS")
[ -n "$EXPECTED" ] || fail "No checksum for $FILENAME in checksums.txt."

if command -v sha256sum >/dev/null 2>&1; then
    ACTUAL=$(sha256sum "$ARCHIVE" | awk '{ print $1 }')
elif command -v shasum >/dev/null 2>&1; then
    ACTUAL=$(shasum -a 256 "$ARCHIVE" | awk '{ print $1 }')
else
    fail "Need sha256sum or shasum to verify the download."
fi

[ "$ACTUAL" = "$EXPECTED" ] || fail "Checksum mismatch for $FILENAME."
echo "Verified SHA-256 checksum."

tar -xzf "$ARCHIVE" -C "$TMP_DIR" "$BINARY_NAME" || fail "Failed to extract '$BINARY_NAME' from $FILENAME."

# 5. Move to Install Directory
echo "Installing to $INSTALL_DIR..."
if [ -w "$INSTALL_DIR" ]; then
    install -m 0755 "$TMP_DIR/$BINARY_NAME" "$INSTALL_DIR/$BINARY_NAME" || fail_install
    # Under `sudo sh`, root can write anywhere: ask about the invoking user.
    if [ "$(id -u)" -ne 0 ] || { [ "${SUDO_USER:-root}" != root ] && sudo -u "$SUDO_USER" test -w "$INSTALL_DIR"; }; then
        echo "Warning: $INSTALL_DIR is writable by your user, so any process you run can replace $BINARY_NAME."
    fi
else
    # Owned by root, so that the user's processes can't rewrite it.
    sudo install -m 0755 -o root "$TMP_DIR/$BINARY_NAME" "$INSTALL_DIR/$BINARY_NAME" || fail_install
fi

echo "Successfully installed $BINARY_NAME!"
"$INSTALL_DIR/$BINARY_NAME" --version
