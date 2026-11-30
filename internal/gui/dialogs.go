package gui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/vpn"
)

// showLogsDialog opens a live-updating OpenVPN log viewer dialog.
func (a *App) showLogsDialog() {
	logEntry := widget.NewMultiLineEntry()
	logEntry.TextStyle = fyne.TextStyle{Monospace: true}
	logEntry.Wrapping = fyne.TextWrapWord

	formatLogs := func(entries []vpn.LogEntry) string {
		var b strings.Builder
		for _, e := range entries {
			fmt.Fprintf(&b, "[%s] %-5s %s\n", e.Time.Format("15:04:05"), e.Level, e.Message)
		}
		if b.Len() == 0 {
			return "No OpenVPN log entries yet. Connect to a server to stream live logs."
		}
		return b.String()
	}

	logEntry.SetText(formatLogs(a.connector.Logs()))

	// Subscribe to live log updates while dialog is open.
	a.setActiveLogView(func(entry vpn.LogEntry) {
		fyne.Do(func() {
			logEntry.SetText(formatLogs(a.connector.Logs()))
		})
	})

	copyBtn := widget.NewButtonWithIcon("Copy Logs", theme.ContentCopyIcon(), func() {
		a.window.Clipboard().SetContent(logEntry.Text)
	})
	clearBtn := widget.NewButtonWithIcon("Clear", theme.DeleteIcon(), func() {
		a.connector.ClearLogs()
		logEntry.SetText(formatLogs(nil))
	})

	scroll := container.NewVScroll(logEntry)
	scroll.SetMinSize(fyne.NewSize(700, 400))

	content := container.NewBorder(
		nil,
		container.NewHBox(copyBtn, clearBtn),
		nil,
		nil,
		scroll,
	)

	d := dialog.NewCustom("OpenVPN Connection Logs", "Close", content, a.window)
	d.SetOnClosed(func() {
		a.setActiveLogView(nil)
	})
	d.Resize(fyne.NewSize(740, 480))
	d.Show()
}

// showSettingsDialog opens the application preferences and OpenVPN diagnostics dialog.
func (a *App) showSettingsDialog() {
	snap := a.cfg.Snapshot()

	binEntry := widget.NewEntry()
	binEntry.SetPlaceHolder("Auto-detect (recommended)")
	binEntry.SetText(snap.VPNCommand)

	checkResult := widget.NewLabel("")
	checkResult.Wrapping = fyne.TextWrapWord

	runCheck := func(path string) {
		bin, ver, err := vpn.CheckOpenVPN(path)
		if err != nil {
			checkResult.SetText("⚠ " + err.Error())
		} else {
			checkResult.SetText(fmt.Sprintf("✓ Detected: %s\n%s", bin, ver))
		}
	}
	runCheck(snap.VPNCommand)

	testBtn := widget.NewButton("Test OpenVPN", func() {
		runCheck(strings.TrimSpace(binEntry.Text))
	})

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

	legacyCipherCheck := widget.NewCheck("Enable legacy cipher compatibility (recommended for VPN Gate + OpenVPN 2.5+)", nil)
	legacyCipherCheck.SetChecked(snap.LegacyCiphers)

	extraArgsEntry := widget.NewEntry()
	extraArgsEntry.SetPlaceHolder("Optional space-separated flags, e.g. --verb 4")
	extraArgsEntry.SetText(strings.Join(snap.ExtraArgs, " "))

	cfgPathLabel := widget.NewLabel(a.cfg.Path())
	cfgPathLabel.Truncation = fyne.TextTruncateEllipsis

	form := widget.NewForm(
		widget.NewFormItem("OpenVPN Binary", container.NewBorder(nil, nil, nil, testBtn, binEntry)),
		widget.NewFormItem("Status", checkResult),
		widget.NewFormItem("Appearance", themeSelect),
		widget.NewFormItem("Startup", autoRefreshCheck),
		widget.NewFormItem("Compatibility", legacyCipherCheck),
		widget.NewFormItem("Extra OpenVPN Args", extraArgsEntry),
		widget.NewFormItem("Config File", cfgPathLabel),
	)

	d := dialog.NewCustomConfirm("Settings", "Save", "Cancel", container.NewPadded(form), func(ok bool) {
		if !ok {
			return
		}
		newTheme := themeValues[themeSelect.Selected]
		if newTheme == "" {
			newTheme = config.ThemeSystem
		}
		extra := strings.Fields(strings.TrimSpace(extraArgsEntry.Text))

		err := a.cfg.Update(func(c *config.Config) {
			c.VPNCommand = strings.TrimSpace(binEntry.Text)
			c.Theme = newTheme
			c.AutoRefresh = autoRefreshCheck.Checked
			c.LegacyCiphers = legacyCipherCheck.Checked
			c.ExtraArgs = extra
		})
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}
		a.applyTheme(newTheme)
	}, a.window)

	d.Resize(fyne.NewSize(580, 420))
	d.Show()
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
