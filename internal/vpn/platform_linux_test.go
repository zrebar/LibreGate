//go:build linux

package vpn

import (
	"context"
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
