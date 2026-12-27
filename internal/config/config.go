package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

const (
	ThemeSystem = "system"
	ThemeDark   = "dark"
	ThemeLight  = "light"
)

// Settings holds persisted user preferences for LibreGate.
type Settings struct {
	VPNCommand        string   `json:"vpn_command"`
	Theme             string   `json:"theme"`
	AutoRefresh       bool     `json:"auto_refresh"`
	LegacyCiphers     bool     `json:"legacy_ciphers"`
	DNSLeakProtection bool     `json:"dns_leak_protection"`
	BlockIPv6         bool     `json:"block_ipv6"`
	AllowHTTPFallback bool     `json:"allow_http_fallback"`
	AutoFailover      bool     `json:"auto_failover"`
	ConnectTimeoutSec int      `json:"connect_timeout_sec"`
	MinimizeToTray    bool     `json:"minimize_to_tray"`
	AutoConnect       bool     `json:"auto_connect"`
	PreferredCountry  string   `json:"preferred_country,omitempty"`
	MirrorURLs        []string `json:"mirror_urls,omitempty"`
	ProxyURL          string   `json:"proxy_url,omitempty"`
	ExtraArgs         []string `json:"extra_args,omitempty"`
	Favorites         []string `json:"favorites,omitempty"`
	RecentServers     []string `json:"recent_servers,omitempty"`
	SortBy            string   `json:"sort_by,omitempty"`
	SortAsc           bool     `json:"sort_asc"`
	WindowWidth       float32  `json:"window_width,omitempty"`
	WindowHeight      float32  `json:"window_height,omitempty"`
}

// Config manages thread-safe access and atomic persistence of Settings.
type Config struct {
	mu   sync.RWMutex
	path string
	Settings
}

// Default returns a Config populated with recommended defaults.
func Default() *Config {
	return &Config{
		Settings: Settings{
			VPNCommand:        "",
			Theme:             ThemeSystem,
			AutoRefresh:       true,
			LegacyCiphers:     true,
			DNSLeakProtection: true,
			BlockIPv6:         true,
			AllowHTTPFallback: false,
			AutoFailover:      true,
			ConnectTimeoutSec: 25,
			MinimizeToTray:    false,
			AutoConnect:       false,
			SortBy:            "score",
			SortAsc:           false,
			WindowWidth:       1080,
			WindowHeight:      700,
		},
	}
}

// DefaultPath returns the OS-appropriate path to config.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "libregate", "config.json"), nil
}

// Load reads configuration from the default user config location.
func Load() (*Config, error) {
	path, err := DefaultPath()
	if err != nil {
		return Default(), err
	}
	return LoadFrom(path)
}

// LoadFrom reads configuration from a specific path, returning defaults if the file does not exist.
func LoadFrom(path string) (*Config, error) {
	cfg := Default()
	cfg.path = path

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return nil, err
	}

	if err := json.Unmarshal(data, &cfg.Settings); err != nil {
		return nil, err
	}
	cfg.normalize()
	return cfg, nil
}

func (c *Config) normalize() {
	switch c.Theme {
	case ThemeSystem, ThemeDark, ThemeLight:
	default:
		c.Theme = ThemeSystem
	}
	if c.SortBy == "" {
		c.SortBy = "score"
	}
	if c.ConnectTimeoutSec < 5 {
		c.ConnectTimeoutSec = 25
	} else if c.ConnectTimeoutSec > 120 {
		c.ConnectTimeoutSec = 120
	}
	if c.WindowWidth < 720 {
		c.WindowWidth = 1080
	}
	if c.WindowHeight < 480 {
		c.WindowHeight = 700
	}
}

// Path returns the file path where this configuration is stored.
func (c *Config) Path() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.path
}

// Save writes the configuration to disk atomically.
func (c *Config) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.path == "" {
		p, err := DefaultPath()
		if err != nil {
			return err
		}
		c.path = p
	}

	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(&c.Settings, "", "  ")
	if err != nil {
		return err
	}

	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

// IsFavorite checks whether a server key (IP or hostname) is starred.
func (c *Config) IsFavorite(key string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return slices.Contains(c.Favorites, key)
}

// ToggleFavorite adds or removes a server key from favorites and returns the new state.
func (c *Config) ToggleFavorite(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	idx := slices.Index(c.Favorites, key)
	if idx >= 0 {
		c.Favorites = slices.Delete(c.Favorites, idx, idx+1)
		return false
	}
	c.Favorites = append(c.Favorites, key)
	return true
}

// AddRecent records a server key at the front of the recent connections list (max 10).
func (c *Config) AddRecent(key string) {
	if key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if idx := slices.Index(c.RecentServers, key); idx >= 0 {
		c.RecentServers = slices.Delete(c.RecentServers, idx, idx+1)
	}
	c.RecentServers = append([]string{key}, c.RecentServers...)
	if len(c.RecentServers) > 10 {
		c.RecentServers = c.RecentServers[:10]
	}
}

// Snapshot returns a lock-free copy of the current Settings.
func (c *Config) Snapshot() Settings {
	c.mu.RLock()
	defer c.mu.RUnlock()
	cp := c.Settings
	cp.ExtraArgs = slices.Clone(c.ExtraArgs)
	cp.Favorites = slices.Clone(c.Favorites)
	cp.MirrorURLs = slices.Clone(c.MirrorURLs)
	cp.RecentServers = slices.Clone(c.RecentServers)
	return cp
}

// Update applies a mutation function under the config mutex and saves to disk.
func (c *Config) Update(fn func(*Config)) error {
	c.mu.Lock()
	fn(c)
	c.normalize()
	c.mu.Unlock()
	return c.Save()
}
