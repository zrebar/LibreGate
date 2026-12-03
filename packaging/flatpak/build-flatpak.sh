#!/usr/bin/env bash
set -euo pipefail

# Build a single-file distributable .flatpak bundle from a compiled LibreGate binary.
# Does not require downloading the full Freedesktop SDK locally.
# Usage: ./packaging/flatpak/build-flatpak.sh <binary_path> <version> <arch> [output_dir]
#   arch: x86_64 or aarch64

BINARY_PATH="${1:?Usage: $0 <binary_path> <version> <arch> [output_dir]}"
VERSION="${2:?Usage: $0 <binary_path> <version> <arch> [output_dir]}"
ARCH="${3:?Usage: $0 <binary_path> <version> <arch> [output_dir]}"
OUT_DIR="${4:-dist}"

APP_ID="io.github.zrebar.libregate"
RUNTIME="org.freedesktop.Platform"
SDK="org.freedesktop.Sdk"
RUNTIME_VER="24.08"

WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

BUILD_DIR="$WORK_DIR/build"
REPO_DIR="$WORK_DIR/repo"
mkdir -p "$OUT_DIR" "$BUILD_DIR/files" "$REPO_DIR"

cat > "$BUILD_DIR/metadata" << EOF
[Application]
name=${APP_ID}
runtime=${RUNTIME}/${ARCH}/${RUNTIME_VER}
sdk=${SDK}/${ARCH}/${RUNTIME_VER}
command=libregate
EOF

install -Dm755 "$BINARY_PATH" "$BUILD_DIR/files/bin/libregate"
install -Dm644 "packaging/linux/${APP_ID}.desktop" "$BUILD_DIR/files/share/applications/${APP_ID}.desktop"
install -Dm644 "packaging/linux/${APP_ID}.metainfo.xml" "$BUILD_DIR/files/share/metainfo/${APP_ID}.metainfo.xml"
for sz in 16 32 48 64 128 256 512; do
  install -Dm644 "assets/icon-${sz}.png" "$BUILD_DIR/files/share/icons/hicolor/${sz}x${sz}/apps/${APP_ID}.png"
done
install -Dm644 "assets/icon.svg" "$BUILD_DIR/files/share/icons/hicolor/scalable/apps/${APP_ID}.svg"

flatpak build-finish "$BUILD_DIR" \
  --command=libregate \
  --share=ipc \
  --share=network \
  --socket=fallback-x11 \
  --socket=wayland \
  --device=dri \
  --talk-name=org.freedesktop.Flatpak \
  --talk-name=org.kde.StatusNotifierWatcher \
  --talk-name=org.freedesktop.Notifications

flatpak build-export --arch="$ARCH" "$REPO_DIR" "$BUILD_DIR" stable

OUT_FILE="${OUT_DIR}/LibreGate-${VERSION}-linux-${ARCH}.flatpak"
flatpak build-bundle --arch="$ARCH" \
  --runtime-repo=https://flathub.org/repo/flathub.flatpakrepo \
  "$REPO_DIR" "$OUT_FILE" "$APP_ID" stable

echo "Built Flatpak bundle: $OUT_FILE"
