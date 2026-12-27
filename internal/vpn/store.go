package vpn

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/zrebar/LibreGate/pkg/vpngate"
)

// ServerCache represents the on-disk cached list of VPN servers.
type ServerCache struct {
	FetchedAt time.Time `json:"fetched_at"`
	Servers   []Server  `json:"servers"`
}

// Store fetches, parses, and caches VPN Gate server lists and custom imported profiles.
type Store struct {
	mu         sync.RWMutex
	client     *vpngate.Client
	cachePath  string
	customPath string
}

// NewStore creates a Store backed by the OS user cache directory.
func NewStore(client *vpngate.Client) *Store {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	base := filepath.Join(cacheDir, "libregate")
	return &Store{
		client:     client,
		cachePath:  filepath.Join(base, "servers.json"),
		customPath: filepath.Join(base, "custom_servers.json"),
	}
}

// NewStoreWithPath creates a Store using a custom cache file path (useful for tests).
func NewStoreWithPath(client *vpngate.Client, cachePath string) *Store {
	return &Store{
		client:     client,
		cachePath:  cachePath,
		customPath: filepath.Join(filepath.Dir(cachePath), "custom_servers.json"),
	}
}

// SetClient replaces the underlying VPN Gate API client (e.g., when mirror or proxy settings change).
func (s *Store) SetClient(client *vpngate.Client) {
	if client == nil {
		return
	}
	s.mu.Lock()
	s.client = client
	s.mu.Unlock()
}

// Fetch retrieves fresh servers from VPN Gate, enriches them with OpenVPN metadata, and updates the cache.
func (s *Store) Fetch(ctx context.Context) (ServerCache, error) {
	s.mu.RLock()
	client := s.client
	s.mu.RUnlock()

	raw, err := client.GetServers(ctx)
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

// The cache is written gzip-compressed next to the old uncompressed file
// (servers.json.gz beside servers.json). Every relay's profile is nearly the
// same text, so stored as text rather than base64 the cache compresses from
// about 1.3 MB to about 25 KB.
const (
	cacheFormatVersion = 2
	// maxCacheSize caps how much a cache file may decompress to.
	maxCacheSize = 64 << 20
)

type cacheFile struct {
	Version   int           `json:"version"`
	FetchedAt time.Time     `json:"fetched_at"`
	Servers   []cachedRelay `json:"servers"`
}

// cachedRelay stores a server's profile as plain text. Its OpenVPNBase64
// field shadows the embedded one, so base64 is written only for a profile
// that wouldn't survive the round trip through text.
type cachedRelay struct {
	Server
	OpenVPNBase64 string `json:"openvpn_base64,omitempty"`
	OpenVPN       string `json:"openvpn,omitempty"`
}

func (s *Store) compressedCachePath() string { return s.cachePath + ".gz" }

// SaveCache persists the server cache atomically, compressed, and removes a
// cache left in the old uncompressed format.
func (s *Store) SaveCache(cache ServerCache) error {
	if err := os.MkdirAll(filepath.Dir(s.cachePath), 0o700); err != nil {
		return err
	}
	file := cacheFile{Version: cacheFormatVersion, FetchedAt: cache.FetchedAt, Servers: make([]cachedRelay, len(cache.Servers))}
	for i, srv := range cache.Servers {
		file.Servers[i] = toCachedRelay(srv)
	}

	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(zw).Encode(file); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}

	path := s.compressedCachePath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if err := os.Remove(s.cachePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func toCachedRelay(srv Server) cachedRelay {
	c := cachedRelay{Server: srv}
	c.Server.OpenVPNBase64 = ""
	if srv.OpenVPNBase64 == "" {
		return c
	}
	text, err := base64.StdEncoding.DecodeString(srv.OpenVPNBase64)
	if err == nil && utf8.Valid(text) && base64.StdEncoding.EncodeToString(text) == srv.OpenVPNBase64 {
		c.OpenVPN = string(text)
	} else {
		c.OpenVPNBase64 = srv.OpenVPNBase64
	}
	return c
}

// LoadCache loads previously cached servers, returning an empty cache if none
// exists. It also reads a cache in the old uncompressed format.
func (s *Store) LoadCache() (ServerCache, error) {
	f, err := os.Open(s.compressedCachePath())
	if errors.Is(err, os.ErrNotExist) {
		return s.loadLegacyCache()
	}
	if err != nil {
		return ServerCache{}, err
	}
	defer f.Close()

	zr, err := gzip.NewReader(f)
	if err != nil {
		return ServerCache{}, fmt.Errorf("server cache is corrupt: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(zr, maxCacheSize+1))
	if err != nil {
		return ServerCache{}, fmt.Errorf("server cache is corrupt: %w", err)
	}
	if len(data) > maxCacheSize {
		return ServerCache{}, errors.New("server cache is too large")
	}

	var file cacheFile
	if err := json.Unmarshal(data, &file); err != nil {
		return ServerCache{}, fmt.Errorf("server cache is corrupt: %w", err)
	}
	cache := ServerCache{FetchedAt: file.FetchedAt, Servers: make([]Server, len(file.Servers))}
	for i, c := range file.Servers {
		srv := c.Server
		switch {
		case c.OpenVPNBase64 != "":
			srv.OpenVPNBase64 = c.OpenVPNBase64
		case c.OpenVPN != "":
			srv.OpenVPNBase64 = base64.StdEncoding.EncodeToString([]byte(c.OpenVPN))
		}
		cache.Servers[i] = srv
	}
	return cache, nil
}

func (s *Store) loadLegacyCache() (ServerCache, error) {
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

// ImportConfigBytes parses raw .ovpn profile bytes into a custom Server entry. It refuses
// profiles the sanitizer cannot parse and returns the directives that will be dropped
// when connecting, so the caller can tell the user.
func ImportConfigBytes(name string, raw []byte) (Server, []string, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return Server{}, nil, errors.New("OpenVPN profile is empty")
	}
	_, dropped, err := SanitizeOpenVPNConfig(raw)
	if err != nil {
		return Server{}, nil, err
	}
	b64 := base64.StdEncoding.EncodeToString(raw)
	host, proto, port := extractOpenVPNFullMeta(raw)
	cleanName := strings.TrimSuffix(filepath.Base(strings.TrimSpace(name)), filepath.Ext(strings.TrimSpace(name)))
	if cleanName == "" {
		cleanName = host
	}
	if cleanName == "" {
		cleanName = "custom-ovpn"
	}
	if host == "" {
		host = cleanName
	}
	return Server{
		IP:            host,
		Hostname:      cleanName,
		Country:       "Custom Profile",
		CountryCode:   "OVPN",
		Protocol:      proto,
		Port:          port,
		Operator:      "Local Import",
		LogType:       "Custom",
		Custom:        true,
		OpenVPNBase64: b64,
	}, dropped, nil
}

// LoadCustomServers reads user-imported .ovpn profiles from disk.
func (s *Store) LoadCustomServers() ([]Server, error) {
	if s.customPath == "" {
		return nil, nil
	}
	data, err := os.ReadFile(s.customPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var servers []Server
	if err := json.Unmarshal(data, &servers); err != nil {
		return nil, err
	}
	return servers, nil
}

// SaveCustomServer adds or updates a custom imported profile on disk.
func (s *Store) SaveCustomServer(srv Server) error {
	srv.Custom = true
	existing, _ := s.LoadCustomServers()
	replaced := false
	for i := range existing {
		if existing[i].Key() == srv.Key() {
			existing[i] = srv
			replaced = true
			break
		}
	}
	if !replaced {
		existing = append([]Server{srv}, existing...)
	}
	return s.writeCustomServers(existing)
}

// DeleteCustomServer removes a custom imported profile by key.
func (s *Store) DeleteCustomServer(key string) error {
	existing, err := s.LoadCustomServers()
	if err != nil {
		return err
	}
	filtered := make([]Server, 0, len(existing))
	for _, srv := range existing {
		if srv.Key() != key {
			filtered = append(filtered, srv)
		}
	}
	return s.writeCustomServers(filtered)
}

func (s *Store) writeCustomServers(servers []Server) error {
	if err := os.MkdirAll(filepath.Dir(s.customPath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(servers, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.customPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.customPath)
}

// extractOpenVPNMeta extracts proto (TCP/UDP) and port from a base64 OpenVPN config.
func extractOpenVPNMeta(b64 string) (proto string, port int) {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", 0
	}
	_, proto, port = extractOpenVPNFullMeta(decoded)
	return proto, port
}

func extractOpenVPNFullMeta(decoded []byte) (host string, proto string, port int) {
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
			if host == "" {
				host = fields[1]
			}
			if len(fields) >= 3 {
				if p, err := strconv.Atoi(fields[2]); err == nil {
					port = p
				}
			}
		}
		if host != "" && proto != "" && port > 0 {
			break
		}
	}
	return host, proto, port
}
