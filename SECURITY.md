# Security Policy

## Supported Versions

Security fixes are applied to the latest release on the default branch.

## Security Design Notes

- Untrusted `.ovpn` profiles from volunteer relays are sanitized before execution to strip dangerous directives (`script-security`, `up`, `down`, `route-up`, `plugin`, `setenv`, `management`, `log`, `config`, etc.) while preserving inline certificate/key blocks.
- OpenVPN is invoked with `--script-security 0` by default (or verified system-owned DNS scripts on Linux / `--block-outside-dns` on Windows when DNS leak protection is enabled).
- The VPN Gate API client uses HTTPS exclusively by default; plain HTTP fallback is disabled unless explicitly enabled by the user.
- LibreGate communicates with the local OpenVPN process over a localhost-only (`127.0.0.1`) ephemeral TCP port protected by a freshly generated random per-session password stored with `0600` file permissions and removed immediately after handshake.
- Temporary `.ovpn` profiles and runtime credentials are stored in the user's private cache directory (`0700`) and cleaned up on disconnect.
- Privilege elevation uses native OS mechanisms (`pkexec` on Linux, macOS Administrator prompt via `osascript` on macOS) rather than storing or caching user passwords.
- VPN Gate relays are operated by public community volunteers; do not assume zero-logging guarantees from volunteer nodes.
- Many VPN Gate relays are located in countries with restrictive internet policies; use caution when connecting to relays in your own country or other high-risk jurisdictions.
- Most VPNGate servers have at least 2 weeks log retention; do not assume that your traffic is private or anonymous when using VPN Gate relays. In addition to that SoftEther also logs connection metadata for more than 2 weeks, including your public IP address, the relay you connected to, and the duration of your session.

## Reporting a Vulnerability

If you discover a security vulnerability in LibreGate, please report it responsibly by opening a private security advisory on GitHub rather than filing a public issue.
