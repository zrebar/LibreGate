package gui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/vpn"
)

func testServers() []vpn.Server {
	return []vpn.Server{
		{IP: "219.100.37.84", Hostname: "public-vpn-152", Country: "Japan", CountryCode: "JP", SpeedBps: 440_199_373, PingMs: 9, Score: 4_286_117, Sessions: 142, UptimeMs: 950_400_000, LogType: "2weeks", Operator: "Daiyuu Nobori", Protocol: "TCP", Port: 443},
		{IP: "73.19.78.9", Hostname: "vpn297427665", Country: "United States", CountryCode: "US", SpeedBps: 397_437_462, PingMs: 11, Score: 3_812_400, Sessions: 98, UptimeMs: 432_000_000, LogType: "2weeks", Operator: "US-East Relay", Protocol: "UDP", Port: 1194},
		{IP: "219.100.37.40", Hostname: "public-vpn-40", Country: "Japan", CountryCode: "JP", SpeedBps: 270_453_880, PingMs: 14, Score: 3_250_000, Sessions: 110, UptimeMs: 720_000_000, LogType: "2weeks", Operator: "Tsukuba Lab", Protocol: "TCP", Port: 443},
		{IP: "185.220.101.4", Hostname: "vpn-de-fra01", Country: "Germany", CountryCode: "DE", SpeedBps: 315_810_784, PingMs: 18, Score: 2_980_500, Sessions: 64, UptimeMs: 604_800_000, LogType: "2weeks", Operator: "EuroOpenNet", Protocol: "UDP", Port: 1194},
		{IP: "121.135.164.22", Hostname: "vpn-kr-seoul9", Country: "Korea Republic of", CountryCode: "KR", SpeedBps: 248_900_120, PingMs: 21, Score: 2_610_000, Sessions: 87, UptimeMs: 259_200_000, LogType: "2weeks", Operator: "KR-Community", Protocol: "TCP", Port: 1759},
		{IP: "142.93.148.55", Hostname: "vpn-ca-tor02", Country: "Canada", CountryCode: "CA", SpeedBps: 185_485_758, PingMs: 26, Score: 2_190_000, Sessions: 53, UptimeMs: 345_600_000, LogType: "2weeks", Operator: "NorthNode", Protocol: "TCP", Port: 443},
		{IP: "178.128.42.91", Hostname: "vpn-nl-ams04", Country: "Netherlands", CountryCode: "NL", SpeedBps: 225_178_931, PingMs: 16, Score: 2_050_000, Sessions: 71, UptimeMs: 518_400_000, LogType: "2weeks", Operator: "AMS-Relay", Protocol: "UDP", Port: 1194},
		{IP: "51.158.112.14", Hostname: "vpn-fr-par03", Country: "France", CountryCode: "FR", SpeedBps: 164_320_000, PingMs: 22, Score: 1_890_000, Sessions: 49, UptimeMs: 172_800_000, LogType: "2weeks", Operator: "ParisVPN", Protocol: "TCP", Port: 443},
		{IP: "139.59.221.10", Hostname: "vpn-sg-sin01", Country: "Singapore", CountryCode: "SG", SpeedBps: 198_750_000, PingMs: 34, Score: 1_740_000, Sessions: 62, UptimeMs: 410_000_000, LogType: "2weeks", Operator: "APAC-Mesh", Protocol: "UDP", Port: 1194},
		{IP: "185.199.108.33", Hostname: "vpn-gb-lon07", Country: "United Kingdom", CountryCode: "GB", SpeedBps: 152_400_000, PingMs: 19, Score: 1_620_000, Sessions: 41, UptimeMs: 290_000_000, LogType: "2weeks", Operator: "LondonRelay", Protocol: "TCP", Port: 443},
	}
}

func TestStatusBarAndServerListInteraction(t *testing.T) {
	a := test.NewTempApp(t)
	a.Settings().SetTheme(newLibreTheme(config.ThemeDark))

	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	cfg.ToggleFavorite("219.100.37.84")
	cfg.ToggleFavorite("185.220.101.4")

	var connectedCalled bool
	var disconnectedCalled bool

	sb := NewStatusBar(StatusBarCallbacks{
		OnQuickConnect: func() { connectedCalled = true },
		OnDisconnect:   func() { disconnectedCalled = true },
	})
	sl := NewServerListView(cfg, ServerListCallbacks{
		OnConnect:    func(vpn.Server) { connectedCalled = true },
		OnDisconnect: func() { disconnectedCalled = true },
	})

	servers := testServers()
	sl.SetServers(servers, time.Now())

	if len(sl.filteredServers) != len(servers) {
		t.Fatalf("expected %d servers, got %d", len(servers), len(sl.filteredServers))
	}

	// Test live search filtering.
	sl.searchEntry.SetText("germany")
	if len(sl.filteredServers) != 1 || sl.filteredServers[0].CountryCode != "DE" {
		t.Fatalf("expected 1 German server, got %+v", sl.filteredServers)
	}
	sl.searchEntry.SetText("")

	// Test protocol filtering.
	sl.protocolSelect.SetSelected("UDP")
	if len(sl.filteredServers) != 4 {
		t.Fatalf("expected 4 UDP servers, got %d", len(sl.filteredServers))
	}
	sl.protocolSelect.SetSelected("All")

	// Test sorting by Ping ascending.
	sl.toggleHeaderSort(vpn.SortByPing)
	if sl.filteredServers[0].PingMs != 9 {
		t.Fatalf("expected lowest ping (9ms) first, got %d", sl.filteredServers[0].PingMs)
	}
	sl.toggleHeaderSort(vpn.SortByScore)

	// Test local ping update and preferred country candidates.
	sl.UpdateLocalPing("185.220.101.4", 4)
	sl.toggleHeaderSort(vpn.SortByPing)
	if sl.filteredServers[0].IP != "185.220.101.4" || sl.filteredServers[0].LocalPingMs != 4 {
		t.Fatalf("expected server with local ping 4ms first, got %+v", sl.filteredServers[0])
	}
	sl.toggleHeaderSort(vpn.SortByScore)

	cands := sl.QuickConnectCandidates("DE")
	if len(cands) != 1 || cands[0].CountryCode != "DE" {
		t.Fatalf("expected DE candidate for preferred country, got %+v", cands)
	}

	// Test connected status updates on both StatusBar and ServerList.
	srv := servers[0]
	st := vpn.Status{
		State:       vpn.StateConnected,
		Server:      &srv,
		LocalIP:     "10.211.1.5",
		PublicIP:    "219.100.37.84",
		ConnectedAt: time.Now().Add(-7*time.Minute - 42*time.Second),
		BytesIn:     48_500_000,
		BytesOut:    6_200_000,
		SpeedIn:     1_850_000,
		SpeedOut:    240_000,
	}
	sb.Update(st)
	sl.SetConnectionStatus(st)

	if sb.primaryBtn.Text != "Disconnect" {
		t.Fatalf("expected Disconnect button when connected, got %q", sb.primaryBtn.Text)
	}
	test.Tap(sb.primaryBtn)
	if !disconnectedCalled {
		t.Fatal("tapping Disconnect button did not invoke onDisconnect")
	}

	sb.Update(vpn.Status{State: vpn.StateDisconnected})
	test.Tap(sb.primaryBtn)
	if !connectedCalled {
		t.Fatal("tapping Quick Connect button did not invoke onQuickConnect")
	}

	// Optional screenshot capture for visual inspection when LIBREGATE_CAPTURE_PNG is set.
	if outPath := os.Getenv("LIBREGATE_CAPTURE_PNG"); outPath != "" {
		sb.Update(st)
		sl.SetConnectionStatus(st)

		w := test.NewTempWindow(t, container.NewBorder(sb.Object(), nil, nil, nil, sl.Object()))
		w.Resize(fyne.NewSize(1080, 680))
		sl.list.Select(0)
		sl.list.ScrollToTop()

		img := w.Canvas().Capture()
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("failed creating capture file: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("failed encoding PNG: %v", err)
		}
	}
}
