package gui

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/zrebar/LibreGate/internal/vpn"
)

// StatusBar renders the always-visible top VPN connection status card and primary controls.
type StatusBar struct {
	root         fyne.CanvasObject
	cardBg       *canvas.Rectangle
	accentStrip  *canvas.Rectangle
	statusDot    *canvas.Circle
	titleLabel   *widget.Label
	detailLabel  *widget.Label
	metricsLabel *widget.Label
	primaryBtn   *widget.Button
	refreshBtn   *widget.Button
	logsBtn      *widget.Button
	settingsBtn  *widget.Button
	progressBar  *widget.ProgressBarInfinite

	status         vpn.Status
	onQuickConnect func()
	onDisconnect   func()
}

func NewStatusBar(onQuickConnect, onDisconnect, onRefresh, onLogs, onSettings func()) *StatusBar {
	sb := &StatusBar{
		status:         vpn.Status{State: vpn.StateDisconnected},
		onQuickConnect: onQuickConnect,
		onDisconnect:   onDisconnect,
	}

	sb.cardBg = canvas.NewRectangle(surfaceCardColor())
	sb.cardBg.CornerRadius = 10

	sb.accentStrip = canvas.NewRectangle(stateAccentColor(vpn.StateDisconnected))
	sb.accentStrip.SetMinSize(fyne.NewSize(5, 58))
	sb.accentStrip.CornerRadius = 3

	sb.statusDot = canvas.NewCircle(stateAccentColor(vpn.StateDisconnected))
	dotBox := container.NewGridWrap(fyne.NewSize(12, 12), sb.statusDot)

	sb.titleLabel = widget.NewLabelWithStyle("Disconnected", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	sb.detailLabel = widget.NewLabel("Select any server below or click Quick Connect")
	sb.detailLabel.Truncation = fyne.TextTruncateEllipsis

	sb.metricsLabel = widget.NewLabel("")
	sb.metricsLabel.TextStyle = fyne.TextStyle{Monospace: true}
	sb.metricsLabel.Hide()

	sb.primaryBtn = widget.NewButtonWithIcon("Quick Connect", theme.LoginIcon(), func() {
		if sb.status.State.IsActive() {
			onDisconnect()
		} else {
			onQuickConnect()
		}
	})
	sb.primaryBtn.Importance = widget.HighImportance

	sb.refreshBtn = widget.NewButtonWithIcon("Refresh", theme.ViewRefreshIcon(), onRefresh)
	sb.logsBtn = widget.NewButtonWithIcon("Logs", theme.DocumentIcon(), onLogs)
	sb.settingsBtn = widget.NewButtonWithIcon("", theme.SettingsIcon(), onSettings)

	sb.progressBar = widget.NewProgressBarInfinite()
	sb.progressBar.Stop()
	sb.progressBar.Hide()

	titleRow := container.NewHBox(
		container.NewCenter(dotBox),
		sb.titleLabel,
	)

	infoCol := container.NewVBox(
		titleRow,
		sb.detailLabel,
		sb.metricsLabel,
	)

	actions := container.NewHBox(
		sb.primaryBtn,
		widget.NewSeparator(),
		sb.refreshBtn,
		sb.logsBtn,
		sb.settingsBtn,
	)

	headerRow := container.NewBorder(
		nil,
		nil,
		container.NewHBox(sb.accentStrip, layout.NewSpacer()),
		container.NewCenter(actions),
		infoCol,
	)

	cardContent := container.NewVBox(
		container.NewPadded(headerRow),
		sb.progressBar,
	)

	sb.root = container.NewPadded(container.NewStack(sb.cardBg, cardContent))
	return sb
}

func (sb *StatusBar) Object() fyne.CanvasObject {
	return sb.root
}

func (sb *StatusBar) RefreshTheme() {
	sb.cardBg.FillColor = surfaceCardColor()
	sb.cardBg.Refresh()
}

func (sb *StatusBar) SetRefreshing(busy bool) {
	if busy {
		sb.refreshBtn.Disable()
		sb.refreshBtn.SetText("Refreshing...")
	} else {
		sb.refreshBtn.Enable()
		sb.refreshBtn.SetText("Refresh")
	}
}

// Update renders a new connection status snapshot. Must be called on the Fyne UI thread.
func (sb *StatusBar) Update(st vpn.Status) {
	sb.status = st
	accent := stateAccentColor(st.State)
	sb.accentStrip.FillColor = accent
	sb.accentStrip.Refresh()
	sb.statusDot.FillColor = accent
	sb.statusDot.Refresh()

	switch st.State {
	case vpn.StateConnected:
		sb.progressBar.Stop()
		sb.progressBar.Hide()

		title := "Connected"
		detail := "Encrypted VPN tunnel active"
		if st.Server != nil {
			title = fmt.Sprintf("Connected — %s (%s)", st.Server.Country, st.Server.CountryCode)
			detail = fmt.Sprintf("%s  •  %s  •  %s", st.Server.Hostname, st.Server.IP, st.Server.ProtocolDisplay())
		}
		sb.titleLabel.SetText(title)
		sb.detailLabel.SetText(detail)
		sb.updateConnectedMetrics(st)
		sb.metricsLabel.Show()

		sb.primaryBtn.SetText("Disconnect")
		sb.primaryBtn.SetIcon(theme.CancelIcon())
		sb.primaryBtn.Importance = widget.DangerImportance
		sb.primaryBtn.Enable()
		sb.primaryBtn.Refresh()

	case vpn.StateConnecting, vpn.StateReconnecting:
		sb.progressBar.Show()
		sb.progressBar.Start()

		prefix := "Connecting"
		if st.State == vpn.StateReconnecting {
			prefix = "Reconnecting"
		}
		if st.Server != nil {
			sb.titleLabel.SetText(fmt.Sprintf("%s to %s (%s)...", prefix, st.Server.Country, st.Server.Hostname))
		} else {
			sb.titleLabel.SetText(prefix + "...")
		}
		if st.Detail != "" {
			sb.detailLabel.SetText(st.Detail)
		} else {
			sb.detailLabel.SetText("Negotiating secure tunnel...")
		}
		sb.metricsLabel.Hide()

		sb.primaryBtn.SetText("Cancel")
		sb.primaryBtn.SetIcon(theme.CancelIcon())
		sb.primaryBtn.Importance = widget.DangerImportance
		sb.primaryBtn.Enable()
		sb.primaryBtn.Refresh()

	case vpn.StateDisconnecting:
		sb.progressBar.Show()
		sb.progressBar.Start()
		sb.titleLabel.SetText("Disconnecting...")
		sb.detailLabel.SetText("Closing OpenVPN tunnel and restoring routes...")
		sb.metricsLabel.Hide()

		sb.primaryBtn.SetText("Disconnecting...")
		sb.primaryBtn.Importance = widget.DangerImportance
		sb.primaryBtn.Disable()
		sb.primaryBtn.Refresh()

	case vpn.StateError:
		sb.progressBar.Stop()
		sb.progressBar.Hide()
		sb.titleLabel.SetText("Connection Failed")
		if st.LastError != "" {
			sb.detailLabel.SetText(st.LastError)
		} else {
			sb.detailLabel.SetText("Unable to establish VPN connection. Check Logs for details.")
		}
		sb.metricsLabel.Hide()

		sb.primaryBtn.SetText("Quick Connect")
		sb.primaryBtn.SetIcon(theme.LoginIcon())
		sb.primaryBtn.Importance = widget.HighImportance
		sb.primaryBtn.Enable()
		sb.primaryBtn.Refresh()

	default: // StateDisconnected
		sb.progressBar.Stop()
		sb.progressBar.Hide()
		sb.titleLabel.SetText("Disconnected")
		if st.Detail != "" {
			sb.detailLabel.SetText(st.Detail)
		} else {
			sb.detailLabel.SetText("Select a server below or click Quick Connect to protect your traffic")
		}
		sb.metricsLabel.Hide()

		sb.primaryBtn.SetText("Quick Connect")
		sb.primaryBtn.SetIcon(theme.LoginIcon())
		sb.primaryBtn.Importance = widget.HighImportance
		sb.primaryBtn.Enable()
		sb.primaryBtn.Refresh()
	}
}

// Tick updates the live session duration while connected. Must be called on the Fyne UI thread.
func (sb *StatusBar) Tick() {
	if sb.status.State != vpn.StateConnected {
		return
	}
	sb.updateConnectedMetrics(sb.status)
}

func (sb *StatusBar) updateConnectedMetrics(st vpn.Status) {
	dur := "00:00:00"
	if !st.ConnectedAt.IsZero() {
		dur = vpn.FormatDuration(time.Since(st.ConnectedAt))
	}

	ipPart := ""
	if st.PublicIP != "" {
		ipPart = fmt.Sprintf("  |  Public IP: %s", st.PublicIP)
	} else if st.LocalIP != "" {
		ipPart = fmt.Sprintf("  |  Tunnel IP: %s", st.LocalIP)
	}

	trafficPart := fmt.Sprintf("  |  ↓ %s (%s)  ↑ %s (%s)",
		vpn.FormatBytes(st.BytesIn), vpn.FormatRate(st.SpeedIn),
		vpn.FormatBytes(st.BytesOut), vpn.FormatRate(st.SpeedOut),
	)

	sb.metricsLabel.SetText("Time: " + dur + ipPart + trafficPart)
}
