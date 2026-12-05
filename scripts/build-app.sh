#!/bin/sh
set -e

# Assemble a macOS .app bundle so the Finder and Dock show the Hamster icon.
# Usage: scripts/build-app.sh
#        VERSION=1.2.0 BUILD_NUMBER=7 scripts/build-app.sh
#        ARCH=amd64 BIN=dist/darwin-amd64/Hamster APP_BUNDLE=dist/darwin-amd64/Hamster.app scripts/build-app.sh
#
# ARCH is arm64 or amd64. Leave it unset to build for this machine and write
# dist/Hamster.app, which `make open` launches.

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

APP_NAME="Hamster"
BUNDLE_ID="com.hamster.desktop"
DIST_DIR="$ROOT/dist"
ICON_SOURCE="$ROOT/assets/hamster-icon.png"
# One version number feeds both the About page and Info.plist.
VERSION="${VERSION:-1.0.0}"
BUILD_NUMBER="${BUILD_NUMBER:-1}"
VERSION_VAR="github.com/15b883/hamster/internal/services.Version"
ARCH="${ARCH:-}"
BIN="${BIN:-$DIST_DIR/$APP_NAME}"
APP_BUNDLE="${APP_BUNDLE:-$DIST_DIR/$APP_NAME.app}"

case "$VERSION" in
  ""|*[!0-9A-Za-z.+-]*) echo "Invalid VERSION: $VERSION" >&2; exit 1 ;;
esac
case "$BUILD_NUMBER" in
  ""|*[!0-9.]*) echo "Invalid BUILD_NUMBER: $BUILD_NUMBER" >&2; exit 1 ;;
esac

host_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo amd64 ;;
    arm64|aarch64) echo arm64 ;;
    *) echo "unsupported machine: $(uname -m)" >&2; exit 1 ;;
  esac
}

if [ -n "$ARCH" ]; then
  case "$ARCH" in
    arm64|amd64) ;;
    *) echo "Invalid ARCH: $ARCH (want arm64 or amd64)" >&2; exit 1 ;;
  esac
  export GOOS=darwin
  export GOARCH="$ARCH"
  export CGO_ENABLED=1
  HOST_ARCH="$(host_arch)"
  if [ "$ARCH" != "$HOST_ARCH" ]; then
    SDK="$(xcrun --sdk macosx --show-sdk-path)"
    case "$ARCH" in
      amd64) CLANG_ARCH=x86_64 ;;
      arm64) CLANG_ARCH=arm64 ;;
    esac
    export CC="clang -arch $CLANG_ARCH"
    export CGO_CFLAGS="-arch $CLANG_ARCH -isysroot $SDK"
    export CGO_LDFLAGS="-arch $CLANG_ARCH -isysroot $SDK"
  fi
fi

echo "Building release binary $VERSION ($BUILD_NUMBER)${ARCH:+ for $ARCH}..."
mkdir -p "$(dirname "$BIN")"
go build -tags production -ldflags "-X $VERSION_VAR=$VERSION" -o "$BIN" .

echo "Assembling $APP_BUNDLE..."
rm -rf "$APP_BUNDLE"
mkdir -p "$APP_BUNDLE/Contents/MacOS" "$APP_BUNDLE/Contents/Resources"
cp "$BIN" "$APP_BUNDLE/Contents/MacOS/$APP_NAME"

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
if [ "$SIGN_IDENTITY" = "-" ]; then
  echo "Ad-hoc signing (not an Apple Developer ID)..."
  codesign --force --sign - "$APP_BUNDLE"
elif security find-identity -v -p codesigning 2>/dev/null | grep -q "$SIGN_IDENTITY"; then
  echo "Signing with local identity: $SIGN_IDENTITY..."
  codesign --force --sign "$SIGN_IDENTITY" "$APP_BUNDLE"
else
  echo "Local signing identity '$SIGN_IDENTITY' not found; falling back to ad-hoc signing." >&2
  echo "Saved keychain items may require re-entry after each rebuild until a stable identity exists." >&2
  codesign --force --sign - "$APP_BUNDLE"
fi

echo "Done: $APP_BUNDLE"
