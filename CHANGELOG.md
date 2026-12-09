# Changelog
 
All notable changes to LibreGate are documented in this file.

## [0.5.0] - 2026-12-29

### Added
- **Always-visible Hero Connection Status Bar** with live state badge (Disconnected, Connecting, Connected, Reconnecting, Error), server details, tunnel/public IP verification, live session timer, real-time download/upload throughput, and 1-click **Quick Connect** / **Disconnect**.
- **Search, Filter & Multi-Attribute Sorting**: instant live search (country, code, hostname, IP, operator), Country dropdown with server counts, Protocol filter (TCP/UDP), Favorites toggle, and sorting by Score, Speed, Ping, Country, Sessions, or Uptime (ascending/descending + clickable column headers).
- **Direct OpenVPN Management Integration**: connects via authenticated localhost `--management-client` for real-time connection state, live traffic telemetry, in-app **OpenVPN Connection Logs** viewer, and clean 1-click disconnect without requiring root privileges a second time.
- **System Tray Support**: quick status overview and 1-click connect/disconnect from the OS tray/menu bar.
- **Settings & Diagnostics Dialog**: OpenVPN binary auto-detection & version check, System/Dark/Light theme switcher, auto-refresh toggle, legacy cipher compatibility toggle, and custom OpenVPN flags.
- **Server Details & Export**: inspect operator, uptime, active sessions, and log policy; copy server IP or export `.ovpn` profiles directly.
- **Cross-Platform Native Elevation**: `pkexec` (with terminal fallback) on Linux; native macOS Administrator dialog (`osascript`) with automatic Apple Silicon & Intel Homebrew OpenVPN discovery; Windows & BSD build support.
- **Git & GitHub Infrastructure**: CI & Release workflows, `.gitignore`, `Makefile`, issue/PR templates, `CONTRIBUTING.md`, `SECURITY.md`, and unit tests with race detection.

### Fixed
- Fixed VPN Gate speed display bug (converted bits/sec accurately to Mbps/Gbps instead of displaying raw bps as Mbps).
- Fixed CSV parser bug that treated the `#HostName` header row as a server entry.
- Fixed broken Disconnect functionality and ensured active tunnels disconnect cleanly when closing the app.
- Fixed modern OpenVPN 2.5+/2.6+/2.7+ cipher compatibility (`AES-128-CBC`) with VPN Gate servers.
- Stopped writing runtime files (`vpnlist.json`, `openvpn-config.ovpn`) into the working directory; moved cleanly to OS cache/config directories.
- Upgraded Fyne to `v2.8.3` with thread-safe `fyne.Do` UI updates and embedded app icon.
