#!/bin/sh
set -e

# Build a per-user Windows installer (NSIS).
# The Go binary can be cross-compiled. makensis must be on PATH
# (macOS: brew install makensis).
# Usage: scripts/build-windows.sh
#        VERSION=1.2.0 scripts/build-windows.sh

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

if ! command -v makensis >/dev/null 2>&1; then
  echo "makensis is required. On macOS: brew install makensis" >&2
  exit 1
fi

APP_NAME="Hamster"
VERSION="${VERSION:-1.0.0}"
DIST_DIR="$ROOT/dist"
STAGE="$DIST_DIR/windows-amd64"
EXE="$STAGE/$APP_NAME.exe"
SETUP="$DIST_DIR/$APP_NAME-$VERSION-windows-amd64-setup.exe"
VERSION_VAR="github.com/15b883/hamster/internal/services.Version"

case "$VERSION" in
  ""|*[!0-9A-Za-z.+-]*) echo "Invalid VERSION: $VERSION" >&2; exit 1 ;;
esac

echo "Building Windows amd64 binary $VERSION..."
mkdir -p "$STAGE"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -tags production -ldflags "-H windowsgui -X $VERSION_VAR=$VERSION" -o "$EXE" .

echo "Creating $SETUP..."
makensis \
  -DAPP_VERSION="$VERSION" \
  -DEXE="$EXE" \
  -DOUTFILE="$SETUP" \
  "$ROOT/scripts/windows/hamster.nsi" >/dev/null

echo "Done: $SETUP"
echo "Windows SmartScreen will warn: this installer is not signed."
