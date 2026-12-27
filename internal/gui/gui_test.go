package gui

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/zrebar/LibreGate/assets"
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
	sl.protocolSelect.SetSelected(allProtocols)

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

	if sl.FiltersMatchNothing() {
		t.Fatal("FiltersMatchNothing with no filters set")
	}
	sl.searchEntry.SetText("no-such-server")
	if !sl.FiltersMatchNothing() {
		t.Fatal("a search that hides every server should count as matching nothing")
	}
	sl.searchEntry.SetText("")
	sl.protocolSelect.SetSelected("UDP")
	if sl.FiltersMatchNothing() {
		t.Fatal("UDP filter shows servers, so it matches something")
	}
	sl.protocolSelect.SetSelected(allProtocols)

	// Clearing the selection only applies to the server shown in the footer.
	sl.list.Select(0)
	shown := sl.selectedServer.Key()
	sl.ClearSelection("some-other-server")
	if sl.selectedServer == nil {
		t.Fatal("ClearSelection cleared a different server's details")
	}
	sl.ClearSelection(shown)
	if sl.selectedServer != nil || sl.detailLabel.Text != "No server selected" || sl.copyIPBtn.Visible() {
		t.Fatalf("details not cleared: %q, copy button visible=%v", sl.detailLabel.Text, sl.copyIPBtn.Visible())
	}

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

func TestPingDisplayAndResortAfterProbe(t *testing.T) {
	a := test.NewTempApp(t)
	a.Settings().SetTheme(newLibreTheme(config.ThemeDark))
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	sl := NewServerListView(cfg, ServerListCallbacks{})
	sl.SetServers(testServers(), time.Now())
	sl.setSort(vpn.SortByPing, true)

	// VPN Gate's figure is muted and not bold; it isn't measured from here.
	listed := sl.filteredServers[0]
	if txt, col, style := pingCell(listed); txt != "9 ms" || col != mutedTextColor() || style.Bold {
		t.Fatalf("listed ping cell = %q %v bold=%v", txt, col, style.Bold)
	}

	// Select the server that will end up on top, then report probe results.
	const de, us = "185.220.101.4", "73.19.78.9"
	for i, s := range sl.filteredServers {
		if s.IP == de {
			sl.list.Select(i)
		}
	}
	sl.SetProbing(true, "0/2")
	sl.UpdateLocalPing(de, 140)
	sl.UpdateLocalPing(us, vpn.PingNoReply)
	if !strings.Contains(sl.detailLabel.Text, "Your ping 140 ms (VPN Gate: 18 ms)") {
		t.Fatalf("details footer not updated: %q", sl.detailLabel.Text)
	}
	if sl.filteredServers[0].IP == de {
		t.Fatal("list re-sorted while the probe was still running")
	}

	sl.ProbeFinished()
	if sl.pingBtn.Disabled() || sl.pingBtn.Text != "Test Ping" {
		t.Fatalf("Test Ping button not reset: %q", sl.pingBtn.Text)
	}
	first, last := sl.filteredServers[0], sl.filteredServers[len(sl.filteredServers)-1]
	if first.IP != de || last.IP != us {
		t.Fatalf("after probe: first %s, last %s; want measured %s first and no-reply %s last", first.IP, last.IP, de, us)
	}
	if txt, col, style := pingCell(last); txt != "no reply" || col != pingNoReplyColor() || !style.Bold {
		t.Fatalf("no-reply cell = %q %v bold=%v", txt, col, style.Bold)
	}
	if sl.selectedServer == nil || sl.selectedServer.IP != de {
		t.Fatalf("selection lost on re-sort: %+v", sl.selectedServer)
	}

	// Results survive a server-list refresh.
	sl.SetServers(testServers(), time.Now())
	for _, s := range sl.allServers {
		if (s.IP == de && s.LocalPingMs != 140) || (s.IP == us && s.LocalPingMs != vpn.PingNoReply) {
			t.Fatalf("probe result lost on refresh: %s = %d", s.IP, s.LocalPingMs)
		}
	}
}

func TestRecentServerSavedOncePerConnection(t *testing.T) {
	a := &App{}
	srvA, srvB := testServers()[0], testServers()[1]
	steps := []struct {
		st   vpn.Status
		want bool
	}{
		{vpn.Status{State: vpn.StateConnecting, Server: &srvA}, false},
		{vpn.Status{State: vpn.StateConnected, Server: &srvA}, true},
		{vpn.Status{State: vpn.StateConnected, Server: &srvA, BytesIn: 10}, false}, // traffic update
		{vpn.Status{State: vpn.StateConnected, Server: &srvA, BytesIn: 20}, false},
		{vpn.Status{State: vpn.StateReconnecting, Server: &srvA}, false},
		{vpn.Status{State: vpn.StateConnected, Server: &srvA}, true}, // a real reconnect
		{vpn.Status{State: vpn.StateConnected, Server: &srvB}, true},
		{vpn.Status{State: vpn.StateDisconnected}, false},
		{vpn.Status{State: vpn.StateConnected, Server: &srvB}, true},
	}
	for i, step := range steps {
		if got := a.firstConnectedUpdate(step.st); got != step.want {
			t.Fatalf("step %d (%v): got %v, want %v", i, step.st.State, got, step.want)
		}
	}
}

func TestTrayIconsAreSmall(t *testing.T) {
	set := newTrayIconSet(assets.TrayIconPNG)
	for _, res := range []fyne.Resource{set.base, set.connected, set.connecting, set.errorIcon} {
		cfg, err := png.DecodeConfig(bytes.NewReader(res.Content()))
		if err != nil {
			t.Fatalf("%s: %v", res.Name(), err)
		}
		if cfg.Width > 64 || cfg.Height > 64 {
			t.Fatalf("%s is %dx%d; tray icons are sent as raw pixels, keep them at 64 px", res.Name(), cfg.Width, cfg.Height)
		}
	}
}
