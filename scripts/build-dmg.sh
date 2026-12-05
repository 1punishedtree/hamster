#!/bin/sh
set -e

# Build one macOS disk image.
# Usage: scripts/build-dmg.sh arm64
#        scripts/build-dmg.sh amd64
#        VERSION=1.2.0 scripts/build-dmg.sh arm64
#
# Release images are ad-hoc signed. They are not notarized, so another Mac
# will ask before opening them. See the README.

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

ARCH="${1:-arm64}"
case "$ARCH" in
  arm64|amd64) ;;
  *) echo "usage: scripts/build-dmg.sh arm64|amd64" >&2; exit 1 ;;
esac

APP_NAME="Hamster"
VERSION="${VERSION:-1.0.0}"
DIST_DIR="$ROOT/dist"
STAGE="$DIST_DIR/darwin-$ARCH"
APP_BUNDLE="$STAGE/$APP_NAME.app"
DMG="$DIST_DIR/$APP_NAME-$VERSION-macos-$ARCH.dmg"
STAGING="$DIST_DIR/dmg-staging-$ARCH"

export ARCH
export BIN="$STAGE/$APP_NAME"
export APP_BUNDLE
# Do not sign release builds with the local dev identity. That certificate
# is not on anyone else's Mac, and Apple Silicon still needs some signature.
export SIGN_IDENTITY="${SIGN_IDENTITY:--}"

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
