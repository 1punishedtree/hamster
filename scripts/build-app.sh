#!/bin/sh
set -e

# Assemble a macOS .app bundle so the Finder and Dock show the Hamster icon.
# Usage: scripts/build-app.sh
#        VERSION=1.2.0 BUILD_NUMBER=7 scripts/build-app.sh

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

APP_NAME="Hamster"
BUNDLE_ID="com.hamster.desktop"
DIST_DIR="$ROOT/dist"
APP_BUNDLE="$DIST_DIR/$APP_NAME.app"
ICON_SOURCE="$ROOT/assets/hamster-icon.png"
# One version number feeds both the About page and Info.plist.
VERSION="${VERSION:-1.0.0}"
BUILD_NUMBER="${BUILD_NUMBER:-1}"
VERSION_VAR="github.com/15b883/hamster/internal/services.Version"

case "$VERSION" in
  ""|*[!0-9A-Za-z.+-]*) echo "Invalid VERSION: $VERSION" >&2; exit 1 ;;
esac
case "$BUILD_NUMBER" in
  ""|*[!0-9.]*) echo "Invalid BUILD_NUMBER: $BUILD_NUMBER" >&2; exit 1 ;;
esac

echo "Building release binary $VERSION ($BUILD_NUMBER)..."
mkdir -p "$DIST_DIR"
go build -tags production -ldflags "-X $VERSION_VAR=$VERSION" -o "$DIST_DIR/$APP_NAME" .

echo "Assembling $APP_BUNDLE..."
rm -rf "$APP_BUNDLE"
mkdir -p "$APP_BUNDLE/Contents/MacOS" "$APP_BUNDLE/Contents/Resources"
cp "$DIST_DIR/$APP_NAME" "$APP_BUNDLE/Contents/MacOS/$APP_NAME"

if [ -f "$ICON_SOURCE" ]; then
  echo "Building app icon..."
  ICONSET="$DIST_DIR/AppIcon.iconset"
  rm -rf "$ICONSET"
  mkdir -p "$ICONSET"
  for size in 16 32 128 256 512; do
    sips -z "$size" "$size" "$ICON_SOURCE" --out "$ICONSET/icon_${size}x${size}.png" >/dev/null
    double=$((size * 2))
    sips -z "$double" "$double" "$ICON_SOURCE" --out "$ICONSET/icon_${size}x${size}@2x.png" >/dev/null
  done
  iconutil -c icns "$ICONSET" -o "$APP_BUNDLE/Contents/Resources/AppIcon.icns"
  rm -rf "$ICONSET"
fi

cat > "$APP_BUNDLE/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleExecutable</key>
  <string>$APP_NAME</string>
  <key>CFBundleIdentifier</key>
  <string>$BUNDLE_ID</string>
  <key>CFBundleName</key>
  <string>$APP_NAME</string>
  <key>CFBundleDisplayName</key>
  <string>$APP_NAME</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundleShortVersionString</key>
  <string>$VERSION</string>
  <key>CFBundleVersion</key>
  <string>$BUILD_NUMBER</string>
  <key>LSMinimumSystemVersion</key>
  <string>13.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>NSLocalNetworkUsageDescription</key>
  <string>Hamster 需要访问局域网中的群晖 NAS。</string>
</dict>
</plist>
PLIST

SIGN_IDENTITY="${SIGN_IDENTITY:-Hamster Local Dev Signer}"
if security find-identity -v -p codesigning 2>/dev/null | grep -q "$SIGN_IDENTITY"; then
  echo "Signing with local identity: $SIGN_IDENTITY..."
  codesign --force --sign "$SIGN_IDENTITY" "$APP_BUNDLE"
else
  echo "Local signing identity '$SIGN_IDENTITY' not found; falling back to ad-hoc signing." >&2
  echo "Saved keychain items may require re-entry after each rebuild until a stable identity exists." >&2
  codesign --force --sign - "$APP_BUNDLE"
fi

echo "Done: $APP_BUNDLE"
