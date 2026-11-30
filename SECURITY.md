# Security Policy

## Supported Versions

Security fixes are applied to the latest release on the default branch.

## Security Design Notes

- LibreGate communicates with the local OpenVPN process over a localhost-only (`127.0.0.1`) ephemeral TCP port protected by a freshly generated random per-session password stored with `0600` file permissions and removed immediately after handshake.
- Temporary `.ovpn` profiles and runtime credentials are stored in the user's private cache directory (`0700`) and cleaned up on disconnect.
- Privilege elevation uses native OS mechanisms (`pkexec` on Linux, macOS Administrator prompt via `osascript` on macOS) rather than storing or caching user passwords.
- VPN Gate relays are operated by public community volunteers; do not assume zero-logging guarantees from volunteer nodes.

## Reporting a Vulnerability

If you discover a security vulnerability in LibreGate, please report it responsibly by opening a private security advisory on GitHub rather than filing a public issue.
