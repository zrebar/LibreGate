#!/usr/bin/env bash
set -euo pipefail

# Build a portable Linux AppImage for LibreGate.
# Usage: ./packaging/linux/build-appimage.sh <binary_path> <version> <arch> [output_dir]
#   arch: x86_64 or aarch64

BINARY_PATH="${1:?Usage: $0 <binary_path> <version> <arch> [output_dir]}"
VERSION="${2:?Usage: $0 <binary_path> <version> <arch> [output_dir]}"
ARCH="${3:?Usage: $0 <binary_path> <version> <arch> [output_dir]}"
OUT_DIR="${4:-dist}"

APP_ID="io.github.zrebar.libregate"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

APPDIR="$WORK_DIR/LibreGate.AppDir"
mkdir -p \
  "$APPDIR/usr/bin" \
  "$APPDIR/usr/share/applications" \
  "$APPDIR/usr/share/metainfo" \
  "$APPDIR/usr/share/icons/hicolor/256x256/apps" \
  "$APPDIR/usr/share/icons/hicolor/512x512/apps" \
  "$APPDIR/usr/share/icons/hicolor/scalable/apps" \
  "$OUT_DIR"

install -Dm755 "$BINARY_PATH" "$APPDIR/usr/bin/libregate"
install -Dm644 "packaging/linux/${APP_ID}.desktop" "$APPDIR/usr/share/applications/${APP_ID}.desktop"
install -Dm644 "packaging/linux/${APP_ID}.desktop" "$APPDIR/${APP_ID}.desktop"
install -Dm644 "packaging/linux/${APP_ID}.metainfo.xml" "$APPDIR/usr/share/metainfo/${APP_ID}.metainfo.xml"
install -Dm644 "assets/icon-256.png" "$APPDIR/usr/share/icons/hicolor/256x256/apps/${APP_ID}.png"
install -Dm644 "assets/icon-512.png" "$APPDIR/usr/share/icons/hicolor/512x512/apps/${APP_ID}.png"
install -Dm644 "assets/icon.svg" "$APPDIR/usr/share/icons/hicolor/scalable/apps/${APP_ID}.svg"
install -Dm644 "assets/icon-256.png" "$APPDIR/${APP_ID}.png"
ln -sf "${APP_ID}.png" "$APPDIR/.DirIcon"

cat > "$APPDIR/AppRun" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
HERE="$(dirname "$(readlink -f "$0")")"
export PATH="$HERE/usr/bin:$PATH"
exec "$HERE/usr/bin/libregate" "$@"
EOF
chmod +x "$APPDIR/AppRun"

APPIMAGETOOL="${APPIMAGETOOL:-}"
if [[ -z "$APPIMAGETOOL" ]]; then
  if command -v appimagetool >/dev/null 2>&1; then
    APPIMAGETOOL="$(command -v appimagetool)"
  else
    TOOL_ARCH="$ARCH"
    APPIMAGETOOL="$WORK_DIR/appimagetool-${TOOL_ARCH}.AppImage"
    curl -fsSL -o "$APPIMAGETOOL" \
      "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-${TOOL_ARCH}.AppImage"
    chmod +x "$APPIMAGETOOL"
  fi
fi

OUT_FILE="${OUT_DIR}/LibreGate-${VERSION}-linux-${ARCH}.AppImage"
export ARCH
export VERSION
"$APPIMAGETOOL" --appimage-extract-and-run --no-appstream "$APPDIR" "$OUT_FILE"
chmod +x "$OUT_FILE"
echo "Built AppImage: $OUT_FILE"
