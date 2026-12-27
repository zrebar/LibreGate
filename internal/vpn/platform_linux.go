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
	"syscall"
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

// ipv6Available reports whether the kernel has IPv6 enabled. OpenVPN cannot start with
// --ifconfig-ipv6 when it is disabled, and there is nothing to leak in that case.
func ipv6Available() bool {
	b, err := os.ReadFile("/proc/sys/net/ipv6/conf/all/disable_ipv6")
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(b)) != "1"
}

// platformSecurityArgs returns the OpenVPN --script-security level and DNS arguments, plus a
// warning when DNS leak protection was requested but cannot work on this system.
//
// Level 1 lets OpenVPN run its own built-in helpers (ip, OpenVPN 2.7's dns-updown) but never
// scripts named in a profile. Level 2 is only used for a trusted, root-owned system DNS script.
func platformSecurityArgs(dnsProtection bool, v openVPNVersion) ([]string, string) {
	builtIn := []string{"--script-security", "1"}
	if !dnsProtection {
		return builtIn, ""
	}
	if v.dnsUpdown {
		// OpenVPN applies the DNS servers the relay pushes. An --up script would disable this.
		return builtIn, ""
	}
	if isFlatpak() {
		return builtIn, "DNS is not protected: DNS leak protection needs OpenVPN 2.7 or newer on the host"
	}
	if script := trustedDNSScript(); script != "" {
		return []string{
			"--script-security", "2",
			"--up", script,
			"--down", script,
			"--down-pre",
		}, ""
	}
	return builtIn, "DNS is not protected: install OpenVPN 2.7 or newer (or the update-systemd-resolved script)"
}

// trustedDNSScript returns a system DNS update script that is safe to run as root and whose
// dependencies are present, or "" if there is none.
func trustedDNSScript() string {
	resolved := dirExists("/run/systemd/resolve")
	resolvconf := anyExecutable("/sbin/resolvconf", "/usr/sbin/resolvconf", "/usr/bin/resolvconf")
	candidates := []struct {
		path   string
		usable bool
	}{
		{"/etc/openvpn/update-systemd-resolved", resolved},
		{"/etc/openvpn/scripts/update-systemd-resolved", resolved},
		{"/usr/libexec/openvpn/update-systemd-resolved", resolved},
		{"/usr/share/openvpn/update-systemd-resolved", resolved},
		// Debian's script silently does nothing unless resolvconf is installed.
		{"/etc/openvpn/update-resolv-conf", resolvconf},
	}
	for _, c := range candidates {
		if c.usable && rootOwnedExecutable(c.path) {
			return c.path
		}
	}
	return ""
}

// rootOwnedExecutable reports whether path is an executable regular file owned by root that
// only root can modify.
func rootOwnedExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != 0 {
		return false
	}
	mode := info.Mode().Perm()
	return mode&0o111 != 0 && mode&0o022 == 0
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func anyExecutable(paths ...string) bool {
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return true
		}
	}
	return false
}
