# Changelog
 
All notable changes to LibreGate are documented in this file.

## [Unreleased]

### Added
- **Block IPv6 while connected** (Settings → Connection & Security, on by default). VPN Gate relays are IPv4-only, so on dual-stack networks IPv6 traffic used to bypass the tunnel. LibreGate now routes IPv6 into the tunnel and rejects it there (skipped automatically when IPv6 is disabled on Linux).
- A desktop notification and a "Connection lost" status when an established tunnel ends on its own.
- IP Check now tests IPv6 too, and reports a leak if an IPv6 address is reachable outside the tunnel.

### Security
- Removed the optional Linux Polkit rule (`make install-polkit`). It allowed OpenVPN to run as root with any arguments and no password, so any program running as the user could gain root. If you installed it, remove it with `make uninstall-polkit` or `sudo rm /etc/polkit-1/rules.d/90-libregate-openvpn.rules`.
- Replaced the `.ovpn` blocklist sanitizer with an allowlist. The old filter could be bypassed (quoted directive names, extra text after `</ca>`), and it let profiles read local files as root through `auth-user-pass FILE` or a proxy auth file. Profiles are now parsed exactly as OpenVPN parses them, only known-safe client directives are kept, certificates and keys must be inline, and malformed profiles are refused.

### Fixed
- DNS leak protection did nothing in most setups: LibreGate ran OpenVPN with `--script-security 0`, which also blocks OpenVPN's own helpers. It now uses level 1 (built-in helpers only, never profile scripts), so OpenVPN 2.7's built-in DNS handling works. On older OpenVPN, a system DNS script is used only if it is root-owned and its dependencies are installed. When DNS can't be protected, the status bar, CLI and `libregate doctor` say so.
- The same `--script-security 0` stopped OpenVPN from running `ifconfig`/`route` on macOS and BSD and `netsh` with the Windows DCO driver, which should prevent tunnels from coming up there.
- The OpenVPN version is read once per run instead of on every connection.
- IP Check showed "✓ Traffic is routed through the VPN tunnel" whenever the relay was in the same country as the reported location, even if traffic was not tunneled. It now confirms only when your public IP is the relay's, and flags a leak when it is still your normal IP.
- The public-IP lookup could return an IPv6 address on dual-stack networks; it now always asks for IPv4.
- Connecting to a server while Quick Connect was still trying another one immediately disconnected the new connection.
- Pressing Cancel during Quick Connect showed a "context canceled" error.
- Test Ping now probes each relay's OpenVPN service over the relay's own protocol and port. UDP relays used to be tested over TCP, which usually failed, and any open TCP port counted as a reply. A relay now counts as reachable only if it answers the first packet of an OpenVPN handshake. Relays that don't answer show "no reply" instead of silently keeping VPN Gate's figure.
- Ping figures measured from your machine are now shown in bold, and VPN Gate's own figures (not measured from your machine) are muted. The details footer says which is which. Sorting by ping keeps the two apart, and the list re-sorts when Test Ping finishes. `libregate list --ping` uses the same probe; its JSON output has `local_ping_ms: -1` for relays that didn't answer.
- While connected, every per-second traffic update rewrote `config.json`, redrew the whole server list and re-sent the tray icon (1 MiB of pixels over D-Bus on Linux). The recent-server list is now saved once per connection, and the list and tray update only when what they show changes. Tray icons are made from the 64 px icon.
- The server cache is now stored compressed (`servers.json.gz`, about 22 KB instead of 1.3 MB). An existing `servers.json` is still read and is removed the next time the list is refreshed.
- Layout: the search box no longer collapses to a sliver on narrower windows, the protocol filter reads "All protocols", the server details footer uses two lines so operator, uptime and log policy are no longer cut off, and the row Connect buttons are no longer covered by the scrollbar.
- Light theme: speed, ping, "no reply", throughput, log-level and gray text used colors as faint as 1.6:1 against their background. They now use darker shades that read at 4.5:1 or better on every surface, including hovered and selected rows. In the dark theme, red text is slightly lighter for the same reason; a test now checks these ratios.
- Quick Connect no longer silently ignores filters that match nothing (connecting you to the best server in any country); it asks first.
- Deleting an imported profile now asks for confirmation, and the details footer no longer keeps showing the deleted profile.
- Linux: the dock showed a generic icon and a garbled name ("LibreGate â██ Open-Source VPN Client") on X11 and XWayland, because the window could not be matched to its launcher. The window title is now just "LibreGate".
- Linux release builds are made on Ubuntu 22.04 (glibc 2.35), so the AppImage and packages run on older distributions.

## [1.0.6] - 2026-12-09

### Changed
- Desktop entry and AppStream metadata fixes for AppImage catalogs.

## [1.0.5] - 2026-12-09

### Changed
- Documentation updates.

## [1.0.4] - 2026-12-09

### Fixed
- AppImage and Flatpak build fixes.

## [1.0.3] - 2026-12-09

### Changed
- Improved command-line interface and rewritten documentation.

## [1.0.2] - 2026-12-06

### Changed
- Documentation and screenshot updates.

## [1.0.1] - 2026-12-06

### Added
- Automatic failover between relays, latency testing from your machine, a command-line mode, OpenVPN profile filtering, and a refreshed interface.

## [0.8.8] - 2026-12-03

### Fixed
- Packaging and documentation fixes.

## [0.8.4] - 2026-12-03

### Changed
- Documentation updates.

## [0.8.2] - 2026-12-03

### Fixed
- Fixed the Windows build.

## [0.8.1] - 2026-12-03

### Added
- Universal macOS builds.

## [0.8.0] - 2026-12-03

### Added
- Automated release builds: `.deb`, `.rpm`, Arch and Alpine packages, AppImage, Snap, a macOS app bundle, a Windows installer, Scoop and winget manifests, and AppStream metadata.
- More icon sizes.

## [0.6.0] - 2026-12-02

### Changed
- New application icon.

## [0.5.0] - 2026-11-30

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
