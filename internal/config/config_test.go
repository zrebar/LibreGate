package config

import (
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
}
