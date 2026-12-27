//go:build darwin

package vpn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func buildOpenVPNCmd(ctx context.Context, bin string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, bin, args...)
}

// FindOpenVPN locates the OpenVPN executable on macOS, including Apple Silicon and Intel Homebrew paths.
func FindOpenVPN(customPath string) (string, error) {
	if customPath != "" {
		if p, err := exec.LookPath(customPath); err == nil {
			return p, nil
		}
		if info, err := os.Stat(customPath); err == nil && !info.IsDir() {
			return customPath, nil
		}
		return "", fmt.Errorf("configured OpenVPN binary not found: %s", customPath)
	}

	// GUI apps on macOS often inherit a minimal PATH without Homebrew sbin directories.
	candidates := []string{
		"/opt/homebrew/sbin/openvpn",
		"/usr/local/sbin/openvpn",
		"/opt/homebrew/bin/openvpn",
		"/usr/local/bin/openvpn",
		"/opt/local/sbin/openvpn",
		"openvpn",
	}
	for _, c := range candidates {
		if strings.HasPrefix(c, "/") {
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				return c, nil
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", errors.New("openvpn not found; install it via Homebrew: brew install openvpn")
}

func buildElevatedCmd(ctx context.Context, bin string, args []string) (*exec.Cmd, error) {
	if os.Geteuid() == 0 {
		return exec.CommandContext(ctx, bin, args...), nil
	}

	quoted := make([]string, 0, len(args)+1)
	quoted = append(quoted, shellQuote(bin))
	for _, a := range args {
		quoted = append(quoted, shellQuote(a))
	}
	shellCmd := strings.Join(quoted, " ")

	// Escape backslashes and double quotes for AppleScript string literal.
	escaped := strings.ReplaceAll(shellCmd, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	script := fmt.Sprintf(`do shell script "%s" with administrator privileges`, escaped)

	return exec.CommandContext(ctx, "osascript", "-e", script), nil
}

func isAuthCancelled(err error, stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "user canceled") || strings.Contains(lower, "(-128)")
}

// ipv6Available reports whether IPv6 may be in use; assume it is.
func ipv6Available() bool { return true }

// platformSecurityArgs returns the OpenVPN --script-security level and DNS arguments, plus a
// warning when DNS leak protection was requested but cannot work.
//
// macOS needs level 1: OpenVPN configures the tunnel by running ifconfig and route, and treats
// a refused ifconfig as fatal. Scripts named in a profile still need level 2 and never run.
func platformSecurityArgs(dnsProtection bool, v openVPNVersion) ([]string, string) {
	args := []string{"--script-security", "1"}
	if dnsProtection && !v.dnsUpdown {
		return args, "DNS is not protected: DNS leak protection needs OpenVPN 2.7 or newer (brew upgrade openvpn)"
	}
	return args, ""
}
