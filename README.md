<div align="center">

<img src="./assets/icon.png" width="96" alt="LibreGate logo" />

# LibreGate : VPNGate  for Linux & macOS

**A fast, free & open-source desktop client for [VPN Gate](https://www.vpngate.net/)**<br/>
Thousands of free volunteer VPN relays, one click away, just one single portable file.

[![CI](https://github.com/zrebar/LibreGate/actions/workflows/ci.yml/badge.svg)](https://github.com/zrebar/LibreGate/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zrebar/LibreGate?color=3B82F6)](https://github.com/zrebar/LibreGate/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: LGPL v3](https://img.shields.io/badge/license-LGPL--3.0-10B981.svg)](./LICENSE)
[![Platforms](https://img.shields.io/badge/Platforms-Linux%20%7C%20macOS%20%7C%20Windows%20%7C%20BSD-slate.svg)](#-Install)

**Linux · macOS · Windows · BSD**

---

<img src="./assets/LibreGate-VPN-Linux.png" alt="LibreGate screenshot" width="860" />

</div>

---

## ✨ Why LibreGate?
I needed a reliable, portable, safe, no dependncy, no JS and no Python, GUI client for VPN Gate, so I made one. LibreGate is written in Go and uses OpenVPN under the hood. It works on Linux, macOS, Windows and BSD.
- **One-click connect.** Quick Connect picks the best relay and falls back to the next one if it fails.
- **See what's happening.** Live status, session timer, up/down throughput, verified public IP and OpenVPN logs.
- **Real latency.** Ping relays from *your* machine, then filter by country, protocol or favorites.
- **Safe by default.** Untrusted `.ovpn` profiles are sanitized, the server list is fetched over HTTPS only, and DNS leak protection is on.
- **Works under censorship.** Custom API mirrors, HTTP/SOCKS5 proxy, and `.ovpn` import.
- **Small and native.** A single portable Go binary with no Electron or Python. Includes a tray icon and a full CLI.

--- 

## ⚡ Install

You don't need to install anything to run LibreGate, but you do need OpenVPN installed on your system. If you don't have it, see the table below for instructions. All you need to do is download the the latest build for your OS, open it, and click **Quick Connect**. LibreGate will fetch the relay list and connect you to the best one. (if you want to install it system-wide, see the table below for package commands). 

**TLDR Linux:** Just download the latest tarball (e.g., libregate-v1.0.2-linux-amd64.tar.gz) or AppImage, extract it if needed, make it executable, and run it, that's all, you don't need to read the rest of this README if you don't want to.

1. Download a build for your OS from **[Releases](https://github.com/zrebar/LibreGate/releases/latest)**.
2. Open LibreGate, click **Quick Connect**, and approve the admin prompt. That's all.
<details>
<summary><b>See installation guide for all platforms:</b></summary>

| Platform | Package | OpenVPN |
| :-- | :-- | :-- |
| Debian / Ubuntu | `sudo apt install ./libregate-*.deb` | included |
| Fedora / RHEL / openSUSE | `sudo dnf install ./libregate-*.rpm` | included |
| Arch / Manjaro | `sudo pacman -U ./libregate-*.pkg.tar.zst` ([PKGBUILD](./packaging/arch/PKGBUILD)) | included |
| Alpine | `sudo apk add --allow-untrusted ./libregate-*.apk` | included |
| Snap | `sudo snap install --classic --dangerous ./LibreGate-*.snap` | included |
| AppImage / Flatpak / `.tar.gz` | `chmod +x LibreGate-*.AppImage && ./LibreGate-*.AppImage` | install `openvpn` |
| macOS (Universal) | Open the `.dmg` and drag to Applications | `brew install openvpn` |
| Windows (x64) | Run `-setup.exe`, or unzip the portable `.zip` | `winget install OpenVPNTechnologies.OpenVPN` |

</details>

> [!TIP]
> **macOS:** if the app is blocked as coming from an "unidentified developer", run `xattr -cr /Applications/LibreGate.app`.<br/>
> **Linux:** run `make install-polkit` to switch relays without typing your password each time.
---
## 🖥️ Command line
You can use LibreGate from the terminal as well. The CLI is fully featured and has the same functionality as the GUI, including relay selection, ping, favorites, and failover. It also works in headless mode on servers.
Run LibreGate with no arguments to open the app, or pass a command to use it from the terminal:

```sh
libregate list jp --ping --sort ping    # best Japanese relays by real latency
libregate countries                     # which countries have relays right now
libregate connect japan                 # connect to the best relay in Japan, with failover
libregate connect 219.100.37.84         # connect to a specific server
libregate ip                            # show your public IP and location
libregate doctor                        # check OpenVPN, config and cache
```

Run `libregate help <command>` to see all flags. `list --json` is useful for scripts, and `connect --verbose` streams the OpenVPN logs.

---

## 🛠️ Configuration

Everything can be changed in **Settings** (the gear icon). Settings are stored at:

| Linux | macOS | Windows |
| :-- | :-- | :-- |
| `~/.config/libregate/config.json` | `~/Library/Application Support/libregate/config.json` | `%AppData%\libregate\config.json` |

<details>
<summary><b>Troubleshooting</b></summary>

- **OpenVPN not found.** Install it (see the table above), then click **Test OpenVPN** in Settings or run `libregate doctor`.
- **No password prompt (i3, Sway, Hyprland).** Start a polkit agent such as `polkit-gnome` or `hyprpolkitagent`. Otherwise LibreGate falls back to `sudo` in a terminal.
- **Flatpak can't find OpenVPN.** Install `openvpn` and `pkexec` on the host system.
- **Fails on OpenVPN 2.6+.** Keep **legacy cipher compatibility** enabled in Settings, because many relays still use `AES-128-CBC`.
- **`AUTH_FAILED` or timeout.** Relays are volunteer-run and can go offline or fill up. Click **Refresh** and try another one.

</details>

<details>
<summary><b>Build from source</b></summary>

You need Go 1.24+, OpenVPN, and OpenGL/X11 headers. For example, on Debian: `sudo apt install libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev`.





**Prerequisites:** Go **1.24+**, OpenVPN, and platform graphics headers:
- **Debian / Ubuntu:** `sudo apt install -y openvpn libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev`
- **Fedora:** `sudo dnf install -y openvpn mesa-libGL-devel libX11-devel libXcursor-devel libXrandr-devel libXinerama-devel libXi-devel libXxf86vm-devel libxkbcommon-devel wayland-devel`
- **Arch Linux:** `sudo pacman -S openvpn go base-devel libxcursor libxrandr libxinerama libxi libxkbcommon mesa`
- **macOS:** `xcode-select --install && brew install go openvpn`

```sh
git clone https://github.com/zrebar/LibreGate.git && cd LibreGate
make build && ./dist/libregate   # FreeBSD/OpenBSD too (uses pkexec or doas)
make install-linux               # add LibreGate to your desktop launcher
make check                       # fmt + vet + race tests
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






For packaging (AppImage, deb/rpm, Flatpak, dmg, store publishing), see [`packaging/README.md`](./packaging/README.md).

</details>

---

## Contributing

Pull requests are welcome. Please read [CONTRIBUTING.md](./CONTRIBUTING.md) and run `make check` before you open one. Report security issues as described in [SECURITY.md](./SECURITY.md).

---

<sub>LibreGate is an independent project and is not affiliated with VPN Gate, the University of Tsukuba or SoftEther. Relays are run by volunteers, so use them at your own discretion. Licensed under [LGPL-3.0](./LICENSE).</sub>
