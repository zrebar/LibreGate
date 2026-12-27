package vpn

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/zrebar/LibreGate/pkg/vpngate"
)

func TestStoreFetchCacheAndMeta(t *testing.T) {
	ovpnText := "dev tun\nproto tcp\nremote 219.100.37.84 443\ncipher AES-128-CBC\n"
	ovpnB64 := base64.StdEncoding.EncodeToString([]byte(ovpnText))

	csvBody := "*vpn_servers\n#HostName,IP,Score,Ping,Speed,CountryLong,CountryShort,NumVpnSessions,Uptime,TotalUsers,TotalTraffic,LogType,Operator,Message,OpenVPN_ConfigData_Base64\n" +
		"public-vpn-1,219.100.37.84,4200000,9,397437462,Japan,JP,100,86400000,1000,5000000,2weeks,SoftEther,," + ovpnB64 + "\n*\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(csvBody))
	}))
	defer srv.Close()

	cachePath := filepath.Join(t.TempDir(), "servers.json")
	store := NewStoreWithPath(vpngate.NewClientWithURL(srv.URL, srv.Client()), cachePath)

	cache, err := store.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if len(cache.Servers) != 1 {
		t.Fatalf("expected 1 server, got %d", len(cache.Servers))
	}
	s := cache.Servers[0]
	if s.Protocol != "TCP" || s.Port != 443 {
		t.Fatalf("expected TCP 443, got %s %d", s.Protocol, s.Port)
	}

	loaded, err := store.LoadCache()
	if err != nil {
		t.Fatalf("LoadCache failed: %v", err)
	}
	if len(loaded.Servers) != 1 || loaded.Servers[0].IP != "219.100.37.84" {
		t.Fatalf("cached server mismatch: %+v", loaded.Servers)
	}
}

func TestServerCacheRoundTrip(t *testing.T) {
	profile := "client\ndev tun\nproto udp\nremote 198.51.100.7 1194\n<ca>\n-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n</ca>\n"
	canonical := base64.StdEncoding.EncodeToString([]byte(profile))
	// "QQ==" and "QR==" both decode to "A"; only the first is canonical, so
	// re-encoding the text would change the second.
	nonCanonical := "QR=="
	binary := base64.StdEncoding.EncodeToString([]byte{0xff, 0xfe, 'x', 0})

	want := ServerCache{
		FetchedAt: time.Date(2026, 12, 12, 8, 0, 0, 123, time.UTC),
		Servers: []Server{
			{IP: "198.51.100.7", Hostname: "relay-1", Country: "Japan", CountryCode: "JP", SpeedBps: 1e8, PingMs: 9,
				Score: 1000, Sessions: 3, UptimeMs: 5, TotalUsers: 6, TotalTraffic: 7, LogType: "2weeks",
				Operator: "Op", Message: "hi", Protocol: "UDP", Port: 1194, OpenVPNBase64: canonical},
			{IP: "198.51.100.8", Hostname: "non-canonical", OpenVPNBase64: nonCanonical},
			{IP: "198.51.100.9", Hostname: "not-utf8", OpenVPNBase64: binary},
			{IP: "198.51.100.10", Hostname: "no-profile"},
		},
	}

	dir := t.TempDir()
	store := NewStoreWithPath(nil, filepath.Join(dir, "servers.json"))
	if err := store.SaveCache(want); err != nil {
		t.Fatalf("SaveCache: %v", err)
	}
	got, err := store.LoadCache()
	if err != nil {
		t.Fatalf("LoadCache: %v", err)
	}
	if !got.FetchedAt.Equal(want.FetchedAt) || !reflect.DeepEqual(got.Servers, want.Servers) {
		t.Fatalf("round trip changed the cache:\n got %+v\nwant %+v", got, want)
	}

	// Profiles are stored as text, not base64, inside a gzip file.
	raw, err := os.ReadFile(filepath.Join(dir, "servers.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("cache is not gzip: %v", err)
	}
	text, _ := io.ReadAll(zr)
	if !bytes.Contains(text, []byte(`"openvpn":"client\ndev tun`)) || bytes.Contains(text, []byte(canonical)) {
		t.Fatalf("profile not stored as text: %s", text)
	}
}

func TestServerCacheMigratesOldFormat(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "servers.json")
	old := ServerCache{FetchedAt: time.Date(2026, 12, 10, 7, 0, 0, 0, time.UTC), Servers: []Server{
		{IP: "203.0.113.1", Hostname: "old", Protocol: "TCP", Port: 443, OpenVPNBase64: base64.StdEncoding.EncodeToString([]byte("client\n"))},
	}}
	data, _ := json.Marshal(old)
	if err := os.WriteFile(legacy, data, 0o600); err != nil {
		t.Fatal(err)
	}

	store := NewStoreWithPath(nil, legacy)
	got, err := store.LoadCache()
	if err != nil || !reflect.DeepEqual(got.Servers, old.Servers) {
		t.Fatalf("old cache not read: %+v, %v", got, err)
	}
	if err := store.SaveCache(got); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old cache file not removed after saving: %v", err)
	}
	if got, err := store.LoadCache(); err != nil || !reflect.DeepEqual(got.Servers, old.Servers) {
		t.Fatalf("migrated cache: %+v, %v", got, err)
	}
}

func TestServerCacheCorrupt(t *testing.T) {
	dir := t.TempDir()
	store := NewStoreWithPath(nil, filepath.Join(dir, "servers.json"))
	if got, err := store.LoadCache(); err != nil || len(got.Servers) != 0 {
		t.Fatalf("missing cache: %+v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "servers.json.gz"), []byte("not gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadCache(); err == nil {
		t.Fatal("corrupt cache loaded without error")
	}
}
