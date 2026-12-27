# Packaging & Store Distribution Guide

This directory contains all packaging manifests and build scripts used to distribute **LibreGate** across Linux, macOS, Windows, and BSD with minimal codebase changes.

## Automated Release Artifacts

Before tagging, update the version in `FyneApp.toml`, `CHANGELOG.md`, the AppStream metainfo and the store manifests in this folder, then check that they all agree:

```bash
CHECK_VERSION=1.0.7 make check-version   # without CHECK_VERSION it checks against the latest tag
```

Whenever a tag matching `v*` is pushed (e.g. `git tag v0.7.0 && git push origin v0.7.0`), [`.github/workflows/release.yml`](../.github/workflows/release.yml) automatically builds and attaches the following assets to the GitHub Release:

| Platform | Architecture | Formats Produced |
| :--- | :--- | :--- |
| **Linux** | `amd64` (`x86_64`), `arm64` (`aarch64`) | `.AppImage`, `.deb`, `.rpm`, `.pkg.tar.zst` (Arch), `.apk` (Alpine), `.flatpak` bundle, `.tar.gz` |
| **Linux (Snap)** | `amd64` | `.snap` (built via Snapcraft) |
| **macOS** | Universal (`arm64` + `x86_64`) | `.dmg` (drag-and-drop), `.pkg` (installer), `.app.zip`, `.tar.gz` |
| **Windows** | `amd64` (`x86_64`) | `-setup.exe` (Inno Setup installer), `.zip` (portable) |
| **All** | — | `SHA256SUMS.txt` |

---

## Local Packaging Commands

```sh
# Linux: .deb, .rpm, .pkg.tar.zst, .apk (requires nfpm) and .AppImage
make package-linux

# Linux: single-file .flatpak bundle (requires flatpak + org.freedesktop.Platform//26.08)
make package-flatpak

# Linux: .snap package (requires snapcraft)
snapcraft pack

# macOS: Universal LibreGate.app, .dmg, .pkg, and .app.zip (run on macOS)
make package-macos

# Cross-platform via Fyne CLI (optional, uses FyneApp.toml)
fyne package -icon assets/icon.png
```

---

## Publishing to Stores & Package Repositories

### Flathub (Flatpak)
1. Fork [`flathub/flathub`](https://github.com/flathub/flathub) and follow the [App Submission Guide](https://docs.flathub.org/docs/for-app-authors/submission).
2. Use [`packaging/flatpak/io.github.zrebar.libregate.yml`](./flatpak/io.github.zrebar.libregate.yml) as the base manifest (pointing `sources` to the tagged release tarball or commit + generated `modules.txt` via [`flatpak-go-mod-generator`](https://github.com/flatpak/flatpak-builder-tools/tree/master/go-get)).
3. Note that LibreGate requests `--talk-name=org.freedesktop.Flatpak` so it can invoke the host's `openvpn` binary via `pkexec` (`flatpak-spawn --host`). Explain this briefly in the Flathub review PR.

### Snap Store
1. Register the snap name `libregate` at [snapcraft.io](https://snapcraft.io/).
2. Request **classic confinement** review on the [Snapcraft Forum](https://forum.snapcraft.io/) (needed to invoke host `pkexec` and manage OpenVPN TUN routes).
3. Export your store credentials (`snapcraft export-login --snaps=libregate --acls=package_access,package_push,package_update,package_release -`) and add them as a repository secret named `SNAPCRAFT_STORE_CREDENTIALS` to enable automatic Snap Store uploads on release tags.

### Arch Linux (AUR)
1. Update `pkgver` and `sha256sums` in [`packaging/arch/PKGBUILD`](./arch/PKGBUILD) using `updpkgsums`.
2. Generate `.SRCINFO` (`makepkg --printsrcinfo > .SRCINFO`) and push to `ssh://aur@aur.archlinux.org/libregate.git`.

### Homebrew (macOS)
Option A — **Personal Tap** (instant, no review wait):
1. Create a repo named `homebrew-tap` under your GitHub account (`zrebar/homebrew-tap`).
2. Copy [`packaging/homebrew/libregate.rb`](./homebrew/libregate.rb) into `Casks/libregate.rb` and update `version` and `sha256` from `SHA256SUMS.txt`.
3. Users can then install both LibreGate and OpenVPN in one command:
   ```sh
   brew install --cask zrebar/tap/libregate
   ```

Option B — **Official `homebrew-cask`**: Submit a PR to [`Homebrew/homebrew-cask`](https://github.com/Homebrew/homebrew-cask) once the project meets their notability criteria.

### macOS Code Signing, Notarization & Mac App Store
- **Direct Distribution (DMG / PKG / Homebrew) without Gatekeeper warnings:**
  Add these optional GitHub Repository Secrets and the release workflow will automatically sign and notarize `.dmg` and `.pkg` builds:
  - `MACOS_CERTIFICATE` (base64-encoded Developer ID Application `.p12`)
  - `MACOS_CERTIFICATE_PWD`
  - `MACOS_SIGN_IDENTITY` (e.g. `Developer ID Application: Your Name (TEAMID)`)
  - `MACOS_INSTALLER_IDENTITY` (optional, for signing `.pkg`)
  - `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_SPECIFIC_PASSWORD`
- **Mac App Store Note:**
  Apple requires all Mac App Store apps to enable strict App Sandbox (`com.apple.security.app-sandbox`), which prohibits invoking external CLI binaries like `openvpn` via `osascript` / administrator privileges. Submitting to the Mac App Store would require replacing the external `openvpn` process with a native Swift/Objective-C `NEPacketTunnelProvider` Network Extension signed with a Mac App Store provisioning profile. Until such a dedicated extension exists, macOS users should install LibreGate via the signed `.dmg`, `.pkg`, or Homebrew Cask.

### Windows Package Managers (WinGet & Scoop)
- **WinGet:** Update `PackageVersion`, `InstallerUrl`, and `InstallerSha256` in [`packaging/windows/winget/`](./windows/winget/) and submit a PR to [`microsoft/winget-pkgs`](https://github.com/microsoft/winget-pkgs) (or run `wingetcreate update`). WinGet automatically installs `OpenVPNTechnologies.OpenVPN` as a dependency.
- **Scoop:** Add [`packaging/windows/scoop-libregate.json`](./windows/scoop-libregate.json) to a Scoop bucket (e.g. `zrebar/scoop-bucket`) or submit it to [`ScoopInstaller/Extras`](https://github.com/ScoopInstaller/Extras).
