package vpn

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zrebar/LibreGate/pkg/vpngate"
)

// ServerCache represents the on-disk cached list of VPN servers.
type ServerCache struct {
	FetchedAt time.Time `json:"fetched_at"`
	Servers   []Server  `json:"servers"`
}

// Store fetches, parses, and caches VPN Gate server lists.
type Store struct {
	client    *vpngate.Client
	cachePath string
}

// NewStore creates a Store backed by the OS user cache directory.
func NewStore(client *vpngate.Client) *Store {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	return &Store{
		client:    client,
		cachePath: filepath.Join(cacheDir, "libregate", "servers.json"),
	}
}

// NewStoreWithPath creates a Store using a custom cache file path (useful for tests).
func NewStoreWithPath(client *vpngate.Client, cachePath string) *Store {
	return &Store{
		client:    client,
		cachePath: cachePath,
	}
}

// Fetch retrieves fresh servers from VPN Gate, enriches them with OpenVPN metadata, and updates the cache.
func (s *Store) Fetch(ctx context.Context) (ServerCache, error) {
	raw, err := s.client.GetServers(ctx)
	if err != nil {
		return ServerCache{}, err
	}

	servers := make([]Server, 0, len(raw))
	for _, r := range raw {
		proto, port := extractOpenVPNMeta(r.OpenVPNConfigDataBase64)
		servers = append(servers, Server{
			IP:            r.IP,
			Hostname:      r.HostName,
			Country:       r.CountryLong,
			CountryCode:   r.CountryShort,
			SpeedBps:      r.Speed,
			PingMs:        r.Ping,
			Score:         r.Score,
			Sessions:      r.NumVPNSessions,
			UptimeMs:      r.Uptime,
			TotalUsers:    r.TotalUsers,
			TotalTraffic:  r.TotalTraffic,
			LogType:       r.LogType,
			Operator:      r.Operator,
			Message:       r.Message,
			Protocol:      proto,
			Port:          port,
			OpenVPNBase64: r.OpenVPNConfigDataBase64,
		})
	}

	cache := ServerCache{
		FetchedAt: time.Now(),
		Servers:   servers,
	}
	_ = s.SaveCache(cache)
	return cache, nil
}

// SaveCache persists the server cache atomically.
func (s *Store) SaveCache(cache ServerCache) error {
	if err := os.MkdirAll(filepath.Dir(s.cachePath), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(cache)
	if err != nil {
		return err
	}
	tmp := s.cachePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.cachePath)
}

// LoadCache loads previously cached servers, returning an empty cache if none exists.
func (s *Store) LoadCache() (ServerCache, error) {
	data, err := os.ReadFile(s.cachePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ServerCache{}, nil
		}
		return ServerCache{}, err
	}

	var cache ServerCache
	if err := json.Unmarshal(data, &cache); err != nil {
		return ServerCache{}, err
	}
	return cache, nil
}

// DecodeConfig decodes a server's base64-encoded OpenVPN profile.
func DecodeConfig(server Server) ([]byte, error) {
	raw := strings.TrimSpace(server.OpenVPNBase64)
	if raw == "" {
		return nil, errors.New("server has no OpenVPN configuration")
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("failed to decode OpenVPN config: %w", err)
	}
	return decoded, nil
}

// ExportConfig writes a server's decoded OpenVPN profile to destPath.
func ExportConfig(server Server, destPath string) error {
	data, err := DecodeConfig(server)
	if err != nil {
		return err
	}
	return os.WriteFile(destPath, data, 0o600)
}

// extractOpenVPNMeta extracts proto (TCP/UDP) and port from a base64 OpenVPN config.
func extractOpenVPNMeta(b64 string) (proto string, port int) {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", 0
	}

	scanner := bufio.NewScanner(bytes.NewReader(decoded))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "proto":
			p := strings.ToUpper(fields[1])
			if strings.HasPrefix(p, "TCP") {
				proto = "TCP"
			} else if strings.HasPrefix(p, "UDP") {
				proto = "UDP"
			}
		case "remote":
			if len(fields) >= 3 {
				if p, err := strconv.Atoi(fields[2]); err == nil {
					port = p
				}
			}
		}
		if proto != "" && port > 0 {
			break
		}
	}
	return proto, port
}
