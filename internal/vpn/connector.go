package vpn

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

type Connector struct {
	vpnCommand string
	cmd        *exec.Cmd
}

func NewConnector(vpnCommand string) *Connector {
	return &Connector{vpnCommand: vpnCommand}
}

func (c *Connector) Connect(server VPNServer) error {
	configData, err := base64.StdEncoding.DecodeString(server.OpenVPN)
	if err != nil {
		return fmt.Errorf("failed to decode OpenVPN config: %v", err)
	}

	filePath := filepath.Join(".", "openvpn-config.ovpn")
	if err := os.WriteFile(filePath, configData, 0644); err != nil {
		return fmt.Errorf("failed to write OpenVPN config: %v", err)
	}

	// Determine the command based on the operating system
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		// macOS command to open a new Terminal window and run OpenVPN
		cmd = exec.Command(
			"osascript",
			"-e",
			fmt.Sprintf(
				`tell application "Terminal" to do script "sudo %s --config %s"`,
				c.vpnCommand,
				filePath,
			),
		)

	case "linux":
		// Linux: try several terminal emulators, including Fedora's GNOME Console (kgx)
		// The first one found in $PATH will be used.
		type termCandidate struct {
			name string
			args []string
		}

		shellCmd := fmt.Sprintf("sudo %s --config %q; exec bash", c.vpnCommand, filePath)

		candidates := []termCandidate{
			// Fedora / GNOME (classic)
			{"gnome-terminal", []string{"--", "bash", "-c", shellCmd}},
			// Fedora / GNOME Console (kgx)
			{"kgx", []string{"--", "bash", "-c", shellCmd}},
			// KDE
			{"konsole", []string{"-e", "bash", "-c", shellCmd}},
			// Fallbacks
			{"xterm", []string{"-e", "bash", "-c", shellCmd}},
			{"xfce4-terminal", []string{"--command", fmt.Sprintf("bash -c %q", shellCmd)}},
		}

		var found bool
		for _, t := range candidates {
			if _, err := exec.LookPath(t.name); err == nil {
				cmd = exec.Command(t.name, t.args...)
				found = true
				break
			}
		}

		if !found {
			return errors.New(
				"no supported terminal emulator found (tried gnome-terminal, kgx, konsole, xterm, xfce4-terminal)",
			)
		}

	case "windows":
		// Windows command to open a new Command Prompt window and run OpenVPN
		// (Note: sudo is not normally used on Windows; adjust if needed)
		cmd = exec.Command(
			"cmd",
			"/C",
			fmt.Sprintf(
				`start cmd /K "sudo %s --config %s"`,
				c.vpnCommand,
				filePath,
			),
		)

	case "freebsd", "openbsd":
		// FreeBSD and OpenBSD command to open a new terminal window and run OpenVPN
		cmd = exec.Command(
			"xterm",
			"-e",
			fmt.Sprintf("sudo %s --config %s", c.vpnCommand, filePath),
		)

	default:
		return fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	fmt.Println(cmd.String())
	return cmd.Start()
}

func (c *Connector) Disconnect() error {
	if c.cmd == nil || c.cmd.Process == nil {
		return nil
	}

	err := c.cmd.Process.Signal(os.Interrupt)
	if err != nil {
		return fmt.Errorf("failed to send interrupt signal: %v", err)
	}

	err = c.cmd.Wait()
	if err != nil {
		return fmt.Errorf("failed to wait for process to exit: %v", err)
	}

	c.cmd = nil
	return nil
}
