//go:build linux

package vpn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func isFlatpak() bool {
	if os.Getenv("FLATPAK_ID") != "" {
		return true
	}
	_, err := os.Stat("/.flatpak-info")
	return err == nil
}

func buildOpenVPNCmd(ctx context.Context, bin string, args ...string) *exec.Cmd {
	if isFlatpak() {
		hostArgs := append([]string{"--host", bin}, args...)
		return exec.CommandContext(ctx, "flatpak-spawn", hostArgs...)
	}
	return exec.CommandContext(ctx, bin, args...)
}

// FindOpenVPN locates the OpenVPN executable on Linux (including Flatpak host, Snap, and AppImage).
func FindOpenVPN(customPath string) (string, error) {
	if isFlatpak() {
		return findOpenVPNOnHost(customPath)
	}

	if customPath != "" {
		if p, err := exec.LookPath(customPath); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("configured OpenVPN binary not found: %s", customPath)
	}

	candidates := []string{
		"openvpn",
		"/usr/sbin/openvpn",
		"/usr/bin/openvpn",
		"/sbin/openvpn",
	}
	for _, envDir := range []string{os.Getenv("SNAP"), os.Getenv("APPDIR")} {
		if envDir != "" {
			candidates = append(candidates,
				filepath.Join(envDir, "usr", "sbin", "openvpn"),
				filepath.Join(envDir, "usr", "bin", "openvpn"),
			)
		}
	}
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", errors.New("openvpn not found; install it with your package manager (e.g. sudo apt install openvpn or sudo dnf install openvpn)")
}

func findOpenVPNOnHost(customPath string) (string, error) {
	if customPath != "" {
		out, err := exec.Command("flatpak-spawn", "--host", "sh", "-c",
			fmt.Sprintf("command -v %s || ([ -x %s ] && printf '%%s' %s)",
				shellQuote(customPath), shellQuote(customPath), shellQuote(customPath))).Output()
		if err == nil {
			if p := strings.TrimSpace(string(out)); p != "" {
				return p, nil
			}
		}
		return "", fmt.Errorf("configured OpenVPN binary not found on host: %s", customPath)
	}

	probe := `for p in openvpn /usr/sbin/openvpn /usr/bin/openvpn /sbin/openvpn; do
		if res=$(command -v "$p" 2>/dev/null); then printf '%s' "$res"; exit 0; fi
		if [ -x "$p" ]; then printf '%s' "$p"; exit 0; fi
	done
	exit 1`
	out, err := exec.Command("flatpak-spawn", "--host", "sh", "-c", probe).Output()
	if err == nil {
		if p := strings.TrimSpace(string(out)); p != "" {
			return p, nil
		}
	}
	return "", errors.New("openvpn not found on host; install it with your distribution package manager (e.g. sudo apt install openvpn or sudo dnf install openvpn)")
}

func buildElevatedCmd(ctx context.Context, bin string, args []string) (*exec.Cmd, error) {
	if isFlatpak() {
		hostArgs := append([]string{"--host", "pkexec", bin}, args...)
		return exec.CommandContext(ctx, "flatpak-spawn", hostArgs...), nil
	}

	if os.Geteuid() == 0 {
		return exec.CommandContext(ctx, bin, args...), nil
	}

	if pkexec, err := exec.LookPath("pkexec"); err == nil {
		fullArgs := append([]string{bin}, args...)
		return exec.CommandContext(ctx, pkexec, fullArgs...), nil
	}

	// Fallback: launch sudo in an available terminal emulator if PolicyKit is unavailable.
	quoted := make([]string, 0, len(args)+2)
	quoted = append(quoted, "sudo", shellQuote(bin))
	for _, a := range args {
		quoted = append(quoted, shellQuote(a))
	}
	shellCmd := strings.Join(quoted, " ")

	type termSpec struct {
		bin  string
		args []string
	}
	terms := []termSpec{
		{"gnome-terminal", []string{"--wait", "--", "sh", "-c", shellCmd}},
		{"kgx", []string{"--", "sh", "-c", shellCmd}},
		{"konsole", []string{"-e", "sh", "-c", shellCmd}},
		{"xfce4-terminal", []string{"--command", "sh -c " + shellQuote(shellCmd)}},
		{"alacritty", []string{"-e", "sh", "-c", shellCmd}},
		{"kitty", []string{"sh", "-c", shellCmd}},
		{"xterm", []string{"-e", "sh", "-c", shellCmd}},
	}
	for _, t := range terms {
		if p, err := exec.LookPath(t.bin); err == nil {
			return exec.CommandContext(ctx, p, t.args...), nil
		}
	}

	return nil, errors.New("unable to elevate privileges: neither pkexec nor a supported terminal emulator was found")
}

func isAuthCancelled(err error, stderr string) bool {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 126 {
		return true
	}
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "dismissed") || strings.Contains(lower, "not authorized")
}

// platformDNSArgs returns OpenVPN arguments that prevent DNS leaks on Linux when a
// trusted system DNS update script is installed.
func platformDNSArgs(enabled bool) []string {
	if !enabled || isFlatpak() {
		return []string{"--script-security", "0"}
	}
	candidates := []string{
		"/etc/openvpn/update-systemd-resolved",
		"/etc/openvpn/scripts/update-systemd-resolved",
		"/usr/libexec/openvpn/update-systemd-resolved",
		"/etc/openvpn/update-resolv-conf",
	}
	for _, script := range candidates {
		info, err := os.Stat(script)
		if err != nil || info.IsDir() {
			continue
		}
		// Require executable and not world-writable.
		mode := info.Mode().Perm()
		if mode&0o111 != 0 && mode&0o002 == 0 {
			return []string{
				"--script-security", "2",
				"--up", script,
				"--down", script,
				"--down-pre",
			}
		}
	}
	return []string{"--script-security", "0"}
}
