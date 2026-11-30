//go:build linux

package vpn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// FindOpenVPN locates the OpenVPN executable on Linux.
func FindOpenVPN(customPath string) (string, error) {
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
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", errors.New("openvpn not found; install it with your package manager (e.g. sudo apt install openvpn or sudo dnf install openvpn)")
}

func buildElevatedCmd(ctx context.Context, bin string, args []string) (*exec.Cmd, error) {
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
