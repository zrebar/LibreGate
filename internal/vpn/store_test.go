package vpn

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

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
