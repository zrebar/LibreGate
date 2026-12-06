package vpngate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleCSV = `*vpn_servers
#HostName,IP,Score,Ping,Speed,CountryLong,CountryShort,NumVpnSessions,Uptime,TotalUsers,TotalTraffic,LogType,Operator,Message,OpenVPN_ConfigData_Base64
public-vpn-152,219.100.37.84,4286117,9,440199373,Japan,JP,142,86400000,12345,9876543210,2weeks,Daiyuu Nobori,Hello,ZGV2IHR1bg==
vpn123,73.19.78.9,3100000,-,150000000,United States,us,55,3600000,500,12345678,2weeks,OperatorUS,,cHJvdG8gdWRw
malformed,only,few,cols
empty-ovpn,1.2.3.4,100,10,1000,Germany,DE,1,1000,1,1,2weeks,Op,,
*
`

func TestParseCSV(t *testing.T) {
	servers, err := ParseCSV(strings.NewReader(sampleCSV))
	if err != nil {
		t.Fatalf("ParseCSV returned unexpected error: %v", err)
	}
	if len(servers) != 2 {
		t.Fatalf("expected 2 valid servers, got %d", len(servers))
	}

	s0 := servers[0]
	if s0.HostName != "public-vpn-152" || s0.IP != "219.100.37.84" || s0.CountryShort != "JP" {
		t.Errorf("unexpected first server: %+v", s0)
	}
	if s0.Speed != 440199373 || s0.Ping != 9 || s0.Score != 4286117 {
		t.Errorf("unexpected metrics for first server: %+v", s0)
	}

	s1 := servers[1]
	if s1.CountryShort != "US" || s1.Ping != 0 {
		t.Errorf("expected uppercased country code US and 0 ping for '-', got %+v", s1)
	}
}

func TestClientGetServers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(sampleCSV))
	}))
	defer srv.Close()

	client := NewClientWithURL(srv.URL, srv.Client())
	servers, err := client.GetServers(context.Background())
	if err != nil {
		t.Fatalf("GetServers failed: %v", err)
	}
	if len(servers) != 2 {
		t.Fatalf("expected 2 servers, got %d", len(servers))
	}
}

func TestClientOptionsAndMirrorFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(sampleCSV))
	}))
	defer srv.Close()

	// Default client should only include HTTPS endpoint (no plain HTTP fallback).
	def := NewClient()
	if len(def.urls) != 1 || def.urls[0] != DefaultAPIURL {
		t.Fatalf("expected HTTPS-only default URLs, got %v", def.urls)
	}

	// Mirror URL should be tried first and succeed.
	c, err := NewClientWithOptions(ClientOptions{
		MirrorURLs:        []string{srv.URL},
		AllowHTTPFallback: true,
	})
	if err != nil {
		t.Fatalf("NewClientWithOptions failed: %v", err)
	}
	if len(c.urls) != 3 || c.urls[0] != srv.URL {
		t.Fatalf("expected mirror first + HTTPS + HTTP fallback, got %v", c.urls)
	}
	servers, err := c.GetServers(context.Background())
	if err != nil || len(servers) != 2 {
		t.Fatalf("expected 2 servers from mirror, got %d (err=%v)", len(servers), err)
	}

	// Invalid proxy URL should return an error.
	if _, err := NewClientWithOptions(ClientOptions{ProxyURL: "not-a-proxy"}); err == nil {
		t.Fatal("expected error for invalid proxy URL")
	}
}
