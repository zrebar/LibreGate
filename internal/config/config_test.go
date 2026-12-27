package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSaveAndFavorites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom missing file failed: %v", err)
	}
	if !cfg.LegacyCiphers || !cfg.AutoRefresh || cfg.Theme != ThemeSystem {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	if !cfg.ToggleFavorite("1.2.3.4") {
		t.Fatal("expected first toggle to return true")
	}
	if !cfg.IsFavorite("1.2.3.4") {
		t.Fatal("expected 1.2.3.4 to be favorite")
	}

	err = cfg.Update(func(c *Config) {
		c.Theme = ThemeDark
		c.VPNCommand = "/usr/bin/openvpn"
		c.SortBy = "ping"
		c.SortAsc = true
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	reloaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom existing file failed: %v", err)
	}
	if reloaded.Theme != ThemeDark || reloaded.VPNCommand != "/usr/bin/openvpn" || reloaded.SortBy != "ping" || !reloaded.SortAsc {
		t.Fatalf("reloaded config mismatch: %+v", reloaded)
	}
	if !reloaded.IsFavorite("1.2.3.4") {
		t.Fatal("expected favorite to persist after reload")
	}
	if reloaded.ToggleFavorite("1.2.3.4") {
		t.Fatal("expected second toggle to return false")
	}

	reloaded.AddRecent("10.0.0.1")
	reloaded.AddRecent("10.0.0.2")
	reloaded.AddRecent("10.0.0.1")
	snap := reloaded.Snapshot()
	if len(snap.RecentServers) != 2 || snap.RecentServers[0] != "10.0.0.1" {
		t.Fatalf("unexpected recent servers order: %v", snap.RecentServers)
	}
	if !snap.DNSLeakProtection || !snap.AutoFailover || snap.AllowHTTPFallback || snap.ConnectTimeoutSec != 25 {
		t.Fatalf("unexpected hardened defaults: %+v", snap)
	}
}

func TestBlockIPv6DefaultsOnForOldConfigs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"theme":"dark","dns_leak_protection":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Snapshot().BlockIPv6 {
		t.Fatal("configs saved before block_ipv6 existed must get IPv6 blocking turned on")
	}
}
