package gui

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/zrebar/LibreGate/assets"
	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/vpn"
	"github.com/zrebar/LibreGate/pkg/vpngate"
)

const appID = "io.github.zrebar.libregate"

// windowTitle doubles as the X11 WM_CLASS, which desktops use to find the
// launcher (and its icon). Keep it ASCII and equal to StartupWMClass in
// packaging/linux/io.github.zrebar.libregate.desktop.
const windowTitle = "LibreGate"

// App orchestrates the LibreGate desktop window, system tray, and VPN lifecycle.
type App struct {
	cfg       *config.Config
	store     *vpn.Store
	connector *vpn.Connector
	version   string

	fyneApp    fyne.App
	window     fyne.Window
	statusBar  *StatusBar
	serverList *ServerListView
	iconRes    fyne.Resource
	trayIcons  *trayIconSet
	hasTray    bool

	cachedServers []vpn.Server
	cachedAt      time.Time
	// directIP is the public IP last seen by IP Check while disconnected (UI thread only).
	directIP string
	// notifiedDrop avoids repeating the "connection lost" notification (UI thread only).
	notifiedDrop bool
	// trayIconShown is the tray icon last set (UI thread only).
	trayIconShown fyne.Resource

	// recordedKey is the server already saved to the recent list for the
	// current connection, so traffic updates don't rewrite config.json.
	recentMu    sync.Mutex
	recordedKey string

	probeMu     sync.Mutex
	probeCancel context.CancelFunc

	trayMenu    *fyne.Menu
	trayStatus  *fyne.MenuItem
	trayAction  *fyne.MenuItem
	logMu       sync.RWMutex
	activeLogCb func(vpn.LogEntry)
	stopTicker  chan struct{}
	closingOnce sync.Once
}

// NewApp constructs the LibreGate GUI application.
func NewApp(cfg *config.Config, store *vpn.Store, connector *vpn.Connector, version string) *App {
	a := &App{
		cfg:        cfg,
		store:      store,
		connector:  connector,
		version:    version,
		fyneApp:    app.NewWithID(appID),
		iconRes:    fyne.NewStaticResource("icon.png", assets.IconPNG),
		trayIcons:  newTrayIconSet(assets.TrayIconPNG),
		stopTicker: make(chan struct{}),
	}
	a.fyneApp.SetIcon(a.iconRes)
	a.applyTheme(cfg.Snapshot().Theme)
	return a
}

// Run launches the LibreGate GUI window and blocks until exit.
func (a *App) Run() error {
	vpn.CleanupStaleRuntimeFiles()

	snap := a.cfg.Snapshot()
	a.window = a.fyneApp.NewWindow(windowTitle)
	a.window.SetIcon(a.iconRes)
	a.window.Resize(fyne.NewSize(snap.WindowWidth, snap.WindowHeight))
	a.window.CenterOnScreen()

	a.statusBar = NewStatusBar(StatusBarCallbacks{
		OnQuickConnect: a.quickConnect,
		OnDisconnect:   a.disconnectAsync,
		OnRefresh:      a.refreshAsync,
		OnIPCheck:      a.showIPCheckDialog,
		OnImportOVPN:   a.showImportDialog,
		OnLogs:         a.showLogsDialog,
		OnSettings:     a.showSettingsDialog,
	})

	a.serverList = NewServerListView(a.cfg, ServerListCallbacks{
		OnConnect:      a.connectAsync,
		OnDisconnect:   a.disconnectAsync,
		OnExport:       a.showExportDialog,
		OnDeleteCustom: a.deleteCustomServer,
		OnCopyIP: func(ip string) {
			a.window.Clipboard().SetContent(ip)
		},
		OnProbePing: a.probePingAsync,
	})

	content := container.NewBorder(
		a.statusBar.Object(),
		nil,
		nil,
		nil,
		a.serverList.Object(),
	)
	a.window.SetContent(content)

	// Wire connector callbacks cleanly onto the Fyne UI thread.
	a.connector.SetStatusHandler(func(st vpn.Status) {
		if a.firstConnectedUpdate(st) {
			a.cfg.AddRecent(st.Server.Key())
			_ = a.cfg.Save()
		}
		fyne.Do(func() {
			a.statusBar.Update(st)
			a.serverList.SetConnectionStatus(st)
			a.updateTrayMenu(st)
			a.notifyIfDropped(st)
		})
	})

	a.connector.SetLogHandler(func(entry vpn.LogEntry) {
		a.logMu.RLock()
		cb := a.activeLogCb
		a.logMu.RUnlock()
		if cb != nil {
			cb(entry)
		}
	})

	// Setup system tray if the platform desktop driver supports it.
	a.setupSystemTray()

	// Respect MinimizeToTray when closing the window; otherwise disconnect cleanly and quit.
	a.window.SetCloseIntercept(func() {
		a.saveWindowGeometry()
		if a.hasTray && a.cfg.Snapshot().MinimizeToTray {
			a.window.Hide()
			return
		}
		a.shutdownAndQuit()
	})

	// 1-second UI ticker for the live connection duration timer.
	go a.runTimerLoop()

	// Load cached + custom servers immediately, then refresh in background if configured or cache is empty.
	a.loadInitialServers()

	a.window.ShowAndRun()
	return nil
}

func (a *App) saveWindowGeometry() {
	if a.window == nil {
		return
	}
	sz := a.window.Canvas().Size()
	if sz.Width >= 720 && sz.Height >= 480 {
		_ = a.cfg.Update(func(c *config.Config) {
			c.WindowWidth = sz.Width
			c.WindowHeight = sz.Height
		})
	}
}

func (a *App) rebuildAPIClient() error {
	snap := a.cfg.Snapshot()
	client, err := vpngate.NewClientWithOptions(vpngate.ClientOptions{
		MirrorURLs:        snap.MirrorURLs,
		AllowHTTPFallback: snap.AllowHTTPFallback,
		ProxyURL:          snap.ProxyURL,
	})
	if err != nil {
		return err
	}
	a.store.SetClient(client)
	return nil
}

func (a *App) applyTheme(mode string) {
	a.fyneApp.Settings().SetTheme(newLibreTheme(mode))
	if a.statusBar != nil {
		a.statusBar.RefreshTheme()
	}
	if a.serverList != nil {
		a.serverList.RefreshTheme()
	}
}

func (a *App) setActiveLogView(cb func(vpn.LogEntry)) {
	a.logMu.Lock()
	a.activeLogCb = cb
	a.logMu.Unlock()
}

func (a *App) setupSystemTray() {
	desk, ok := a.fyneApp.(desktop.App)
	if !ok {
		return
	}
	a.hasTray = true
	a.trayStatus = fyne.NewMenuItem("Status: Disconnected", nil)
	a.trayStatus.Disabled = true

	a.trayAction = fyne.NewMenuItem("Quick Connect", func() {
		if a.connector.Status().State.IsActive() {
			a.disconnectAsync()
		} else {
			a.quickConnect()
		}
	})

	showItem := fyne.NewMenuItem("Show LibreGate", func() {
		a.window.Show()
		a.window.RequestFocus()
	})

	quitItem := fyne.NewMenuItem("Quit", func() {
		a.shutdownAndQuit()
	})

	a.trayMenu = fyne.NewMenu("LibreGate",
		a.trayStatus,
		a.trayAction,
		fyne.NewMenuItemSeparator(),
		showItem,
		quitItem,
	)
	a.trayIconShown = a.trayIcons.forState(vpn.StateDisconnected)
	desk.SetSystemTrayIcon(a.trayIconShown)
	desk.SetSystemTrayMenu(a.trayMenu)
}

func (a *App) updateTrayMenu(st vpn.Status) {
	if a.trayMenu == nil {
		return
	}
	// Status updates arrive every second while connected; only touch the
	// tray when what it shows changes.
	if desk, ok := a.fyneApp.(desktop.App); ok {
		if icon := a.trayIcons.forState(st.State); icon != nil && icon != a.trayIconShown {
			a.trayIconShown = icon
			desk.SetSystemTrayIcon(icon)
		}
	}
	prevStatus, prevAction := a.trayStatus.Label, a.trayAction.Label
	switch st.State {
	case vpn.StateConnected:
		label := "Status: Connected"
		if st.Server != nil {
			label = fmt.Sprintf("Connected: %s (%s)", st.Server.Country, st.Server.CountryCode)
			if st.PublicIP != "" {
				label += " • " + st.PublicIP
			}
		}
		a.trayStatus.Label = label
		a.trayAction.Label = "Disconnect"
	case vpn.StateConnecting, vpn.StateReconnecting:
		a.trayStatus.Label = "Status: " + st.State.String() + "..."
		a.trayAction.Label = "Cancel Connection"
	case vpn.StateError:
		a.trayStatus.Label = "Status: Connection Failed"
		a.trayAction.Label = "Quick Connect"
	default:
		a.trayStatus.Label = "Status: Disconnected"
		a.trayAction.Label = "Quick Connect"
	}
	if a.trayStatus.Label != prevStatus || a.trayAction.Label != prevAction {
		a.trayMenu.Refresh()
	}
}

// firstConnectedUpdate reports whether st is the first Connected status of a
// connection. It is called from the connector's goroutines.
func (a *App) firstConnectedUpdate(st vpn.Status) bool {
	a.recentMu.Lock()
	defer a.recentMu.Unlock()
	if st.State != vpn.StateConnected || st.Server == nil {
		a.recordedKey = ""
		return false
	}
	if key := st.Server.Key(); key != a.recordedKey {
		a.recordedKey = key
		return true
	}
	return false
}

// notifyIfDropped sends a desktop notification when an established tunnel ends on its own,
// because traffic is then no longer protected and the window may be hidden in the tray.
func (a *App) notifyIfDropped(st vpn.Status) {
	if !st.Dropped {
		a.notifiedDrop = false
		return
	}
	if a.notifiedDrop {
		return
	}
	a.notifiedDrop = true
	where := "the VPN relay"
	if st.Server != nil {
		where = fmt.Sprintf("%s (%s)", st.Server.Hostname, st.Server.Country)
	}
	a.fyneApp.SendNotification(fyne.NewNotification("VPN connection lost",
		fmt.Sprintf("The connection to %s ended. Your traffic is no longer protected.", where)))
}

func (a *App) mergedServers(remote []vpn.Server) []vpn.Server {
	custom, _ := a.store.LoadCustomServers()
	if len(custom) == 0 {
		return remote
	}
	out := make([]vpn.Server, 0, len(custom)+len(remote))
	out = append(out, custom...)
	out = append(out, remote...)
	return out
}

func (a *App) reloadServerList() {
	a.serverList.SetServers(a.mergedServers(a.cachedServers), a.cachedAt)
}

func (a *App) deleteCustomServer(srv vpn.Server) {
	confirm := dialog.NewConfirm("Delete Imported Profile",
		fmt.Sprintf("Delete imported profile %q? This can't be undone.", srv.Hostname),
		func(ok bool) {
			if !ok {
				return
			}
			if err := a.store.DeleteCustomServer(srv.Key()); err != nil {
				dialog.ShowError(err, a.window)
				return
			}
			a.serverList.ClearSelection(srv.Key())
			a.reloadServerList()
		}, a.window)
	confirm.SetConfirmText("Delete")
	confirm.SetConfirmImportance(widget.DangerImportance)
	confirm.SetDismissText("Cancel")
	confirm.Show()
}

func (a *App) loadInitialServers() {
	cache, err := a.store.LoadCache()
	if err == nil && len(cache.Servers) > 0 {
		a.cachedServers = cache.Servers
		a.cachedAt = cache.FetchedAt
		a.reloadServerList()
	} else {
		a.reloadServerList()
	}

	snap := a.cfg.Snapshot()
	if len(cache.Servers) == 0 || (snap.AutoRefresh && time.Since(cache.FetchedAt) > 10*time.Minute) {
		a.refreshAndMaybeAutoConnect(snap.AutoConnect)
	} else if snap.AutoConnect && len(cache.Servers) > 0 {
		a.quickConnect()
	}
}

func (a *App) refreshAsync() {
	a.refreshAndMaybeAutoConnect(false)
}

func (a *App) refreshAndMaybeAutoConnect(autoConnect bool) {
	fyne.Do(func() {
		a.statusBar.SetRefreshing(true)
		a.serverList.SetStatusText("Fetching servers from VPN Gate...")
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()

		cache, err := a.store.Fetch(ctx)
		fyne.Do(func() {
			a.statusBar.SetRefreshing(false)
			if err != nil {
				a.serverList.SetStatusText("Refresh failed")
				dialog.ShowError(err, a.window)
				return
			}
			a.cachedServers = cache.Servers
			a.cachedAt = cache.FetchedAt
			a.reloadServerList()
			if autoConnect && !a.connector.Status().State.IsActive() {
				a.quickConnect()
			}
		})
	}()
}

func (a *App) probePingAsync(targets []vpn.Server) {
	a.probeMu.Lock()
	if a.probeCancel != nil {
		a.probeCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.probeCancel = cancel
	a.probeMu.Unlock()

	total := len(targets)
	var doneCount atomic.Int32

	fyne.Do(func() {
		a.serverList.SetProbing(true, fmt.Sprintf("0/%d", total))
	})

	go func() {
		defer cancel()
		vpn.ProbeLatencies(ctx, targets, 16, func(key string, ms int) {
			n := int(doneCount.Add(1))
			fyne.Do(func() {
				a.serverList.UpdateLocalPing(key, ms)
				a.serverList.SetProbing(true, fmt.Sprintf("%d/%d", n, total))
			})
		})
		fyne.Do(func() {
			a.serverList.ProbeFinished()
		})
	}()
}

func (a *App) connectOptionsFromConfig(snap config.Settings) vpn.ConnectOptions {
	return vpn.ConnectOptions{
		VPNCommand:        snap.VPNCommand,
		LegacyCiphers:     snap.LegacyCiphers,
		DNSLeakProtection: snap.DNSLeakProtection,
		BlockIPv6:         snap.BlockIPv6,
		ConnectTimeout:    time.Duration(snap.ConnectTimeoutSec) * time.Second,
		ExtraArgs:         snap.ExtraArgs,
	}
}

func (a *App) quickConnect() {
	snap := a.cfg.Snapshot()
	candidates := a.serverList.QuickConnectCandidates(snap.PreferredCountry)
	if len(candidates) == 0 {
		dialog.ShowInformation("No Servers Available", "Please click Refresh to fetch the VPN Gate server list first.", a.window)
		return
	}

	// Filters that match nothing would otherwise send the user to the best
	// server anywhere, possibly a country they meant to avoid: ask first.
	if a.serverList.FiltersMatchNothing() {
		confirm := dialog.NewConfirm("No Servers Match Your Filters",
			"No servers match your current search or filters.\n\nConnect to the best server from any country instead?",
			func(ok bool) {
				if ok {
					a.startQuickConnect(snap, candidates)
				}
			}, a.window)
		confirm.SetConfirmText("Connect anyway")
		confirm.SetDismissText("Cancel")
		a.window.Show() // Quick Connect can come from the tray while the window is hidden
		confirm.Show()
		return
	}
	a.startQuickConnect(snap, candidates)
}

func (a *App) startQuickConnect(snap config.Settings, candidates []vpn.Server) {
	opts := a.connectOptionsFromConfig(snap)
	if !snap.AutoFailover || len(candidates) == 1 {
		a.connectAsync(candidates[0])
		return
	}

	go func() {
		if err := a.connector.ConnectWithFailover(context.Background(), candidates, opts); err != nil && !errors.Is(err, vpn.ErrCancelled) {
			fyne.Do(func() {
				dialog.ShowError(err, a.window)
			})
		}
	}()
}

func (a *App) connectAsync(server vpn.Server) {
	opts := a.connectOptionsFromConfig(a.cfg.Snapshot())
	go func() {
		if err := a.connector.Connect(server, opts); err != nil {
			fyne.Do(func() {
				dialog.ShowError(err, a.window)
			})
		}
	}()
}

func (a *App) disconnectAsync() {
	go func() {
		_ = a.connector.Disconnect()
	}()
}

func (a *App) runTimerLoop() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			fyne.Do(func() {
				a.statusBar.Tick()
			})
		case <-a.stopTicker:
			return
		}
	}
}

func (a *App) shutdownAndQuit() {
	a.closingOnce.Do(func() {
		a.saveWindowGeometry()
		a.probeMu.Lock()
		if a.probeCancel != nil {
			a.probeCancel()
		}
		a.probeMu.Unlock()

		close(a.stopTicker)
		if a.connector.Status().State.IsActive() {
			go func() {
				_ = a.connector.Disconnect()
				fyne.Do(func() {
					a.fyneApp.Quit()
				})
			}()
			return
		}
		a.fyneApp.Quit()
	})
}
