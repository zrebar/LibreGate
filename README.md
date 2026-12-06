<div align="center">

<img src="./assets/icon.png" width="110" alt="LibreGate — Free & Open Source VPN Client for VPN Gate" />

# LibreGate

**Free & Open Source Lightweight Cross-Platform Client for [VPN Gate](https://www.vpngate.net/) (Linux, macOS, Windows & BSD)**

*Connect to thousands of free public VPN relays worldwide in seconds, lightweight, portable, and built with Go & [Fyne](https://fyne.io/).*

[![CI](https://github.com/zrebar/LibreGate/actions/workflows/ci.yml/badge.svg)](https://github.com/zrebar/LibreGate/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zrebar/LibreGate?label=release&color=3B82F6)](https://github.com/zrebar/LibreGate/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Go Report Card](https://goreportcard.com/badge/github.com/zrebar/LibreGate)](https://goreportcard.com/report/github.com/zrebar/LibreGate)
[![License: LGPL v3](https://img.shields.io/badge/License-LGPL%20v3-10B981.svg)](./LICENSE)
[![Platforms](https://img.shields.io/badge/Platforms-Linux%20%7C%20macOS%20%7C%20Windows%20%7C%20BSD-slate.svg)](#-quick-start)

[Quick Start](#-quick-start) • [Screenshot](#-screenshot) • [Features](#-features) • [All Platforms & Formats](#-installation--packaging) • [Usage](#-usage) • [Configuration](#-configuration) • [Troubleshooting](#-troubleshooting)
  
</div>
 
---

## ✨ Overview

**LibreGate** is a free, open-source, cross-platform desktop client for connecting to public OpenVPN relays provided by the **VPN Gate Academic Experiment Project** (University of Tsukuba, Japan / SoftEther).

Cross-Platform, No dependency, no JS, No Electron, and no Python, Portable. Supports **real-time connection state**, **live download/upload throughput**, **verified public IP**, **in-app OpenVPN logs**, and **reliable 1-click Connect & Disconnect** across **Linux**, **macOS**, **Windows**, and **BSD**.
1-file, 1-click, 1-minute install, and 1-click connect to thousands of free public VPN relays worldwide.
 
---


## 📸 Screenshot

<div align="center">
  <img src="./assets/LibreGate-VPN-Linux.png" alt="LibreGate Desktop VPN Client Interface" width="900" />
</div>

---


## ⚡ Quick Start

**TLDR**: Just download 1 binary from the releases page for your OS, install OpenVPN once, and click **Quick Connect, you don't need to read the rest**.

Pick your operating system to get running in under a minute — grab the latest files from [**GitHub Releases**](https://github.com/zrebar/LibreGate/releases/latest):

| Platform | Fastest & Easiest Way | OpenVPN Included? |
| :--- | :--- | :--- |
| **Debian / Ubuntu / Mint / Pop!_OS** | Download **`.deb`** → `sudo apt install ./libregate-*.deb` | ✅ Auto-installed |
| **Fedora / RHEL / openSUSE** | Download **`.rpm`** → `sudo dnf install ./libregate-*.rpm` | ✅ Auto-installed |
| **Arch Linux / Manjaro** | Download **`.pkg.tar.zst`** → `sudo pacman -U ./libregate-*.pkg.tar.zst` | ✅ Auto-installed |
| **Any Linux (Universal)** | Download **`.AppImage`** → `chmod +x LibreGate-*.AppImage && ./LibreGate-*.AppImage` | Install `openvpn` once |
| **macOS (Apple Silicon & Intel)** | Download Universal **`.dmg`** (or **`.pkg`**) → drag to **Applications** | `brew install openvpn` |
| **Windows (64-bit)** | Download **`-setup.exe`** (or portable **`.zip`**) → run installer | `winget install OpenVPNTechnologies.OpenVPN` |

> **Tip:** Once installed, just open **LibreGate**, click **Quick Connect** (or pick any country from the list), and approve the native OS administrator prompt to start your tunnel.
 
---

## 🚀 Features

| Category | Capabilities |
| :--- | :--- |
| **Always-Visible Status Bar** | Persistent top status card with live state badge (`Disconnected`, `Connecting`, `Connected`, `Reconnecting`, `Error`), session timer, verified public IP, live download/upload speed, and real-time throughput sparkline. |
| **Smart Quick Connect & Failover** | **Quick Connect** picks the best-ranked relay (or your preferred country) and automatically fails over to the next candidate on timeout or `AUTH_FAILED`. Disconnect cleanly from the top bar, active row, or OS system tray — without a second password prompt. |
| **Real Client-Side Ping & Filters** | Measure **actual TCP latency** from your machine with **Test Ping**, filter by **Country**, **Protocol** (`TCP` / `UDP`), **Favorites**, or instant keyword search, and sort by **Score**, **Speed**, **Ping**, **Country**, **Sessions**, or **Uptime**. |
| **Hardened Security & DNS Protection** | Untrusted volunteer `.ovpn` profiles are sanitized before running OpenVPN (stripping `script-security`, `up`/`down`, `plugin`, `management`, etc.), HTTPS-only API fetch by default, plus platform **DNS leak protection** and one-click **IP & Tunnel Verification**. |
| **Censorship-Resilient Networking** | Configure custom VPN Gate **API mirror URLs**, an **HTTP/SOCKS5 proxy** for server list fetching, or **import local `.ovpn` profiles** directly into the server list. |
| **Headless CLI & Power-User Tools** | Run `libregate list`, `libregate connect --country JP`, or `libregate ip` from the terminal, minimize to a **dynamic status-badged system tray**, inspect read-only filterable **OpenVPN Logs**, and optionally install a **Linux Polkit rule** (`make install-polkit`) for passwordless relay switching. |

---

## 📦 Installation & Packaging

All prebuilt binaries, installers, packages, and `SHA256SUMS.txt` are published on [**GitHub Releases**](https://github.com/zrebar/LibreGate/releases/latest).

### 🐧 Linux (`amd64` & `arm64`)

Choose the format that fits your distribution best:

#### Native Packages *(Recommended — automatically installs `openvpn`)*
- **Ubuntu / Debian / Linux Mint / Pop!_OS (`.deb`)**
  ```sh
  sudo apt install ./libregate-*-linux-amd64.deb
  ```
- **Fedora / RHEL / Rocky / openSUSE (`.rpm`)**
  ```sh
  sudo dnf install ./libregate-*-linux-amd64.rpm
  ```
- **Arch Linux / Manjaro (`.pkg.tar.zst` or AUR)**
  ```sh
  sudo pacman -U ./libregate-*-linux-amd64.pkg.tar.zst
  ```
  *(An AUR-ready [`PKGBUILD`](./packaging/arch/PKGBUILD) is also included.)*
- **Alpine Linux (`.apk`)**
  ```sh
  sudo apk add --allow-untrusted ./libregate-*-linux-amd64.apk
  ```

#### Universal Linux Formats *(AppImage, Flatpak, Snap)*
- **AppImage (Zero install, works on any distro)**
  ```sh
  # Ensure OpenVPN is installed once (apt/dnf/pacman install openvpn)
  chmod +x LibreGate-*-linux-x86_64.AppImage
  ./LibreGate-*-linux-x86_64.AppImage
  ```
- **Flatpak (`.flatpak` bundle)**
  ```sh
  # Requires openvpn installed on the host
  flatpak install --user ./LibreGate-*-linux-x86_64.flatpak
  flatpak run io.github.zrebar.libregate
  ```
- **Snap (`.snap` package — bundles `openvpn`)**
  ```sh
  sudo snap install --classic --dangerous ./LibreGate-*-linux-amd64.snap
  libregate
  ```

<details>
<summary><b>Portable Tarball (<code>.tar.gz</code>)</b></summary>

```sh
tar -xzf libregate-*-linux-amd64.tar.gz
./libregate
```
</details>

---

### 🍎 macOS (Universal — Apple Silicon & Intel)

1. **Install OpenVPN** via [Homebrew](https://brew.sh/):
   ```sh
   brew install openvpn
   ```
   > LibreGate automatically detects both Apple Silicon (`/opt/homebrew/sbin/openvpn`) and Intel (`/usr/local/sbin/openvpn`) installations.

2. **Install LibreGate** using any format from [GitHub Releases](https://github.com/zrebar/LibreGate/releases/latest):
   - **`.dmg` Disk Image (Recommended):** Open `LibreGate-*-macos-universal.dmg` and drag **LibreGate** into **Applications**.
   - **`.pkg` Installer:** Double-click `LibreGate-*-macos-universal.pkg` to install directly to `/Applications`.
   - **`.app.zip` Portable:** Unzip and move `LibreGate.app` wherever you like.
   - **Homebrew Cask:** A Cask formula (which installs `openvpn` automatically) is provided in [`packaging/homebrew/libregate.rb`](./packaging/homebrew/libregate.rb).

> **Gatekeeper note:** If macOS reports that the app is from an unidentified developer on unsigned builds, right-click **LibreGate.app → Open**, or run:
> ```sh
> xattr -cr /Applications/LibreGate.app
> ```
> *(For Mac App Store & notarization details, see [`packaging/README.md`](./packaging/README.md).)*

---

### 🪟 Windows (64-bit)

1. **Install OpenVPN** (one-time setup):
   ```powershell
   winget install OpenVPNTechnologies.OpenVPN
   ```
   *(Or download the official installer from [openvpn.net/community-downloads](https://openvpn.net/community-downloads/).)*

2. **Install LibreGate** from [GitHub Releases](https://github.com/zrebar/LibreGate/releases/latest):
   - **Installer (Recommended):** Run `LibreGate-*-windows-amd64-setup.exe` (adds Start Menu shortcut and clean uninstaller).
   - **Portable ZIP:** Extract `libregate-*-windows-amd64.zip` and double-click `libregate.exe`.
   - **WinGet & Scoop:** Package manifests are included in [`packaging/windows/`](./packaging/windows/).

---

### 😈 FreeBSD & OpenBSD

LibreGate supports FreeBSD and OpenBSD via `pkexec` or `doas`:

```sh
# Install Go 1.24+, OpenVPN, and X11/OpenGL development packages, then build:
git clone https://github.com/zrebar/LibreGate.git
cd LibreGate
make build
./dist/libregate
```

---

<details>
<summary><h3>🛠️ Build from Source & Local Packaging</h3></summary>

**Prerequisites:** Go **1.24+**, OpenVPN, and platform graphics headers:
- **Debian / Ubuntu:** `sudo apt install -y openvpn libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev`
- **Fedora:** `sudo dnf install -y openvpn mesa-libGL-devel libX11-devel libXcursor-devel libXrandr-devel libXinerama-devel libXi-devel libXxf86vm-devel libxkbcommon-devel wayland-devel`
- **Arch Linux:** `sudo pacman -S openvpn go base-devel libxcursor libxrandr libxinerama libxi libxkbcommon mesa`
- **macOS:** `xcode-select --install && brew install go openvpn`

```sh
git clone https://github.com/zrebar/LibreGate.git
cd LibreGate
make build
./dist/libregate
```

**Install to your Linux desktop launcher (`~/.local`):**
```sh
make install-linux
# To remove later:
make uninstall-linux
```

**Build packages locally:**
```sh
make package-linux    # AppImage + .deb/.rpm/.pkg.tar.zst/.apk (if nfpm installed)
make package-flatpak  # Single-file .flatpak bundle
make package-macos    # Universal .dmg, .pkg, and .app.zip (on macOS)
```

See [`packaging/README.md`](./packaging/README.md) for full store publishing instructions (Flathub, Snap Store, AUR, Homebrew Tap, WinGet, Scoop, and Apple notarization).

</details>

---

## 🧭 Usage

### Desktop GUI
1. Launch **LibreGate** — cached and custom imported servers appear instantly while fresh relays refresh automatically from VPN Gate.
2. Search or filter by **Country**, **Protocol** (`TCP` / `UDP`), or **Favorites**, click **Test Ping** to measure real latency from your machine, and click any column header (`Country`, `Speed`, `Ping`, `Score`) to sort.
3. Click **Connect** on any server — or click **Quick Connect** to pick the top-ranked relay automatically with smart failover.
4. Approve the native OS administrator prompt once to bring up the VPN tunnel (on Linux, run `make install-polkit` if you want passwordless switching).
5. Track live status, duration, verified public IP, bandwidth, and throughput sparkline in the top card, run **IP Check** or open **Logs** anytime, and click **Disconnect** when finished.

### Headless CLI Mode
```sh
libregate list --country Japan --proto TCP --ping --limit 15
libregate connect --country JP --failover
libregate connect --ip 219.100.37.84
libregate ip
```

---

## ⚙️ Configuration

Preferences can be edited directly from the in-app **Settings** dialog (gear icon) and are stored in your OS's standard user config directory:

| OS | Config File Path | Runtime / Cache Directory |
| :--- | :--- | :--- |
| **Linux** | `~/.config/libregate/config.json` | `~/.cache/libregate` |
| **macOS** | `~/Library/Application Support/libregate/config.json` | `~/Library/Caches/libregate` |
| **Windows** | `%AppData%\libregate\config.json` | `%LocalAppData%\libregate` |

```json
{
  "vpn_command": "",
  "theme": "system",
  "auto_refresh": true,
  "legacy_ciphers": true,
  "extra_args": [],
  "favorites": [],
  "sort_by": "score",
  "sort_asc": false
}
```

- Leave `"vpn_command"` empty for automatic OpenVPN discovery, or specify a custom binary path.

---

## 🛠️ Troubleshooting

- **OpenVPN not found:**
  - **Linux:** Install via your package manager (`sudo apt install openvpn`, `sudo dnf install openvpn`, `sudo pacman -S openvpn`) and click **Test OpenVPN** in **Settings**.
  - **macOS:** Run `brew install openvpn` and click **Test OpenVPN** in **Settings**.
  - **Windows:** Run `winget install OpenVPNTechnologies.OpenVPN` or install OpenVPN Community Edition, then verify in **Settings**.
- **No password prompt on minimal Linux WMs (i3, Sway, Hyprland):** Ensure a PolicyKit agent (e.g. `polkit-gnome`, `lxqt-policykit`, or `hyprpolkitagent`) is running, or LibreGate will fall back to an installed terminal emulator with `sudo`.
- **Flatpak cannot find OpenVPN:** Ensure `openvpn` and `pkexec` (polkit) are installed on your host Linux system; the Flatpak bridges to them securely via `flatpak-spawn --host`.
- **Connection fails on OpenVPN 2.6 / 2.7:** Keep **Enable legacy cipher compatibility** enabled in **Settings** — many VPN Gate relays still negotiate `AES-128-CBC`.
- **Server rejects connection (`AUTH_FAILED` or timeout):** VPN Gate relays are volunteer-run and can fill up or go offline; click **Refresh** and try another high-score server.

---

## 🏗️ Project Structure

```text
LibreGate/
├── cmd/libregate/       # Application entrypoint (-version flag, wiring)
├── assets/              # Embedded icons (PNG, SVG, ICO) and screenshots
├── pkg/vpngate/         # Reusable VPN Gate CSV API client
├── internal/
│   ├── config/          # Thread-safe atomic user configuration
│   ├── vpn/             # Server store, filtering/sorting, OpenVPN connector, OS helpers
│   └── gui/             # Fyne v2.8 desktop UI (theme, status bar, server list, dialogs, tray)
├── packaging/           # AppImage, nFPM (deb/rpm/arch/apk), Flatpak, AUR, macOS, Homebrew, Windows
├── snap/                # Snapcraft package definition
├── FyneApp.toml         # Fyne cross-platform packaging metadata
├── Makefile             # Build, test, install, and packaging targets
└── .github/workflows/   # Automated multi-OS CI & multi-format Release pipelines
```

---

## 🤝 Contributing & Security

Contributions are welcome! Please read [CONTRIBUTING.md](./CONTRIBUTING.md) before opening a pull request, and run `make check` to verify formatting, `go vet`, and race-checked tests.

For security design details, VPN Gate logging caveats, and vulnerability reporting, see [SECURITY.md](./SECURITY.md).

## ⚠️ Disclaimer

LibreGate is an independent, community-developed open-source project and is not affiliated with the University of Tsukuba, SoftEther, or the VPN Gate project. Public VPN Gate servers are operated by volunteers worldwide — use at your own discretion.

## 📄 License

Licensed under the **GNU Lesser General Public License v3.0 (LGPL-3.0)** — see [LICENSE](./LICENSE) for details.