//go:build linux

package vpn

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFlatpakCommandWrapping(t *testing.T) {
	t.Setenv("FLATPAK_ID", "io.github.zrebar.libregate")

	if !isFlatpak() {
		t.Fatal("expected isFlatpak() to return true when FLATPAK_ID is set")
	}

	cmd := buildOpenVPNCmd(context.Background(), "/usr/sbin/openvpn", "--version")
	if filepath.Base(cmd.Path) != "flatpak-spawn" {
		t.Fatalf("expected flatpak-spawn wrapper, got %q", cmd.Path)
	}
	want := []string{"flatpak-spawn", "--host", "/usr/sbin/openvpn", "--version"}
	if len(cmd.Args) != len(want) {
		t.Fatalf("unexpected args %v, want %v", cmd.Args, want)
	}
	for i := range want {
		if cmd.Args[i] != want[i] {
			t.Fatalf("arg[%d] = %q, want %q", i, cmd.Args[i], want[i])
		}
	}

	elev, err := buildElevatedCmd(context.Background(), "/usr/sbin/openvpn", []string{"--config", "/tmp/a.ovpn"})
	if err != nil {
		t.Fatalf("buildElevatedCmd failed in Flatpak mode: %v", err)
	}
	wantElev := []string{"flatpak-spawn", "--host", "pkexec", "/usr/sbin/openvpn", "--config", "/tmp/a.ovpn"}
	if len(elev.Args) != len(wantElev) {
		t.Fatalf("unexpected elevated args %v, want %v", elev.Args, wantElev)
	}
	for i := range wantElev {
		if elev.Args[i] != wantElev[i] {
			t.Fatalf("elev.Args[%d] = %q, want %q", i, elev.Args[i], wantElev[i])
		}
	}
}

func TestLinuxDNSUsesBuiltInHelperOnOpenVPN27(t *testing.T) {
	t.Setenv("FLATPAK_ID", "")
	args, warning := platformSecurityArgs(true, openVPNVersion{major: 2, minor: 7, dnsUpdown: true})
	if warning != "" || len(args) != 2 || args[1] != "1" {
		t.Fatalf("OpenVPN 2.7 should use its own DNS helper at level 1 with no --up script, got %v %q", args, warning)
	}
	if args, warning := platformSecurityArgs(false, openVPNVersion{major: 2, minor: 6}); warning != "" || args[1] != "1" {
		t.Fatalf("DNS protection off: got %v %q", args, warning)
	}
}

func TestRootOwnedExecutable(t *testing.T) {
	if rootOwnedExecutable("/nonexistent") {
		t.Fatal("missing file accepted")
	}
	p := filepath.Join(t.TempDir(), "script")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 && rootOwnedExecutable(p) {
		t.Fatal("script owned by a normal user accepted")
	}
}
