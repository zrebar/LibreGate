//go:build !linux && !darwin && !windows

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

// FindOpenVPN locates the OpenVPN executable on BSD and other Unix platforms.
func FindOpenVPN(customPath string) (string, error) {
	if customPath != "" {
		if p, err := exec.LookPath(customPath); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("configured OpenVPN binary not found: %s", customPath)
	}

	candidates := []string{"openvpn", "/usr/local/sbin/openvpn", "/usr/sbin/openvpn"}
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", errors.New("openvpn not found in PATH")
}

func buildElevatedCmd(ctx context.Context, bin string, args []string) (*exec.Cmd, error) {
	if os.Geteuid() == 0 {
		return exec.CommandContext(ctx, bin, args...), nil
	}
	if pkexec, err := exec.LookPath("pkexec"); err == nil {
		return exec.CommandContext(ctx, pkexec, append([]string{bin}, args...)...), nil
	}
	if doas, err := exec.LookPath("doas"); err == nil {
		return exec.CommandContext(ctx, doas, append([]string{bin}, args...)...), nil
	}
	if xterm, err := exec.LookPath("xterm"); err == nil {
		quoted := make([]string, 0, len(args)+2)
		quoted = append(quoted, "sudo", shellQuote(bin))
		for _, a := range args {
			quoted = append(quoted, shellQuote(a))
		}
		return exec.CommandContext(ctx, xterm, "-e", "sh", "-c", strings.Join(quoted, " ")), nil
	}
	return nil, errors.New("no privilege escalation tool found (tried pkexec, doas, xterm+sudo)")
}

func isAuthCancelled(err error, stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "cancel") || strings.Contains(lower, "denied")
}

// ipv6Available reports whether IPv6 may be in use; assume it is.
func ipv6Available() bool { return true }

// platformSecurityArgs returns the OpenVPN --script-security level and DNS arguments, plus a
// warning when DNS leak protection was requested but cannot work.
//
// BSD needs level 1: OpenVPN runs ifconfig and route to configure the tunnel.
func platformSecurityArgs(dnsProtection bool, v openVPNVersion) ([]string, string) {
	args := []string{"--script-security", "1"}
	if dnsProtection && !v.dnsUpdown {
		return args, "DNS is not protected: DNS leak protection needs OpenVPN 2.7 or newer"
	}
	return args, ""
}
