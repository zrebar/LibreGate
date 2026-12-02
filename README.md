<div align="center">

<img src="./assets/icon.png" width="100" alt="LibreGate : VPNGate client for Linux and Mac" />

# LibreGate

**A fast, modern, free & open-source desktop VPN client for [VPN Gate](https://www.vpngate.net/).**

[![CI](https://github.com/zrebar/LibreGate/actions/workflows/ci.yml/badge.svg)](https://github.com/zrebar/LibreGate/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zrebar/LibreGate?label=release&color=3B82F6)](https://github.com/zrebar/LibreGate/releases)
[![Go Version](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Go Report Card](https://goreportcard.com/badge/github.com/zrebar/LibreGate)](https://goreportcard.com/report/github.com/zrebar/LibreGate)
[![License: LGPL v3](https://img.shields.io/badge/License-LGPL%20v3-10B981.svg)](./LICENSE)
[![Platforms](https://img.shields.io/badge/Platforms-Linux%20%7C%20macOS-slate.svg)](#installation)

[Features](#-features) • [Screenshots](#-screenshot) • [Installation](#-installation) • [Usage](#-usage) • [Configuration](#-configuration) • [Troubleshooting](#-troubleshooting)

</div>

---

## ✨ Overview

**LibreGate** is a free and open-source, lightweight, portable, privacy-focused desktop client written in Go and [Fyne](https://fyne.io/) for connecting to public OpenVPN relays provided by the **VPN Gate Academic Experiment Project**, VPNGate & SoftEther (University of Tsukuba, Japan).

Instead of launching detached terminal windows, LibreGate integrates directly with OpenVPN's authenticated local management interface — giving you **real-time connection state**, **live traffic stats**, **verified public IP**, **in-app OpenVPN logs**, and **reliable 1-click Disconnect** on both **Linux** and **macOS**.

## 📸 Screenshot

<div align="center">
  <img src="./assets/LibreGate-VPN-Linux.png" alt="LibreGate Modern Desktop Interface" width="900" />
</div>

---

## 🚀 Features

| Category | Capabilities |
| :--- | :--- |
| **Always-Visible Status** | Persistent top status card with live state badge (`Disconnected`, `Connecting`, `Connected`, `Reconnecting`, `Error`), session timer, tunnel/public IP, and live download/upload throughput. |
| **1-Click Connect & Disconnect** | **Quick Connect** automatically picks the best-ranked server. Disconnect cleanly from the top status bar, the active server row, or the OS system tray — without a second password prompt. |
| **Search, Filter & Sort** | Instant search across country, country code, hostname, IP, and operator. Filter by **Country**, **Protocol** (`TCP` / `UDP`), or **Favorites**. Sort by **Score**, **Speed**, **Ping**, **Country**, **Sessions**, or **Uptime** (asc/desc & clickable headers). |
| **Native OS Integration** | Uses native privilege elevation (`pkexec` on Linux; native Touch ID / Administrator dialog via `osascript` on macOS) and OS system tray support. |
| **Modern OpenVPN Ready** | Built-in cipher compatibility (`AES-128-CBC` negotiation) for OpenVPN 2.5, 2.6, and 2.7+, plus automatic Apple Silicon & Intel Homebrew binary detection. |
| **Power-User Tools** | Star favorite servers, view live **OpenVPN Connection Logs** inside the app, inspect server details (operator, uptime, log policy), copy IPs, export `.ovpn` profiles, and switch between **System / Dark / Light** themes. |
| **Clean & Safe Lifecycle** | Automatically disconnects active tunnels when closing the app and stores config/cache strictly in standard OS directories (never pollutes your working directory). |

---

## 📦 Installation

### 1. Install OpenVPN

LibreGate uses your system's `openvpn` binary to establish secure tunnels.

- **Ubuntu / Debian**
  ```sh
  sudo apt update && sudo apt install -y openvpn
  ```
- **Fedora / RHEL**
  ```sh
  sudo dnf install -y openvpn
  ```
- **Arch Linux**
  ```sh
  sudo pacman -S openvpn
  ```
- **macOS (Apple Silicon & Intel via Homebrew)**
  ```sh
  brew install openvpn
  ```
  > LibreGate automatically detects Homebrew paths (`/opt/homebrew/sbin/openvpn` and `/usr/local/sbin/openvpn`).

### 2. Install LibreGate

#### Option A: Download a Prebuilt Release
Download the latest binary for Linux or macOS from the [GitHub Releases](https://github.com/zrebar/LibreGate/releases) page, extract it, and run `./libregate`.

#### Option B: Build from Source

**Prerequisites:** Go **1.24+** and platform graphics headers (on Linux: `libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev` on Debian/Ubuntu, or `mesa-libGL-devel libX11-devel libXcursor-devel libXrandr-devel libXinerama-devel libXi-devel libXxf86vm-devel libxkbcommon-devel wayland-devel` on Fedora; on macOS: `xcode-select --install`).

```sh
git clone https://github.com/zrebar/LibreGate.git
cd LibreGate
make build
./dist/libregate
```

On Linux, you can also install the binary, icon, and desktop launcher into `~/.local` with:
```sh
make install-linux
```

---

## 🧭 Usage

1. Launch **LibreGate** — it loads cached servers immediately and refreshes fresh relays from VPN Gate automatically.
2. Narrow down servers using the **Search bar**, **Country** dropdown, **Protocol** (`TCP`/`UDP`), or **Favorites** filter, and click any column header (`Country`, `Speed`, `Ping`, `Score`) or the **Sort** control to rank them.
3. Click **Connect** on any server — or click **Quick Connect** in the top bar to automatically pick the highest-quality relay.
4. Approve the native OS administrator prompt once to bring up the tunnel interface.
5. Monitor live status, duration, public IP, and bandwidth in the always-visible top bar, inspect **Logs** anytime, and click **Disconnect** whenever you're done.

---

## ⚙️ Configuration

Preferences are managed from the in-app **Settings** dialog (gear icon) and stored in your standard OS configuration directory:

- **Linux:** `~/.config/libregate/config.json`
- **macOS:** `~/Library/Application Support/libregate/config.json`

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

- Leave `"vpn_command"` empty for automatic OpenVPN discovery, or set an explicit binary path.
- Server cache and ephemeral runtime files are stored privately under your OS user cache directory (`~/.cache/libregate` on Linux, `~/Library/Caches/libregate` on macOS) with `0700`/`0600` permissions.

---

## 🏗️ Project Structure

```text
LibreGate/
├── cmd/libregate/       # Application entrypoint (-version flag, wiring)
├── assets/              # Embedded app icon and screenshots
├── pkg/vpngate/         # Reusable VPN Gate CSV API client
├── internal/
│   ├── config/          # Thread-safe atomic user configuration
│   ├── vpn/             # Server store, filtering/sorting, OpenVPN management connector, OS helpers
│   └── gui/             # Modern Fyne v2.8 UI (theme, status bar, server list, dialogs, tray)
├── Makefile             # Build, test, check, and Linux desktop install targets
└── .github/workflows/   # Automated CI & multi-platform Release pipelines
```

---

## 🛠️ Troubleshooting

- **OpenVPN not found on macOS:** Install via `brew install openvpn` and click **Test OpenVPN** in LibreGate's **Settings** dialog.
- **No password prompt on minimal Linux window managers (i3, Sway, Hyprland):** Ensure a PolicyKit authentication agent (e.g. `polkit-gnome` or `lxqt-policykit`) is running, or LibreGate will fall back to an available terminal emulator with `sudo`.
- **Connection fails on OpenVPN 2.6 / 2.7:** Keep **Enable legacy cipher compatibility** enabled in **Settings** — many VPN Gate relays still negotiate `AES-128-CBC`.
- **Individual server rejects connection (`AUTH_FAILED` or timeout):** VPN Gate relays are volunteer-operated and can reach capacity or go offline; click **Refresh** and try another high-score server.

---

## 🤝 Contributing & Security

Contributions are welcome! Please read [CONTRIBUTING.md](./CONTRIBUTING.md) before opening a pull request, and run `make check` to verify formatting, `go vet`, and race-checked tests.

For security design details and vulnerability reporting, see [SECURITY.md](./SECURITY.md).

## ⚠️ Disclaimer

LibreGate is an independent, community-developed open-source project and is not affiliated with the University of Tsukuba or the VPN Gate project. Public VPN Gate servers are operated by volunteers worldwide — use at your own discretion.

## 📄 License

Licensed under the **GNU Lesser General Public License v3.0 (LGPL-3.0)** — see [LICENSE](./LICENSE) for details.