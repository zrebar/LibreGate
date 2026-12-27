#!/bin/sh
# Checks that every packaging file names the same version as the latest
# release tag, or as CHECK_VERSION when set (for example before tagging a
# new release: CHECK_VERSION=1.0.7 make check-version).
set -eu
cd "$(dirname "$0")/.."

version="${CHECK_VERSION:-$(git describe --tags --abbrev=0 --match 'v[0-9]*')}"
version="${version#v}"
status=0

check() { # file, text that must appear in it
	if ! grep -qF -- "$2" "$1"; then
		echo "✗ $1: expected \"$2\""
		status=1
	fi
}

check FyneApp.toml "Version = \"$version\""
check CHANGELOG.md "## [$version]"
check packaging/linux/io.github.zrebar.libregate.metainfo.xml "<release version=\"$version\""
check packaging/arch/PKGBUILD "pkgver=$version"
check packaging/homebrew/libregate.rb "version \"$version\""
check packaging/flatpak/io.github.zrebar.libregate.yml "FLATPAK_BUILDER_VERSION:-v$version}"
check packaging/windows/libregate.iss "#define AppVersion \"$version\""
check packaging/windows/scoop-libregate.json "\"version\": \"$version\""
check packaging/windows/scoop-libregate.json "/download/v$version/"
for f in packaging/windows/winget/*.yaml; do
	check "$f" "PackageVersion: $version"
done
check packaging/windows/winget/zrebar.LibreGate.installer.yaml "/download/v$version/"

if [ "$status" -eq 0 ]; then
	echo "✓ All packaging files name version $version"
fi
exit "$status"
