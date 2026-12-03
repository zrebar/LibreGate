#!/usr/bin/env bash
set -euo pipefail

# Build macOS LibreGate.app, Universal .dmg, and .pkg installer.
# Must be run on macOS.
#
# Usage:
#   ./packaging/macos/build-macos.sh <version> <arm64_binary> <amd64_binary> [output_dir]
#   Or for a single architecture:
#   ./packaging/macos/build-macos.sh <version> <binary_path> "" [output_dir] [arch_label]
#
# Optional environment variables for Developer ID signing & notarization:
#   MACOS_SIGN_IDENTITY        Developer ID Application identity
#   MACOS_INSTALLER_IDENTITY   Developer ID Installer identity (for .pkg)
#   APPLE_ID                   Apple ID email for notarytool
#   APPLE_TEAM_ID              Apple Developer Team ID
#   APPLE_APP_SPECIFIC_PASSWORD App-specific password for notarytool

VERSION="${1:?Usage: $0 <version> <arm64_or_single_bin> <amd64_bin_or_empty> [output_dir] [arch_label]}"
BIN_PRIMARY="${2:?Missing primary binary path}"
BIN_SECONDARY="${3:-}"
OUT_DIR="${4:-dist}"
ARCH_LABEL="${5:-universal}"

CLEAN_VERSION="${VERSION#v}"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

mkdir -p "$OUT_DIR"
OUT_DIR_ABS="$(cd "$OUT_DIR" && pwd)"

APP_DIR="$WORK_DIR/LibreGate.app"
mkdir -p "$APP_DIR/Contents/MacOS" "$APP_DIR/Contents/Resources"

# 1. Create binary (Universal via lipo if both arm64 & amd64 binaries provided)
if [[ -n "$BIN_SECONDARY" ]]; then
  lipo -create -output "$APP_DIR/Contents/MacOS/libregate" "$BIN_PRIMARY" "$BIN_SECONDARY"
else
  cp "$BIN_PRIMARY" "$APP_DIR/Contents/MacOS/libregate"
fi
chmod +x "$APP_DIR/Contents/MacOS/libregate"

# 2. Generate AppIcon.icns from assets/icon-*.png
ICONSET="$WORK_DIR/AppIcon.iconset"
mkdir -p "$ICONSET"
cp assets/icon-16.png   "$ICONSET/icon_16x16.png"
cp assets/icon-32.png   "$ICONSET/icon_16x16@2x.png"
cp assets/icon-32.png   "$ICONSET/icon_32x32.png"
cp assets/icon-64.png   "$ICONSET/icon_32x32@2x.png"
cp assets/icon-128.png  "$ICONSET/icon_128x128.png"
cp assets/icon-256.png  "$ICONSET/icon_128x128@2x.png"
cp assets/icon-256.png  "$ICONSET/icon_256x256.png"
cp assets/icon-512.png  "$ICONSET/icon_256x256@2x.png"
cp assets/icon-512.png  "$ICONSET/icon_512x512.png"
cp assets/icon-1024.png "$ICONSET/icon_512x512@2x.png"
iconutil -c icns "$ICONSET" -o "$APP_DIR/Contents/Resources/AppIcon.icns"

# 3. Render Info.plist
sed "s|__VERSION__|${CLEAN_VERSION}|g" packaging/macos/Info.plist.tmpl > "$APP_DIR/Contents/Info.plist"

# 4. Code-sign .app bundle (Developer ID if configured, otherwise ad-hoc sign for Apple Silicon compatibility)
if [[ -n "${MACOS_SIGN_IDENTITY:-}" ]]; then
  codesign --force --deep --options runtime --timestamp \
    --entitlements packaging/macos/entitlements.plist \
    --sign "$MACOS_SIGN_IDENTITY" \
    "$APP_DIR"
else
  codesign --force --deep --sign - "$APP_DIR"
fi

# 5. Build drag-and-drop .dmg
DMG_STAGING="$WORK_DIR/dmg-root"
mkdir -p "$DMG_STAGING"
cp -R "$APP_DIR" "$DMG_STAGING/"
ln -s /Applications "$DMG_STAGING/Applications"

DMG_OUT="${OUT_DIR_ABS}/LibreGate-${VERSION}-macos-${ARCH_LABEL}.dmg"
rm -f "$DMG_OUT"
hdiutil create \
  -volname "LibreGate ${VERSION}" \
  -srcfolder "$DMG_STAGING" \
  -ov -format UDZO \
  "$DMG_OUT"

# 6. Build .pkg installer
PKG_ROOT="$WORK_DIR/pkg-root"
mkdir -p "$PKG_ROOT/Applications"
cp -R "$APP_DIR" "$PKG_ROOT/Applications/"

COMP_PKG="$WORK_DIR/LibreGate-component.pkg"
PKG_OUT="${OUT_DIR_ABS}/LibreGate-${VERSION}-macos-${ARCH_LABEL}.pkg"
rm -f "$PKG_OUT"

pkgbuild \
  --root "$PKG_ROOT" \
  --identifier "io.github.zrebar.libregate" \
  --version "$CLEAN_VERSION" \
  --install-location "/" \
  "$COMP_PKG"

if [[ -n "${MACOS_INSTALLER_IDENTITY:-}" ]]; then
  productbuild \
    --package "$COMP_PKG" \
    --sign "$MACOS_INSTALLER_IDENTITY" \
    "$PKG_OUT"
else
  productbuild \
    --package "$COMP_PKG" \
    "$PKG_OUT"
fi

# 7. Optional notarization when Apple Developer credentials are configured
if [[ -n "${MACOS_SIGN_IDENTITY:-}" && -n "${APPLE_ID:-}" && -n "${APPLE_TEAM_ID:-}" && -n "${APPLE_APP_SPECIFIC_PASSWORD:-}" ]]; then
  echo "Notarizing DMG and PKG with Apple notarytool..."
  xcrun notarytool submit "$DMG_OUT" \
    --apple-id "$APPLE_ID" \
    --team-id "$APPLE_TEAM_ID" \
    --password "$APPLE_APP_SPECIFIC_PASSWORD" \
    --wait
  xcrun stapler staple "$DMG_OUT"

  xcrun notarytool submit "$PKG_OUT" \
    --apple-id "$APPLE_ID" \
    --team-id "$APPLE_TEAM_ID" \
    --password "$APPLE_APP_SPECIFIC_PASSWORD" \
    --wait
  xcrun stapler staple "$PKG_OUT"
fi

# 8. Also archive portable .app.zip
ZIP_OUT="${OUT_DIR_ABS}/LibreGate-${VERSION}-macos-${ARCH_LABEL}.app.zip"
rm -f "$ZIP_OUT"
(cd "$WORK_DIR" && ditto -c -k --keepParent "LibreGate.app" "$ZIP_OUT")

echo "Built macOS packages:"
echo "  - $DMG_OUT"
echo "  - $PKG_OUT"
echo "  - $ZIP_OUT"
