package gui

import (
	"context"
	"fmt"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/zrebar/LibreGate/assets"
	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/vpn"
)

const appID = "io.github.zrebar.libregate"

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
		stopTicker: make(chan struct{}),
	}
	a.fyneApp.SetIcon(a.iconRes)
	a.applyTheme(cfg.Snapshot().Theme)
	return a
}

// Run launches the LibreGate GUI window and blocks until exit.
func (a *App) Run() error {
	a.window = a.fyneApp.NewWindow("LibreGate — Open-Source VPN Client")
	a.window.SetIcon(a.iconRes)
	a.window.Resize(fyne.NewSize(1040, 1040))
	a.window.CenterOnScreen()

	a.statusBar = NewStatusBar(
		a.quickConnect,
		a.disconnectAsync,
		a.refreshAsync,
		a.showLogsDialog,
		a.showSettingsDialog,
	)

	a.serverList = NewServerListView(
		a.cfg,
		a.connectAsync,
		a.disconnectAsync,
		a.showExportDialog,
		func(ip string) {
			a.window.Clipboard().SetContent(ip)
		},
	)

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
		fyne.Do(func() {
			a.statusBar.Update(st)
			a.serverList.SetConnectionStatus(st)
			a.updateTrayMenu(st)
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

	// Gracefully disconnect any active tunnel before exiting the app.
	a.window.SetCloseIntercept(func() {
		a.shutdownAndQuit()
	})

	// 1-second UI ticker for the live connection duration timer.
	go a.runTimerLoop()

	// Load cached servers immediately, then refresh in background if configured or cache is empty.
	a.loadInitialServers()

	a.window.ShowAndRun()
	return nil
}

func (a *App) applyTheme(mode string) {
	a.fyneApp.Settings().SetTheme(newLibreTheme(mode))
	if a.statusBar != nil {
		a.statusBar.RefreshTheme()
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
	desk.SetSystemTrayIcon(a.iconRes)
	desk.SetSystemTrayMenu(a.trayMenu)
}

func (a *App) updateTrayMenu(st vpn.Status) {
	if a.trayMenu == nil {
		return
	}
	switch st.State {
	case vpn.StateConnected:
		label := "Status: Connected"
		if st.Server != nil {
			label = fmt.Sprintf("Connected: %s (%s)", st.Server.Country, st.Server.CountryCode)
		}
		a.trayStatus.Label = label
		a.trayAction.Label = "Disconnect"
	case vpn.StateConnecting, vpn.StateReconnecting:
		a.trayStatus.Label = "Status: " + st.State.String() + "..."
		a.trayAction.Label = "Cancel Connection"
	default:
		a.trayStatus.Label = "Status: Disconnected"
		a.trayAction.Label = "Quick Connect"
	}
	a.trayMenu.Refresh()
}

func (a *App) loadInitialServers() {
	cache, err := a.store.LoadCache()
	if err == nil && len(cache.Servers) > 0 {
		a.serverList.SetServers(cache.Servers, cache.FetchedAt)
	}
	snap := a.cfg.Snapshot()
	if len(cache.Servers) == 0 || (snap.AutoRefresh && time.Since(cache.FetchedAt) > 10*time.Minute) {
		a.refreshAsync()
	}
}

func (a *App) refreshAsync() {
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
			a.serverList.SetServers(cache.Servers, cache.FetchedAt)
		})
	}()
}

func (a *App) quickConnect() {
	best, ok := a.serverList.BestVisibleServer()
	if !ok {
		dialog.ShowInformation("No Servers Available", "Please click Refresh to fetch the VPN Gate server list first.", a.window)
		return
	}
	a.connectAsync(best)
}

func (a *App) connectAsync(server vpn.Server) {
	snap := a.cfg.Snapshot()
	opts := vpn.ConnectOptions{
		VPNCommand:    snap.VPNCommand,
		LegacyCiphers: snap.LegacyCiphers,
		ExtraArgs:     snap.ExtraArgs,
	}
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
