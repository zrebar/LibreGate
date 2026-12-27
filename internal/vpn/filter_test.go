package vpn

import (
	"slices"
	"testing"
	"time"
)

func sampleServers() []Server {
	return []Server{
		{IP: "1.1.1.1", Hostname: "jp-fast", Country: "Japan", CountryCode: "JP", SpeedBps: 440_000_000, PingMs: 12, Score: 4_200_000, Sessions: 120, UptimeMs: 86_400_000, Protocol: "TCP", Port: 443, Operator: "SoftEther"},
		{IP: "2.2.2.2", Hostname: "us-mid", Country: "United States", CountryCode: "US", SpeedBps: 180_000_000, PingMs: 35, Score: 3_100_000, Sessions: 45, UptimeMs: 7_200_000, Protocol: "UDP", Port: 1194, Operator: "USRelay"},
		{IP: "3.3.3.3", Hostname: "de-noping", Country: "Germany", CountryCode: "DE", SpeedBps: 90_000_000, PingMs: 0, Score: 1_500_000, Sessions: 15, UptimeMs: 172_800_000, Protocol: "TCP", Port: 995, Operator: "EuroNet"},
		{IP: "4.4.4.4", Hostname: "jp-lowping", Country: "Japan", CountryCode: "JP", SpeedBps: 210_000_000, PingMs: 5, Score: 2_800_000, Sessions: 80, UptimeMs: 3_600_000, Protocol: "UDP", Port: 1194, Operator: "TokyoNode"},
	}
}

func TestFilterAndSort(t *testing.T) {
	servers := sampleServers()

	// Search by country/operator/IP
	res := FilterAndSort(servers, FilterOptions{Query: "tokyo"})
	if len(res) != 1 || res[0].Hostname != "jp-lowping" {
		t.Fatalf("expected TokyoNode match, got %+v", res)
	}

	// Country + Protocol filter
	res = FilterAndSort(servers, FilterOptions{Country: "Japan", Protocol: "TCP"})
	if len(res) != 1 || res[0].Hostname != "jp-fast" {
		t.Fatalf("expected jp-fast for Japan+TCP, got %+v", res)
	}

	// Favorites filter
	res = FilterAndSort(servers, FilterOptions{
		FavoritesOnly: true,
		Favorites:     map[string]bool{"2.2.2.2": true},
	})
	if len(res) != 1 || res[0].IP != "2.2.2.2" {
		t.Fatalf("expected favorite 2.2.2.2, got %+v", res)
	}

	// Sort by Ping ascending puts unknown ping (0) last!
	res = FilterAndSort(servers, FilterOptions{SortBy: SortByPing, SortAsc: true})
	if res[0].Hostname != "jp-lowping" || res[1].Hostname != "jp-fast" || res[2].Hostname != "us-mid" || res[3].Hostname != "de-noping" {
		t.Fatalf("unexpected ping sort order: %+v", res)
	}

	// Sort by Speed descending
	res = FilterAndSort(servers, FilterOptions{SortBy: SortBySpeed, SortAsc: false})
	if res[0].Hostname != "jp-fast" || res[1].Hostname != "jp-lowping" {
		t.Fatalf("unexpected speed sort order: %+v", res)
	}
}

func TestUniqueCountriesAndBestServer(t *testing.T) {
	servers := sampleServers()
	countries := UniqueCountries(servers)
	if len(countries) != 3 {
		t.Fatalf("expected 3 countries, got %d", len(countries))
	}
	if countries[1].Name != "Japan" || countries[1].Count != 2 {
		t.Fatalf("expected Japan count 2, got %+v", countries[1])
	}

	best, ok := BestServer(servers)
	if !ok || best.Hostname != "jp-fast" {
		t.Fatalf("expected jp-fast as best server, got %+v (ok=%v)", best, ok)
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := FormatSpeed(397_437_462); got != "397.4 Mbps" {
		t.Errorf("FormatSpeed = %q, want 397.4 Mbps", got)
	}
	if got := FormatSpeed(1_500_000_000); got != "1.50 Gbps" {
		t.Errorf("FormatSpeed = %q, want 1.50 Gbps", got)
	}
	if got := FormatSpeed(0); got != "—" {
		t.Errorf("FormatSpeed(0) = %q, want —", got)
	}
	if got := FormatPing(11); got != "11 ms" {
		t.Errorf("FormatPing = %q, want 11 ms", got)
	}
	if got := FormatPing(0); got != "—" {
		t.Errorf("FormatPing(0) = %q, want —", got)
	}
	if got := FormatBytes(15 * 1024 * 1024); got != "15.0 MB" {
		t.Errorf("FormatBytes = %q, want 15.0 MB", got)
	}
	if got := FormatUptime(90_000_000); got != "1d 1h" {
		t.Errorf("FormatUptime = %q, want 1d 1h", got)
	}
	if got := FormatDuration(3665 * time.Second); got != "01:01:05" {
		t.Errorf("FormatDuration = %q, want 01:01:05", got)
	}
}

func TestCheckTunnel(t *testing.T) {
	cases := []struct {
		public, relay, direct string
		want                  TunnelVerdict
	}{
		{"219.100.37.84", "219.100.37.84", "", TunnelVerified},
		{"198.51.100.7", "219.100.37.84", "198.51.100.7", TunnelLeaking},
		{"203.0.113.9", "219.100.37.84", "198.51.100.7", TunnelUnconfirmed},
		{"203.0.113.9", "219.100.37.84", "", TunnelUnconfirmed},
		{"", "219.100.37.84", "198.51.100.7", TunnelUnconfirmed},
	}
	for _, c := range cases {
		if got := CheckTunnel(c.public, c.relay, c.direct); got != c.want {
			t.Fatalf("CheckTunnel(%q, %q, %q) = %v, want %v", c.public, c.relay, c.direct, got, c.want)
		}
	}
}

func TestPingFiguresStaySeparate(t *testing.T) {
	servers := []Server{
		{IP: "1", Hostname: "listed-fast", PingMs: 5},
		{IP: "2", Hostname: "measured-slow", PingMs: 3, LocalPingMs: 280},
		{IP: "3", Hostname: "no-reply", PingMs: 1, LocalPingMs: PingNoReply},
		{IP: "4", Hostname: "unknown"},
		{IP: "5", Hostname: "measured-fast", PingMs: 90, LocalPingMs: 40},
		{IP: "6", Hostname: "listed-slow", PingMs: 50},
	}
	order := func(asc bool) []string {
		var names []string
		for _, s := range FilterAndSort(servers, FilterOptions{SortBy: SortByPing, SortAsc: asc}) {
			names = append(names, s.Hostname)
		}
		return names
	}
	want := []string{"measured-fast", "measured-slow", "listed-fast", "listed-slow", "unknown", "no-reply"}
	if got := order(true); !slices.Equal(got, want) {
		t.Fatalf("ascending: got %v, want %v", got, want)
	}
	// Descending reverses within each group but keeps measured figures first
	// and dead relays last.
	want = []string{"measured-slow", "measured-fast", "listed-slow", "listed-fast", "unknown", "no-reply"}
	if got := order(false); !slices.Equal(got, want) {
		t.Fatalf("descending: got %v, want %v", got, want)
	}

	noReply := servers[2]
	if noReply.EffectivePingMs() != 0 || FormatServerPing(noReply) != "no reply" || !noReply.PingMeasured() {
		t.Fatalf("no-reply server: effective=%d format=%q measured=%v",
			noReply.EffectivePingMs(), FormatServerPing(noReply), noReply.PingMeasured())
	}
	if got := FormatServerPing(servers[1]); got != "280 ms" {
		t.Fatalf("measured server shows %q, want 280 ms", got)
	}
	if got := FormatServerPing(servers[0]); got != "5 ms" || servers[0].PingMeasured() {
		t.Fatalf("listed server shows %q (measured=%v)", got, servers[0].PingMeasured())
	}
}
