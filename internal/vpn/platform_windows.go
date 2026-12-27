//go:build windows

package vpn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func buildOpenVPNCmd(ctx context.Context, bin string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

// FindOpenVPN locates the OpenVPN executable on Windows.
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

	candidates := []string{
		`C:\Program Files\OpenVPN\bin\openvpn.exe`,
		`C:\Program Files (x86)\OpenVPN\bin\openvpn.exe`,
		"openvpn.exe",
		"openvpn",
	}
	for _, c := range candidates {
		if strings.Contains(c, `\`) {
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				return c, nil
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", errors.New("openvpn.exe not found; install OpenVPN from https://openvpn.net/community-downloads/ or run: winget install OpenVPNTechnologies.OpenVPN")
}

func formatPSArg(arg string) string {
	if strings.ContainsAny(arg, " \t") {
		arg = `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
	}
	return "'" + strings.ReplaceAll(arg, "'", "''") + "'"
}

func buildElevatedCmd(ctx context.Context, bin string, args []string) (*exec.Cmd, error) {
	psArgs := make([]string, 0, len(args))
	for _, a := range args {
		psArgs = append(psArgs, formatPSArg(a))
	}
	psBin := "'" + strings.ReplaceAll(bin, "'", "''") + "'"
	script := fmt.Sprintf("Start-Process -FilePath %s -ArgumentList %s -Verb RunAs -WindowStyle Hidden -Wait", psBin, strings.Join(psArgs, ","))
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd, nil
}

func isAuthCancelled(err error, stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "canceled by the user") || strings.Contains(lower, "cancelled")
}

// ipv6Available reports whether IPv6 may be in use; assume it is.
func ipv6Available() bool { return true }

// platformSecurityArgs returns the OpenVPN --script-security level and DNS arguments.
//
// Level 1 lets OpenVPN run netsh, route and ipconfig, which it needs for the Wintun and DCO
// drivers; scripts named in a profile still need level 2 and never run.
func platformSecurityArgs(dnsProtection bool, _ openVPNVersion) ([]string, string) {
	args := []string{"--script-security", "1"}
	if dnsProtection {
		args = append(args, "--block-outside-dns")
	}
	return args, ""
}
