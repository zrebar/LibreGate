package gui

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/vpn"
)

// showLogsDialog opens a fast, read-only, live-updating OpenVPN log viewer with level filtering.
func (a *App) showLogsDialog() {
	var mu sync.Mutex
	allEntries := a.connector.Logs()
	levelFilter := "ALL"
	var visible []vpn.LogEntry

	refilter := func() {
		visible = visible[:0]
		for _, e := range allEntries {
			if levelFilter == "ALL" || strings.EqualFold(e.Level, levelFilter) {
				visible = append(visible, e)
			}
		}
	}
	refilter()

	logList := widget.NewList(
		func() int {
			mu.Lock()
			defer mu.Unlock()
			return len(visible)
		},
		func() fyne.CanvasObject {
			ts := canvas.NewText("", mutedTextColor())
			ts.TextStyle = fyne.TextStyle{Monospace: true}
			ts.TextSize = 12

			lvl := canvas.NewText("", primaryTextColor())
			lvl.TextStyle = fyne.TextStyle{Monospace: true, Bold: true}
			lvl.TextSize = 12

			msg := widget.NewLabel("")
			msg.TextStyle = fyne.TextStyle{Monospace: true}
			msg.Wrapping = fyne.TextWrapWord

			return container.NewBorder(nil, nil, container.NewHBox(ts, lvl), nil, msg)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			mu.Lock()
			if id < 0 || id >= len(visible) {
				mu.Unlock()
				return
			}
			e := visible[id]
			mu.Unlock()

			border := obj.(*fyne.Container)
			var msgLbl *widget.Label
			var leftBox *fyne.Container
			for _, child := range border.Objects {
				if l, ok := child.(*widget.Label); ok {
					msgLbl = l
				} else if c, ok := child.(*fyne.Container); ok {
					leftBox = c
				}
			}
			if leftBox != nil && len(leftBox.Objects) >= 2 {
				ts := leftBox.Objects[0].(*canvas.Text)
				ts.Text = "[" + e.Time.Format("15:04:05") + "]"
				ts.Color = mutedTextColor()
				ts.Refresh()

				lvl := leftBox.Objects[1].(*canvas.Text)
				lvl.Text = fmt.Sprintf("%-5s", e.Level)
				lvl.Color = logLevelColor(e.Level)
				lvl.Refresh()
			}
			if msgLbl != nil {
				msgLbl.SetText(e.Message)
			}
		},
	)

	// Subscribe to live log updates while dialog is open (append-only, no full string rebuild).
	a.setActiveLogView(func(entry vpn.LogEntry) {
		fyne.Do(func() {
			mu.Lock()
			allEntries = append(allEntries, entry)
			if len(allEntries) > 500 {
				allEntries = allEntries[len(allEntries)-500:]
			}
			matches := levelFilter == "ALL" || strings.EqualFold(entry.Level, levelFilter)
			if matches {
				visible = append(visible, entry)
				if len(visible) > 500 {
					visible = visible[len(visible)-500:]
				}
			}
			mu.Unlock()
			if matches {
				logList.Refresh()
				logList.ScrollToBottom()
			}
		})
	})

	filterSelect := widget.NewSelect([]string{"ALL", "INFO", "WARN", "ERROR"}, func(choice string) {
		mu.Lock()
		levelFilter = choice
		refilter()
		mu.Unlock()
		logList.Refresh()
		logList.ScrollToBottom()
	})
	filterSelect.Selected = "ALL"

	copyBtn := widget.NewButtonWithIcon("Copy Logs", theme.ContentCopyIcon(), func() {
		mu.Lock()
		var b strings.Builder
		for _, e := range visible {
			fmt.Fprintf(&b, "[%s] %-5s %s\n", e.Time.Format("15:04:05"), e.Level, e.Message)
		}
		mu.Unlock()
		a.window.Clipboard().SetContent(b.String())
	})
	clearBtn := widget.NewButtonWithIcon("Clear", theme.DeleteIcon(), func() {
		a.connector.ClearLogs()
		mu.Lock()
		allEntries = nil
		visible = nil
		mu.Unlock()
		logList.Refresh()
	})

	toolbar := container.NewBorder(
		nil,
		nil,
		container.NewHBox(widget.NewLabel("Filter:"), filterSelect),
		container.NewHBox(copyBtn, clearBtn),
	)

	content := container.NewBorder(
		container.NewVBox(toolbar, widget.NewSeparator()),
		nil,
		nil,
		nil,
		logList,
	)

	d := dialog.NewCustom("OpenVPN Connection Logs", "Close", content, a.window)
	d.SetOnClosed(func() {
		a.setActiveLogView(nil)
	})
	d.Resize(fyne.NewSize(780, 500))
	d.Show()
	logList.ScrollToBottom()
}

// showSettingsDialog opens the tabbed preferences and diagnostics dialog.
func (a *App) showSettingsDialog() {
	snap := a.cfg.Snapshot()

	// --- Tab 1: General ---
	themeLabels := map[string]string{
		config.ThemeSystem: "System",
		config.ThemeDark:   "Dark",
		config.ThemeLight:  "Light",
	}
	themeValues := map[string]string{
		"System": config.ThemeSystem,
		"Dark":   config.ThemeDark,
		"Light":  config.ThemeLight,
	}
	themeSelect := widget.NewSelect([]string{"System", "Dark", "Light"}, nil)
	themeSelect.SetSelected(themeLabels[snap.Theme])

	autoRefreshCheck := widget.NewCheck("Automatically refresh server list on startup", nil)
	autoRefreshCheck.SetChecked(snap.AutoRefresh)

	autoConnectCheck := widget.NewCheck("Auto-connect to best server on startup", nil)
	autoConnectCheck.SetChecked(snap.AutoConnect)

	minimizeTrayCheck := widget.NewCheck("Minimize to system tray when closing window", nil)
	minimizeTrayCheck.SetChecked(snap.MinimizeToTray)

	prefCountryEntry := widget.NewEntry()
	prefCountryEntry.SetPlaceHolder("Optional, e.g. Japan or JP")
	prefCountryEntry.SetText(snap.PreferredCountry)

	cfgPathLabel := widget.NewLabel(a.cfg.Path())
	cfgPathLabel.Truncation = fyne.TextTruncateEllipsis

	generalForm := widget.NewForm(
		widget.NewFormItem("Appearance", themeSelect),
		widget.NewFormItem("Startup", container.NewVBox(autoRefreshCheck, autoConnectCheck)),
		widget.NewFormItem("System Tray", minimizeTrayCheck),
		widget.NewFormItem("Preferred Country", prefCountryEntry),
		widget.NewFormItem("Config File", cfgPathLabel),
	)

	// --- Tab 2: Connection & Security ---
	binEntry := widget.NewEntry()
	binEntry.SetPlaceHolder("Auto-detect (recommended)")
	binEntry.SetText(snap.VPNCommand)

	checkResult := widget.NewLabel("Checking OpenVPN...")
	checkResult.Wrapping = fyne.TextWrapWord

	runCheckAsync := func(path string) {
		checkResult.SetText("Checking OpenVPN...")
		go func() {
			bin, ver, err := vpn.CheckOpenVPN(path)
			dnsOK, dnsMsg := vpn.DNSProtectionStatus(path)
			fyne.Do(func() {
				if err != nil {
					checkResult.SetText("⚠ " + err.Error())
					return
				}
				dnsLine := "✓ " + dnsMsg
				if !dnsOK {
					dnsLine = "⚠ " + dnsMsg
				}
				checkResult.SetText(fmt.Sprintf("✓ Detected: %s\n%s\n%s", bin, ver, dnsLine))
			})
		}()
	}
	runCheckAsync(snap.VPNCommand)

	testBtn := widget.NewButton("Test OpenVPN", func() {
		runCheckAsync(strings.TrimSpace(binEntry.Text))
	})

	legacyCipherCheck := widget.NewCheck("Enable legacy cipher compatibility (recommended for VPN Gate + OpenVPN 2.5+)", nil)
	legacyCipherCheck.SetChecked(snap.LegacyCiphers)

	dnsLeakCheck := widget.NewCheck("Prevent DNS leaks by using the VPN's DNS servers (works best with OpenVPN 2.7+)", nil)
	dnsLeakCheck.SetChecked(snap.DNSLeakProtection)

	blockIPv6Check := widget.NewCheck("Block IPv6 while connected (prevents IPv6 leaks; most relays are IPv4-only)", nil)
	blockIPv6Check.SetChecked(snap.BlockIPv6)

	autoFailoverCheck := widget.NewCheck("Smart Quick Connect failover (automatically try next best server on timeout/error)", nil)
	autoFailoverCheck.SetChecked(snap.AutoFailover)

	timeoutEntry := widget.NewEntry()
	timeoutEntry.SetPlaceHolder("25")
	timeoutEntry.SetText(strconv.Itoa(snap.ConnectTimeoutSec))

	extraArgsEntry := widget.NewEntry()
	extraArgsEntry.SetPlaceHolder("Optional space-separated flags, e.g. --verb 4")
	extraArgsEntry.SetText(strings.Join(snap.ExtraArgs, " "))

	connForm := widget.NewForm(
		widget.NewFormItem("OpenVPN Binary", container.NewBorder(nil, nil, nil, testBtn, binEntry)),
		widget.NewFormItem("Status", checkResult),
		widget.NewFormItem("Security", container.NewVBox(dnsLeakCheck, blockIPv6Check, legacyCipherCheck)),
		widget.NewFormItem("Quick Connect", autoFailoverCheck),
		widget.NewFormItem("Connect Timeout (s)", timeoutEntry),
		widget.NewFormItem("Extra OpenVPN Args", extraArgsEntry),
	)

	// --- Tab 3: Network & Mirrors ---
	mirrorsEntry := widget.NewMultiLineEntry()
	mirrorsEntry.SetPlaceHolder("Optional custom VPN Gate CSV mirror URLs (one per line)")
	mirrorsEntry.SetMinRowsVisible(3)
	mirrorsEntry.SetText(strings.Join(snap.MirrorURLs, "\n"))

	proxyEntry := widget.NewEntry()
	proxyEntry.SetPlaceHolder("Optional API proxy, e.g. socks5://127.0.0.1:1080 or http://127.0.0.1:8080")
	proxyEntry.SetText(snap.ProxyURL)

	httpFallbackCheck := widget.NewCheck("Allow unencrypted HTTP fallback if HTTPS fails (less secure)", nil)
	httpFallbackCheck.SetChecked(snap.AllowHTTPFallback)

	netForm := widget.NewForm(
		widget.NewFormItem("API Mirrors", mirrorsEntry),
		widget.NewFormItem("API Proxy URL", proxyEntry),
		widget.NewFormItem("Fallback", httpFallbackCheck),
	)

	tabs := container.NewAppTabs(
		container.NewTabItem("General", container.NewVScroll(container.NewPadded(generalForm))),
		container.NewTabItem("Connection & Security", container.NewVScroll(container.NewPadded(connForm))),
		container.NewTabItem("Network & Mirrors", container.NewVScroll(container.NewPadded(netForm))),
	)

	d := dialog.NewCustomConfirm("Settings", "Save", "Cancel", tabs, func(ok bool) {
		if !ok {
			return
		}
		newTheme := themeValues[themeSelect.Selected]
		if newTheme == "" {
			newTheme = config.ThemeSystem
		}
		extra := strings.Fields(strings.TrimSpace(extraArgsEntry.Text))
		timeoutSec, err := strconv.Atoi(strings.TrimSpace(timeoutEntry.Text))
		if err != nil || timeoutSec < 5 {
			timeoutSec = 25
		}

		var mirrors []string
		for _, line := range strings.Split(mirrorsEntry.Text, "\n") {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				mirrors = append(mirrors, trimmed)
			}
		}
		proxyStr := strings.TrimSpace(proxyEntry.Text)

		err = a.cfg.Update(func(c *config.Config) {
			c.VPNCommand = strings.TrimSpace(binEntry.Text)
			c.Theme = newTheme
			c.AutoRefresh = autoRefreshCheck.Checked
			c.AutoConnect = autoConnectCheck.Checked
			c.MinimizeToTray = minimizeTrayCheck.Checked
			c.PreferredCountry = strings.TrimSpace(prefCountryEntry.Text)
			c.LegacyCiphers = legacyCipherCheck.Checked
			c.DNSLeakProtection = dnsLeakCheck.Checked
			c.BlockIPv6 = blockIPv6Check.Checked
			c.AutoFailover = autoFailoverCheck.Checked
			c.ConnectTimeoutSec = timeoutSec
			c.ExtraArgs = extra
			c.MirrorURLs = mirrors
			c.ProxyURL = proxyStr
			c.AllowHTTPFallback = httpFallbackCheck.Checked
		})
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		a.applyTheme(newTheme)
		if err := a.rebuildAPIClient(); err != nil {
			dialog.ShowError(err, a.window)
		}
	}, a.window)

	d.Resize(fyne.NewSize(660, 480))
	d.Show()
}

// showIPCheckDialog verifies the current external IP, geolocation, ISP, and tunnel routing.
func (a *App) showIPCheckDialog() {
	statusLbl := widget.NewLabelWithStyle("Checking your public IP and geolocation...", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	detailsLbl := widget.NewLabel("Contacting verification service...")
	detailsLbl.Wrapping = fyne.TextWrapWord
	progress := widget.NewProgressBarInfinite()
	progress.Start()

	content := container.NewVBox(
		statusLbl,
		progress,
		widget.NewSeparator(),
		detailsLbl,
	)

	d := dialog.NewCustom("IP & Tunnel Verification", "Close", container.NewPadded(content), a.window)
	d.Resize(fyne.NewSize(460, 240))
	d.Show()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		var info vpn.IPInfo
		var ipv6 string
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); info = vpn.FetchIPInfo(ctx) }()
		go func() { defer wg.Done(); ipv6 = vpn.FetchPublicIPv6(ctx) }()
		wg.Wait()
		st := a.connector.Status()

		fyne.Do(func() {
			progress.Stop()
			progress.Hide()

			if info.IP == "" {
				statusLbl.SetText("Unable to resolve external IP")
				detailsLbl.SetText("Check your internet connection or try again in a moment.")
				return
			}

			var b strings.Builder
			fmt.Fprintf(&b, "Public IP:  %s\n", info.IP)
			if info.Country != "" {
				loc := info.Country
				if info.City != "" {
					loc = info.City + ", " + info.Country
				}
				fmt.Fprintf(&b, "Location:   %s\n", loc)
			}
			if info.Org != "" {
				fmt.Fprintf(&b, "ISP / Org:  %s\n", info.Org)
			}

			if st.State != vpn.StateConnected || st.Server == nil {
				a.directIP = info.IP
				if ipv6 != "" {
					fmt.Fprintf(&b, "IPv6:       %s\n", ipv6)
				} else {
					b.WriteString("IPv6:       none\n")
				}
				statusLbl.SetText("Disconnected (Direct ISP Connection)")
				detailsLbl.SetText(strings.TrimSpace(b.String()))
				return
			}

			if st.LocalIP != "" {
				fmt.Fprintf(&b, "Tunnel IP:  %s\n", st.LocalIP)
			}
			fmt.Fprintf(&b, "VPN Relay:  %s (%s, %s)\n", st.Server.Hostname, st.Server.IP, st.Server.Country)

			leak := false
			switch vpn.CheckTunnel(info.IP, st.Server.IP, a.directIP) {
			case vpn.TunnelVerified:
				statusLbl.SetText("✓ Traffic is routed through the VPN relay")
			case vpn.TunnelLeaking:
				leak = true
				statusLbl.SetText("✗ Traffic is NOT going through the VPN")
				b.WriteString("\nYour public IP is the same as before connecting.\n")
			default:
				statusLbl.SetText("⚠ Connected, but the exit IP is not the relay's")
				b.WriteString("\nSome relays use a different exit address. Run IP Check while disconnected once, so LibreGate can tell your normal IP apart.\n")
			}
			if ipv6 != "" {
				fmt.Fprintf(&b, "\n✗ IPv6 leak: %s is reachable outside the tunnel.\n", ipv6)
				if !a.cfg.Snapshot().BlockIPv6 {
					b.WriteString("Turn on \"Block IPv6 while connected\" in Settings and reconnect.\n")
				}
				if !leak {
					statusLbl.SetText("✗ IPv6 traffic is leaking outside the VPN")
				}
			} else {
				b.WriteString("IPv6:       blocked (no IPv6 outside the tunnel)\n")
			}
			detailsLbl.SetText(strings.TrimSpace(b.String()))
		})
	}()
}

// showImportDialog lets the user import a local .ovpn profile into LibreGate.
func (a *App) showImportDialog() {
	openDialog := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		if reader == nil {
			return
		}
		defer reader.Close()

		data, err := io.ReadAll(io.LimitReader(reader, 2*1024*1024))
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}

		srv, dropped, err := vpn.ImportConfigBytes(reader.URI().Name(), data)
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		if err := a.store.SaveCustomServer(srv); err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		a.reloadServerList()
		msg := fmt.Sprintf("Imported %s (%s). You can now connect to it from the server list.", srv.Hostname, srv.ProtocolDisplay())
		if len(dropped) > 0 {
			msg += fmt.Sprintf("\n\nFor safety, these lines will be ignored when connecting: %s.\nCertificates and keys must be inside the profile, not in separate files.", strings.Join(dropped, ", "))
		}
		dialog.ShowInformation("Profile Imported", msg, a.window)
	}, a.window)

	openDialog.SetFilter(storage.NewExtensionFileFilter([]string{".ovpn", ".conf"}))
	openDialog.Show()
}

// showExportDialog saves a server's decoded .ovpn profile to a user-selected file.
func (a *App) showExportDialog(server vpn.Server) {
	saveDialog := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		if writer == nil {
			return
		}
		defer writer.Close()

		data, err := vpn.DecodeConfig(server)
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		if _, err := writer.Write(data); err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		dialog.ShowInformation("Exported", fmt.Sprintf("Saved OpenVPN profile for %s.", server.Hostname), a.window)
	}, a.window)

	fileName := fmt.Sprintf("libregate-%s-%s.ovpn", strings.ToLower(server.CountryCode), server.Hostname)
	saveDialog.SetFileName(fileName)
	saveDialog.SetFilter(storage.NewExtensionFileFilter([]string{".ovpn"}))
	saveDialog.Show()
}
