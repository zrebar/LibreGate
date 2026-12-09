# Contributing to LibreGate

Thank you for your interest in contributing to **LibreGate**! 

I try my best to test thoroughly on Linux, but I can't catch everything and I have limited macOS access. If you find a bug, please open an issue or submit a pull request. If you want to contribute code, please read the following guidelines.

## Development Setup

### Prerequisites
- **Go 1.24+**
- **OpenVPN** (2.5+ recommended)
- **Linux C/GL build headers** (for Fyne):
  - Debian / Ubuntu: `sudo apt install libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev`
  - Fedora: `sudo dnf install mesa-libGL-devel libX11-devel libXcursor-devel libXrandr-devel libXinerama-devel libXi-devel libXxf86vm-devel libxkbcommon-devel wayland-devel`
  - Arch: `sudo pacman -S libx11 libxcursor libxrandr libxinerama libxi mesa libxkbcommon wayland`
- **macOS**: Xcode Command Line Tools (`xcode-select --install`) and Homebrew OpenVPN (`brew install openvpn`)

## Workflow

1. Fork the repository and create a feature branch (`git checkout -b feat/your-feature`).
2. Keep changes focused, clean, and minimal.
3. Run the local quality checks before opening a PR:
   ```sh
   make check
   make build
   ```
4. Open a Pull Request describing the change and how it was verified.

## Code Guidelines

- Follow idiomatic Go style (`gofmt -s`).
- All GUI updates triggered from background goroutines **must** run through `fyne.Do(...)`.
- Never write runtime files (`.ovpn`, caches, auth files) into the working directory; always use `os.UserConfigDir()` or `os.UserCacheDir()`.
- Add unit tests for new parsing, filtering, configuration, or connection logic.
