package gui

import (
	"fmt"
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/zrebar/LibreGate/internal/vpn"
)

const sparklineSamples = 18

// StatusBarCallbacks groups actions wired into the top StatusBar.
type StatusBarCallbacks struct {
	OnQuickConnect func()
	OnDisconnect   func()
	OnRefresh      func()
	OnIPCheck      func()
	OnImportOVPN   func()
	OnLogs         func()
	OnSettings     func()
}

// StatusBar renders the always-visible top VPN connection status card, live telemetry, and primary controls.
type StatusBar struct {
	root        fyne.CanvasObject
	cardBg      *canvas.Rectangle
	accentStrip *canvas.Rectangle
	statusDot   *canvas.Circle
	titleLabel  *canvas.Text
	detailLabel *widget.Label

	// Connected telemetry strip
	telemetryBox *fyne.Container
	durText      *canvas.Text
	ipText       *canvas.Text
	downText     *canvas.Text
	upText       *canvas.Text
	sparkBars    []*canvas.Rectangle
	sparkHistory []uint64

	primaryBtn  *widget.Button
	refreshBtn  *widget.Button
	ipCheckBtn  *widget.Button
	importBtn   *widget.Button
	logsBtn     *widget.Button
	settingsBtn *widget.Button
	progressBar *widget.ProgressBarInfinite

	status vpn.Status
}

func NewStatusBar(cb StatusBarCallbacks) *StatusBar {
	sb := &StatusBar{
		status:       vpn.Status{State: vpn.StateDisconnected},
		sparkHistory: make([]uint64, sparklineSamples),
	}

	sb.cardBg = canvas.NewRectangle(surfaceCardColor())
	sb.cardBg.CornerRadius = 12
	sb.cardBg.StrokeColor = surfaceBorderColor()
	sb.cardBg.StrokeWidth = 1

	sb.accentStrip = canvas.NewRectangle(stateAccentColor(vpn.StateDisconnected))
	sb.accentStrip.SetMinSize(fyne.NewSize(5, 48))
	sb.accentStrip.CornerRadius = 3

	sb.statusDot = canvas.NewCircle(stateAccentColor(vpn.StateDisconnected))
	dotBox := container.NewGridWrap(fyne.NewSize(11, 11), sb.statusDot)

	sb.titleLabel = canvas.NewText("Disconnected", primaryTextColor())
	sb.titleLabel.TextStyle = fyne.TextStyle{Bold: true}
	sb.titleLabel.TextSize = 15.5

	sb.detailLabel = widget.NewLabel("Select any server below or click Quick Connect")
	sb.detailLabel.Truncation = fyne.TextTruncateEllipsis

	// Telemetry strip (hidden while disconnected)
	sb.durText = canvas.NewText("00:00:00", primaryTextColor())
	sb.durText.TextStyle = fyne.TextStyle{Monospace: true, Bold: true}
	sb.durText.TextSize = 12.5

	sb.ipText = canvas.NewText("", mutedTextColor())
	sb.ipText.TextStyle = fyne.TextStyle{Monospace: true}
	sb.ipText.TextSize = 12.5

	sb.downText = canvas.NewText("", textColors().good)
	sb.downText.TextStyle = fyne.TextStyle{Monospace: true, Bold: true}
	sb.downText.TextSize = 12.5

	sb.upText = canvas.NewText("", textColors().info)
	sb.upText.TextStyle = fyne.TextStyle{Monospace: true, Bold: true}
	sb.upText.TextSize = 12.5

	sparkObjs := make([]fyne.CanvasObject, sparklineSamples)
	sb.sparkBars = make([]*canvas.Rectangle, sparklineSamples)
	for i := range sparklineSamples {
		bar := canvas.NewRectangle(color.NRGBA{R: 16, G: 185, B: 129, A: 170})
		bar.CornerRadius = 2
		sb.sparkBars[i] = bar
		sparkObjs[i] = bar
	}
	sparkWidget := container.New(&sparklineLayout{maxHeight: 20, barWidth: 4, gap: 2.5}, sparkObjs...)

	telemetryRow := container.NewHBox(
		sb.durText,
		widget.NewSeparator(),
		sb.ipText,
		widget.NewSeparator(),
		sb.downText,
		widget.NewSeparator(),
		sb.upText,
		layout.NewSpacer(),
		sparkWidget,
	)
	sb.telemetryBox = container.NewVBox(
		widget.NewSeparator(),
		container.NewPadded(telemetryRow),
	)
	sb.telemetryBox.Hide()

	sb.primaryBtn = widget.NewButtonWithIcon("Quick Connect", theme.LoginIcon(), func() {
		if sb.status.State.IsActive() {
			if cb.OnDisconnect != nil {
				cb.OnDisconnect()
			}
		} else {
			if cb.OnQuickConnect != nil {
				cb.OnQuickConnect()
			}
		}
	})
	sb.primaryBtn.Importance = widget.HighImportance

	sb.refreshBtn = widget.NewButtonWithIcon("Refresh", theme.ViewRefreshIcon(), cb.OnRefresh)
	sb.ipCheckBtn = widget.NewButtonWithIcon("IP Check", theme.SearchIcon(), cb.OnIPCheck)
	sb.ipCheckBtn.Importance = widget.LowImportance
	sb.importBtn = widget.NewButtonWithIcon("Import", theme.FolderOpenIcon(), cb.OnImportOVPN)
	sb.importBtn.Importance = widget.LowImportance
	sb.logsBtn = widget.NewButtonWithIcon("Logs", theme.DocumentIcon(), cb.OnLogs)
	sb.logsBtn.Importance = widget.LowImportance
	sb.settingsBtn = widget.NewButtonWithIcon("", theme.SettingsIcon(), cb.OnSettings)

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
	)

	actions := container.NewHBox(
		sb.primaryBtn,
		widget.NewSeparator(),
		sb.refreshBtn,
		sb.ipCheckBtn,
		sb.importBtn,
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
		sb.telemetryBox,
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
	sb.cardBg.StrokeColor = surfaceBorderColor()
	sb.cardBg.Refresh()
	sb.titleLabel.Color = primaryTextColor()
	sb.titleLabel.Refresh()
	sb.durText.Color = primaryTextColor()
	sb.durText.Refresh()
	sb.ipText.Color = mutedTextColor()
	sb.ipText.Refresh()
	sb.downText.Color = textColors().good
	sb.downText.Refresh()
	sb.upText.Color = textColors().info
	sb.upText.Refresh()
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
	prevState := sb.status.State
	sb.status = st
	accent := stateAccentColor(st.State)
	sb.accentStrip.FillColor = accent
	sb.accentStrip.Refresh()
	sb.statusDot.FillColor = accent
	sb.statusDot.Refresh()

	if prevState != vpn.StateConnected && st.State == vpn.StateConnected {
		for i := range sb.sparkHistory {
			sb.sparkHistory[i] = 0
		}
	}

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
		if st.Warning != "" {
			detail = "⚠ " + st.Warning + "  •  " + detail
		}
		sb.titleLabel.Text = title
		sb.titleLabel.Refresh()
		sb.detailLabel.SetText(detail)

		sb.pushSparkSample(st.SpeedIn + st.SpeedOut)
		sb.updateConnectedMetrics(st)
		sb.telemetryBox.Show()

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
			sb.titleLabel.Text = fmt.Sprintf("%s to %s (%s)...", prefix, st.Server.Country, st.Server.Hostname)
		} else {
			sb.titleLabel.Text = prefix + "..."
		}
		sb.titleLabel.Refresh()
		if st.Detail != "" {
			sb.detailLabel.SetText(st.Detail)
		} else {
			sb.detailLabel.SetText("Negotiating secure tunnel...")
		}
		sb.telemetryBox.Hide()

		sb.primaryBtn.SetText("Cancel")
		sb.primaryBtn.SetIcon(theme.CancelIcon())
		sb.primaryBtn.Importance = widget.DangerImportance
		sb.primaryBtn.Enable()
		sb.primaryBtn.Refresh()

	case vpn.StateDisconnecting:
		sb.progressBar.Show()
		sb.progressBar.Start()
		sb.titleLabel.Text = "Disconnecting..."
		sb.titleLabel.Refresh()
		sb.detailLabel.SetText("Closing OpenVPN tunnel and restoring routes...")
		sb.telemetryBox.Hide()

		sb.primaryBtn.SetText("Disconnecting...")
		sb.primaryBtn.Importance = widget.DangerImportance
		sb.primaryBtn.Disable()
		sb.primaryBtn.Refresh()

	case vpn.StateError:
		sb.progressBar.Stop()
		sb.progressBar.Hide()
		sb.titleLabel.Text = "Connection Failed"
		if st.Dropped {
			sb.titleLabel.Text = "Connection lost, traffic is no longer protected"
		}
		sb.titleLabel.Refresh()
		if st.LastError != "" {
			sb.detailLabel.SetText(st.LastError)
		} else {
			sb.detailLabel.SetText("Unable to establish VPN connection. Check Logs for details.")
		}
		sb.telemetryBox.Hide()

		sb.primaryBtn.SetText("Quick Connect")
		sb.primaryBtn.SetIcon(theme.LoginIcon())
		sb.primaryBtn.Importance = widget.HighImportance
		sb.primaryBtn.Enable()
		sb.primaryBtn.Refresh()

	default: // StateDisconnected
		sb.progressBar.Stop()
		sb.progressBar.Hide()
		sb.titleLabel.Text = "Disconnected"
		sb.titleLabel.Refresh()
		if st.Detail != "" {
			sb.detailLabel.SetText(st.Detail)
		} else {
			sb.detailLabel.SetText("Pick a server, or use Quick Connect.")
		}
		sb.telemetryBox.Hide()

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

func (sb *StatusBar) pushSparkSample(bytesPerSec uint64) {
	copy(sb.sparkHistory, sb.sparkHistory[1:])
	sb.sparkHistory[len(sb.sparkHistory)-1] = bytesPerSec

	var peak uint64 = 10 * 1024 // 10 KB/s floor for visual smoothness
	for _, v := range sb.sparkHistory {
		if v > peak {
			peak = v
		}
	}
	for i, bar := range sb.sparkBars {
		ratio := float32(sb.sparkHistory[i]) / float32(peak)
		if ratio > 1 {
			ratio = 1
		}
		h := 3 + ratio*17
		bar.SetMinSize(fyne.NewSize(3.5, h))
		alpha := uint8(95 + ratio*155)
		bar.FillColor = color.NRGBA{R: 16, G: 185, B: 129, A: alpha}
		bar.Refresh()
	}
	sb.telemetryBox.Refresh()
}

func (sb *StatusBar) updateConnectedMetrics(st vpn.Status) {
	dur := "00:00:00"
	if !st.ConnectedAt.IsZero() {
		dur = vpn.FormatDuration(time.Since(st.ConnectedAt))
	}
	sb.durText.Text = dur
	sb.durText.Refresh()

	if st.PublicIP != "" {
		sb.ipText.Text = "Public IP: " + st.PublicIP
	} else if st.LocalIP != "" {
		sb.ipText.Text = "Tunnel IP: " + st.LocalIP
	} else {
		sb.ipText.Text = "Resolving IP..."
	}
	sb.ipText.Refresh()

	sb.downText.Text = fmt.Sprintf("↓ %s (%s)", vpn.FormatBytes(st.BytesIn), vpn.FormatRate(st.SpeedIn))
	sb.downText.Refresh()

	sb.upText.Text = fmt.Sprintf("↑ %s (%s)", vpn.FormatBytes(st.BytesOut), vpn.FormatRate(st.SpeedOut))
	sb.upText.Refresh()
}

// sparklineLayout arranges vertical sparkline bars bottom-aligned.
type sparklineLayout struct {
	maxHeight float32
	barWidth  float32
	gap       float32
}

func (l *sparklineLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) == 0 {
		return fyne.NewSize(0, l.maxHeight)
	}
	w := float32(len(objects))*l.barWidth + float32(len(objects)-1)*l.gap
	return fyne.NewSize(w, l.maxHeight)
}

func (l *sparklineLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	x := float32(0)
	baseY := size.Height
	for _, obj := range objects {
		h := obj.MinSize().Height
		if h > size.Height {
			h = size.Height
		}
		if h < 3 {
			h = 3
		}
		obj.Resize(fyne.NewSize(l.barWidth, h))
		obj.Move(fyne.NewPos(x, baseY-h))
		x += l.barWidth + l.gap
	}
}
