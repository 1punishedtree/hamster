#!/bin/sh
set -e

# Build a distributable .dmg for Apple Silicon (arm64) Macs.
# Usage: scripts/build-dmg.sh

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

APP_NAME="Hamster"
DIST_DIR="$ROOT/dist"
APP_BUNDLE="$DIST_DIR/$APP_NAME.app"
STAGING="$DIST_DIR/dmg-staging"
DMG="$DIST_DIR/$APP_NAME-arm64.dmg"

# Force an Apple Silicon build regardless of the host.
export GOOS=darwin
export GOARCH=arm64
export CGO_ENABLED=1

"$ROOT/scripts/build-app.sh"

echo "Checking architecture..."
lipo -archs "$APP_BUNDLE/Contents/MacOS/$APP_NAME"

echo "Staging dmg contents..."
rm -rf "$STAGING" "$DMG"
mkdir -p "$STAGING"
cp -R "$APP_BUNDLE" "$STAGING/"
ln -s /Applications "$STAGING/Applications"

echo "Creating $DMG..."
hdiutil create -volname "$APP_NAME" -srcfolder "$STAGING" -ov -format UDZO "$DMG" >/dev/null
rm -rf "$STAGING"

echo "Verifying dmg..."
hdiutil verify "$DMG" >/dev/null

echo "Done: $DMG"
