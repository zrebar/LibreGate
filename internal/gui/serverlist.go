package gui

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/vpn"
)

type sortChoice struct {
	label string
	field vpn.SortField
}

var sortChoices = []sortChoice{
	{"Score", vpn.SortByScore},
	{"Speed", vpn.SortBySpeed},
	{"Ping", vpn.SortByPing},
	{"Country", vpn.SortByCountry},
	{"Sessions", vpn.SortBySessions},
	{"Uptime", vpn.SortByUptime},
}

// ServerListCallbacks groups actions wired into the ServerListView.
type ServerListCallbacks struct {
	OnConnect      func(vpn.Server)
	OnDisconnect   func()
	OnExport       func(vpn.Server)
	OnDeleteCustom func(vpn.Server)
	OnCopyIP       func(string)
	OnProbePing    func([]vpn.Server)
}

// ServerListView manages search, filtering, multi-attribute sorting, the server list, and details footer.
type ServerListView struct {
	root fyne.CanvasObject
	cfg  *config.Config

	allServers      []vpn.Server
	filteredServers []vpn.Server
	selectedServer  *vpn.Server
	activeStatus    vpn.Status
	lastUpdated     time.Time

	countryMap    map[string]string // display label -> raw country name
	favoritesOnly bool
	sortBy        vpn.SortField
	sortAsc       bool

	searchEntry    *widget.Entry
	countrySelect  *widget.Select
	protocolSelect *widget.Select
	favFilterBtn   *widget.Button
	pingBtn        *widget.Button
	sortSelect     *widget.Select
	sortDirBtn     *widget.Button

	hdrCountry *widget.Button
	hdrSpeed   *widget.Button
	hdrPing    *widget.Button
	hdrScore   *widget.Button

	list            *widget.List
	emptyLabel      *widget.Label
	listStack       *fyne.Container
	footer          *fyne.Container
	detailLabel     *widget.Label
	copyIPBtn       *widget.Button
	exportBtn       *widget.Button
	deleteCustomBtn *widget.Button
	countLabel      *widget.Label

	cb ServerListCallbacks
}

func NewServerListView(cfg *config.Config, cb ServerListCallbacks) *ServerListView {
	snap := cfg.Snapshot()
	sl := &ServerListView{
		cfg:        cfg,
		countryMap: make(map[string]string),
		sortBy:     vpn.SortField(snap.SortBy),
		sortAsc:    snap.SortAsc,
		cb:         cb,
	}
	if sl.sortBy == "" {
		sl.sortBy = vpn.SortByScore
	}

	// Search input with inline clear action.
	sl.searchEntry = widget.NewEntry()
	sl.searchEntry.SetPlaceHolder("Search country, code, hostname, IP, or operator...")
	sl.searchEntry.OnChanged = func(string) {
		sl.applyFilters()
	}

	clearSearchBtn := widget.NewButtonWithIcon("", theme.ContentClearIcon(), func() {
		sl.searchEntry.SetText("")
	})
	clearSearchBtn.Importance = widget.LowImportance
	searchBox := container.NewBorder(nil, nil, nil, clearSearchBtn, sl.searchEntry)

	// Country dropdown.
	sl.countrySelect = widget.NewSelect([]string{"All Countries"}, func(string) {
		sl.applyFilters()
	})
	sl.countrySelect.Selected = "All Countries"

	// Protocol filter.
	sl.protocolSelect = widget.NewSelect([]string{"All", "TCP", "UDP"}, func(string) {
		sl.applyFilters()
	})
	sl.protocolSelect.Selected = "All"

	// Favorites filter toggle.
	sl.favFilterBtn = widget.NewButtonWithIcon("Favorites", iconStarOutline, func() {
		sl.favoritesOnly = !sl.favoritesOnly
		if sl.favoritesOnly {
			sl.favFilterBtn.SetIcon(iconStarFilled)
			sl.favFilterBtn.Importance = widget.HighImportance
		} else {
			sl.favFilterBtn.SetIcon(iconStarOutline)
			sl.favFilterBtn.Importance = widget.MediumImportance
		}
		sl.favFilterBtn.Refresh()
		sl.applyFilters()
	})

	// Live client-side TCP ping probe button.
	sl.pingBtn = widget.NewButtonWithIcon("Test Ping", theme.MediaReplayIcon(), func() {
		if sl.cb.OnProbePing != nil && len(sl.filteredServers) > 0 {
			targets := make([]vpn.Server, len(sl.filteredServers))
			copy(targets, sl.filteredServers)
			sl.cb.OnProbePing(targets)
		}
	})
	sl.pingBtn.Importance = widget.MediumImportance

	// Sort selector + direction toggle.
	sortLabels := make([]string, len(sortChoices))
	selectedSortLabel := sortChoices[0].label
	for i, c := range sortChoices {
		sortLabels[i] = c.label
		if c.field == sl.sortBy {
			selectedSortLabel = c.label
		}
	}
	sl.sortSelect = widget.NewSelect(sortLabels, func(choice string) {
		for _, c := range sortChoices {
			if c.label == choice {
				sl.setSort(c.field, defaultAscFor(c.field))
				return
			}
		}
	})
	sl.sortSelect.Selected = selectedSortLabel

	sl.sortDirBtn = widget.NewButton(sortDirLabel(sl.sortAsc), func() {
		sl.setSort(sl.sortBy, !sl.sortAsc)
	})

	filterBar := container.NewBorder(
		nil,
		nil,
		nil,
		container.NewHBox(
			sl.countrySelect,
			sl.protocolSelect,
			sl.favFilterBtn,
			sl.pingBtn,
			widget.NewSeparator(),
			sl.sortSelect,
			sl.sortDirBtn,
		),
		searchBox,
	)

	// Sticky table header aligned identically with rows.
	headerBar := sl.buildHeaderBar()

	// Virtualized server list with color-coded badges and high-contrast typography.
	sl.list = widget.NewList(
		func() int { return len(sl.filteredServers) },
		func() fyne.CanvasObject {
			favBtn := widget.NewButtonWithIcon("", iconStarOutline, nil)
			favBtn.Importance = widget.LowImportance

			// Country code pill + country name
			codeBg := canvas.NewRectangle(countryBadgeBg(false))
			codeBg.CornerRadius = 5
			codeBg.SetMinSize(fyne.NewSize(36, 22))
			codeTxt := canvas.NewText("JP", primaryTextColor())
			codeTxt.TextSize = 11
			codeTxt.TextStyle = fyne.TextStyle{Bold: true, Monospace: true}
			codeTxt.Alignment = fyne.TextAlignCenter
			codePill := container.NewStack(codeBg, container.NewCenter(codeTxt))

			countryLbl := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			countryLbl.Truncation = fyne.TextTruncateEllipsis
			countryCell := container.NewBorder(nil, nil, container.NewCenter(codePill), nil, countryLbl)

			serverLbl := widget.NewLabel("")
			serverLbl.Truncation = fyne.TextTruncateEllipsis

			speedTxt := canvas.NewText("", primaryTextColor())
			speedTxt.TextStyle = fyne.TextStyle{Monospace: true, Bold: true}
			speedTxt.Alignment = fyne.TextAlignTrailing
			speedTxt.TextSize = 12.5

			pingTxt := canvas.NewText("", mutedTextColor())
			pingTxt.TextStyle = fyne.TextStyle{Monospace: true, Bold: true}
			pingTxt.Alignment = fyne.TextAlignTrailing
			pingTxt.TextSize = 12.5

			protoBg := canvas.NewRectangle(protocolBadgeColor("TCP"))
			protoBg.CornerRadius = 6
			protoBg.SetMinSize(fyne.NewSize(84, 24))
			protoTxt := canvas.NewText("", primaryTextColor())
			protoTxt.TextStyle = fyne.TextStyle{Monospace: true, Bold: true}
			protoTxt.Alignment = fyne.TextAlignCenter
			protoTxt.TextSize = 11.5
			protoCell := container.NewCenter(container.NewStack(protoBg, container.NewCenter(protoTxt)))

			scoreTxt := canvas.NewText("", mutedTextColor())
			scoreTxt.TextStyle = fyne.TextStyle{Monospace: true}
			scoreTxt.Alignment = fyne.TextAlignTrailing
			scoreTxt.TextSize = 12.5

			actionBtn := widget.NewButton("Connect", nil)
			actionBtn.Importance = widget.MediumImportance

			return container.New(newServerRowLayout(),
				favBtn,
				countryCell,
				serverLbl,
				speedTxt,
				pingTxt,
				protoCell,
				scoreTxt,
				actionBtn,
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(sl.filteredServers) {
				return
			}
			srv := sl.filteredServers[id]
			row := obj.(*fyne.Container).Objects

			favBtn := row[0].(*widget.Button)
			if sl.cfg.IsFavorite(srv.Key()) {
				favBtn.SetIcon(iconStarFilled)
			} else {
				favBtn.SetIcon(iconStarOutline)
			}
			favBtn.Importance = widget.LowImportance
			favBtn.OnTapped = func() {
				sl.cfg.ToggleFavorite(srv.Key())
				_ = sl.cfg.Save()
				if sl.favoritesOnly {
					sl.applyFilters()
				} else {
					sl.list.RefreshItem(id)
				}
			}
			favBtn.Refresh()

			// Country badge + label
			countryCell := row[1].(*fyne.Container)
			// Border container: Objects[0] is center (countryLbl), Objects[1] is left (Center(codePill))
			var countryLbl *widget.Label
			var codePill *fyne.Container
			for _, child := range countryCell.Objects {
				if lbl, ok := child.(*widget.Label); ok {
					countryLbl = lbl
				} else if c, ok := child.(*fyne.Container); ok && len(c.Objects) > 0 {
					if stack, ok := c.Objects[0].(*fyne.Container); ok {
						codePill = stack
					}
				}
			}
			if codePill != nil && len(codePill.Objects) >= 2 {
				codeBg := codePill.Objects[0].(*canvas.Rectangle)
				codeBg.FillColor = countryBadgeBg(srv.Custom)
				codeBg.Refresh()
				codeCenter := codePill.Objects[1].(*fyne.Container)
				codeTxt := codeCenter.Objects[0].(*canvas.Text)
				code := srv.CountryCode
				if code == "" {
					code = "--"
				}
				codeTxt.Text = code
				codeTxt.Color = primaryTextColor()
				codeTxt.Refresh()
			}
			if countryLbl != nil {
				countryLbl.SetText(srv.Country)
			}

			row[2].(*widget.Label).SetText(fmt.Sprintf("%s  •  %s", srv.Hostname, srv.IP))

			speedTxt := row[3].(*canvas.Text)
			speedTxt.Text = vpn.FormatSpeed(srv.SpeedBps)
			speedTxt.Color = speedQualityColor(srv.SpeedBps)
			speedTxt.Refresh()

			pingTxt := row[4].(*canvas.Text)
			effPing := srv.EffectivePingMs()
			if srv.LocalPingMs > 0 {
				pingTxt.Text = fmt.Sprintf("%d ms", srv.LocalPingMs)
			} else {
				pingTxt.Text = vpn.FormatPing(effPing)
			}
			pingTxt.Color = pingQualityColor(effPing)
			pingTxt.Refresh()

			protoCenter := row[5].(*fyne.Container)
			protoStack := protoCenter.Objects[0].(*fyne.Container)
			protoBg := protoStack.Objects[0].(*canvas.Rectangle)
			protoBg.FillColor = protocolBadgeColor(srv.Protocol)
			protoBg.Refresh()
			protoTxt := protoStack.Objects[1].(*fyne.Container).Objects[0].(*canvas.Text)
			protoTxt.Text = srv.ProtocolDisplay()
			protoTxt.Color = primaryTextColor()
			protoTxt.Refresh()

			scoreTxt := row[6].(*canvas.Text)
			scoreTxt.Text = vpn.FormatScore(srv.Score)
			scoreTxt.Color = mutedTextColor()
			scoreTxt.Refresh()

			actionBtn := row[7].(*widget.Button)
			isCurrent := sl.activeStatus.Server != nil && sl.activeStatus.Server.Key() == srv.Key()
			switch {
			case isCurrent && sl.activeStatus.State == vpn.StateConnected:
				actionBtn.SetText("Disconnect")
				actionBtn.Importance = widget.DangerImportance
				actionBtn.Enable()
				actionBtn.OnTapped = sl.cb.OnDisconnect
			case isCurrent && (sl.activeStatus.State == vpn.StateConnecting || sl.activeStatus.State == vpn.StateReconnecting):
				actionBtn.SetText("Cancel")
				actionBtn.Importance = widget.DangerImportance
				actionBtn.Enable()
				actionBtn.OnTapped = sl.cb.OnDisconnect
			case isCurrent && sl.activeStatus.State == vpn.StateDisconnecting:
				actionBtn.SetText("Stopping...")
				actionBtn.Importance = widget.LowImportance
				actionBtn.Disable()
			default:
				actionBtn.SetText("Connect")
				actionBtn.Importance = widget.HighImportance
				actionBtn.Enable()
				s := srv
				actionBtn.OnTapped = func() {
					if sl.cb.OnConnect != nil {
						sl.cb.OnConnect(s)
					}
				}
			}
			actionBtn.Refresh()
		},
	)

	sl.list.OnSelected = func(id widget.ListItemID) {
		if id >= 0 && id < len(sl.filteredServers) {
			cp := sl.filteredServers[id]
			sl.selectedServer = &cp
			sl.updateDetailsFooter()
		}
	}

	sl.emptyLabel = widget.NewLabelWithStyle("No VPN servers match your current filters. Click Refresh to fetch servers.", fyne.TextAlignCenter, fyne.TextStyle{Italic: true})
	sl.listStack = container.NewStack(sl.list, container.NewCenter(sl.emptyLabel))

	// Bottom details & status footer.
	sl.detailLabel = widget.NewLabel("Select a server to inspect operator, uptime, log policy, or export .ovpn")
	sl.detailLabel.Truncation = fyne.TextTruncateEllipsis

	sl.copyIPBtn = widget.NewButtonWithIcon("Copy IP", theme.ContentCopyIcon(), func() {
		if sl.selectedServer != nil && sl.cb.OnCopyIP != nil {
			sl.cb.OnCopyIP(sl.selectedServer.IP)
		}
	})
	sl.copyIPBtn.Importance = widget.LowImportance
	sl.copyIPBtn.Hide()

	sl.exportBtn = widget.NewButtonWithIcon("Export .ovpn", theme.DocumentSaveIcon(), func() {
		if sl.selectedServer != nil && sl.cb.OnExport != nil {
			sl.cb.OnExport(*sl.selectedServer)
		}
	})
	sl.exportBtn.Importance = widget.LowImportance
	sl.exportBtn.Hide()

	sl.deleteCustomBtn = widget.NewButtonWithIcon("Delete", theme.DeleteIcon(), func() {
		if sl.selectedServer != nil && sl.selectedServer.Custom && sl.cb.OnDeleteCustom != nil {
			sl.cb.OnDeleteCustom(*sl.selectedServer)
		}
	})
	sl.deleteCustomBtn.Importance = widget.DangerImportance
	sl.deleteCustomBtn.Hide()

	sl.countLabel = widget.NewLabelWithStyle("0 servers", fyne.TextAlignTrailing, fyne.TextStyle{Monospace: true})

	sl.footer = container.NewVBox(
		widget.NewSeparator(),
		container.NewPadded(
			container.NewBorder(
				nil,
				nil,
				nil,
				container.NewHBox(sl.copyIPBtn, sl.exportBtn, sl.deleteCustomBtn, widget.NewSeparator(), sl.countLabel),
				sl.detailLabel,
			),
		),
	)

	topSection := container.NewVBox(
		container.NewPadded(filterBar),
		widget.NewSeparator(),
		container.NewPadded(headerBar),
		widget.NewSeparator(),
	)

	sl.root = container.NewBorder(topSection, sl.footer, nil, nil, sl.listStack)
	sl.updateHeaderLabels()
	return sl
}

func (sl *ServerListView) Object() fyne.CanvasObject {
	return sl.root
}

func (sl *ServerListView) RefreshTheme() {
	sl.list.Refresh()
}

func (sl *ServerListView) SetProbing(busy bool, progress string) {
	if busy {
		sl.pingBtn.Disable()
		if progress != "" {
			sl.pingBtn.SetText(progress)
		} else {
			sl.pingBtn.SetText("Pinging...")
		}
	} else {
		sl.pingBtn.Enable()
		sl.pingBtn.SetText("Test Ping")
	}
}

// UpdateLocalPing stores a measured client-side latency for a server key and refreshes the list.
func (sl *ServerListView) UpdateLocalPing(key string, ms int) {
	for i := range sl.allServers {
		if sl.allServers[i].Key() == key {
			sl.allServers[i].LocalPingMs = ms
			break
		}
	}
	for i := range sl.filteredServers {
		if sl.filteredServers[i].Key() == key {
			sl.filteredServers[i].LocalPingMs = ms
			sl.list.RefreshItem(i)
			break
		}
	}
}

func (sl *ServerListView) buildHeaderBar() fyne.CanvasObject {
	favHdr := container.NewCenter(widget.NewIcon(iconStarOutline))

	sl.hdrCountry = makeHeaderBtn("Country", widget.ButtonAlignLeading, func() { sl.toggleHeaderSort(vpn.SortByCountry) })
	serverHdr := widget.NewLabelWithStyle("Server / IP", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	sl.hdrSpeed = makeHeaderBtn("Speed", widget.ButtonAlignTrailing, func() { sl.toggleHeaderSort(vpn.SortBySpeed) })
	sl.hdrPing = makeHeaderBtn("Ping", widget.ButtonAlignTrailing, func() { sl.toggleHeaderSort(vpn.SortByPing) })
	protoHdr := widget.NewLabelWithStyle("Protocol", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	sl.hdrScore = makeHeaderBtn("Score", widget.ButtonAlignTrailing, func() { sl.toggleHeaderSort(vpn.SortByScore) })
	actionHdr := widget.NewLabelWithStyle("Action", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	return container.New(newServerRowLayout(),
		favHdr,
		sl.hdrCountry,
		serverHdr,
		sl.hdrSpeed,
		sl.hdrPing,
		protoHdr,
		sl.hdrScore,
		actionHdr,
	)
}

func makeHeaderBtn(label string, align widget.ButtonAlign, onTap func()) *widget.Button {
	b := widget.NewButton(label, onTap)
	b.Importance = widget.LowImportance
	b.Alignment = align
	return b
}

func (sl *ServerListView) toggleHeaderSort(field vpn.SortField) {
	if sl.sortBy == field {
		sl.setSort(field, !sl.sortAsc)
	} else {
		sl.setSort(field, defaultAscFor(field))
	}
}

func (sl *ServerListView) setSort(field vpn.SortField, asc bool) {
	sl.sortBy = field
	sl.sortAsc = asc

	for _, c := range sortChoices {
		if c.field == field && sl.sortSelect.Selected != c.label {
			sl.sortSelect.Selected = c.label
			sl.sortSelect.Refresh()
			break
		}
	}
	sl.sortDirBtn.SetText(sortDirLabel(asc))
	sl.updateHeaderLabels()
	sl.applyFilters()

	_ = sl.cfg.Update(func(c *config.Config) {
		c.SortBy = string(field)
		c.SortAsc = asc
	})
}

func (sl *ServerListView) updateHeaderLabels() {
	indicator := func(field vpn.SortField) string {
		if sl.sortBy != field {
			return ""
		}
		if sl.sortAsc {
			return " ▲"
		}
		return " ▼"
	}
	sl.hdrCountry.SetText("Country" + indicator(vpn.SortByCountry))
	sl.hdrSpeed.SetText("Speed" + indicator(vpn.SortBySpeed))
	sl.hdrPing.SetText("Ping" + indicator(vpn.SortByPing))
	sl.hdrScore.SetText("Score" + indicator(vpn.SortByScore))
}

// SetServers updates the full server pool and refreshes dropdowns & filtered list.
func (sl *ServerListView) SetServers(servers []vpn.Server, fetchedAt time.Time) {
	// Preserve any previously measured local pings across refreshes.
	prevPings := make(map[string]int, len(sl.allServers))
	for _, s := range sl.allServers {
		if s.LocalPingMs > 0 {
			prevPings[s.Key()] = s.LocalPingMs
		}
	}
	for i := range servers {
		if servers[i].LocalPingMs == 0 {
			if p, ok := prevPings[servers[i].Key()]; ok {
				servers[i].LocalPingMs = p
			}
		}
	}

	sl.allServers = servers
	sl.lastUpdated = fetchedAt

	// Rebuild country options while preserving selection if still available.
	prevCountry := sl.selectedCountryName()
	countries := vpn.UniqueCountries(servers)
	options := make([]string, 0, len(countries)+1)
	options = append(options, "All Countries")
	sl.countryMap = map[string]string{"All Countries": ""}

	selectedOpt := "All Countries"
	for _, c := range countries {
		label := fmt.Sprintf("%s (%d)", c.Name, c.Count)
		options = append(options, label)
		sl.countryMap[label] = c.Name
		if prevCountry != "" && strings.EqualFold(c.Name, prevCountry) {
			selectedOpt = label
		}
	}
	sl.countrySelect.Options = options
	sl.countrySelect.Selected = selectedOpt
	sl.countrySelect.Refresh()

	sl.applyFilters()
}

// SetConnectionStatus refreshes list rows to reflect the currently active VPN server.
func (sl *ServerListView) SetConnectionStatus(st vpn.Status) {
	sl.activeStatus = st
	sl.list.Refresh()
}

// SetStatusText overrides the footer count text temporarily (e.g. while fetching).
func (sl *ServerListView) SetStatusText(msg string) {
	sl.countLabel.SetText(msg)
}

// BestVisibleServer returns the best Quick Connect candidate from the current filtered view (or all servers).
func (sl *ServerListView) BestVisibleServer() (vpn.Server, bool) {
	if len(sl.filteredServers) > 0 {
		return vpn.BestServer(sl.filteredServers)
	}
	return vpn.BestServer(sl.allServers)
}

// QuickConnectCandidates returns ranked candidate servers for Quick Connect (respecting preferredCountry when unfiltered).
func (sl *ServerListView) QuickConnectCandidates(preferredCountry string) []vpn.Server {
	pool := sl.filteredServers
	if len(pool) == 0 {
		pool = sl.allServers
	}
	if len(pool) == 0 {
		return nil
	}
	// If the user has not explicitly filtered by country and configured a PreferredCountry, prioritize it.
	if sl.selectedCountryName() == "" && strings.TrimSpace(preferredCountry) != "" {
		pref := strings.TrimSpace(preferredCountry)
		var matched []vpn.Server
		for _, s := range pool {
			if strings.EqualFold(s.Country, pref) || strings.EqualFold(s.CountryCode, pref) {
				matched = append(matched, s)
			}
		}
		if len(matched) > 0 {
			return vpn.RankedServers(matched)
		}
	}
	return vpn.RankedServers(pool)
}

func (sl *ServerListView) selectedCountryName() string {
	if name, ok := sl.countryMap[sl.countrySelect.Selected]; ok {
		return name
	}
	return ""
}

func (sl *ServerListView) applyFilters() {
	favs := make(map[string]bool)
	for _, k := range sl.cfg.Snapshot().Favorites {
		favs[k] = true
	}

	opts := vpn.FilterOptions{
		Query:         sl.searchEntry.Text,
		Country:       sl.selectedCountryName(),
		Protocol:      sl.protocolSelect.Selected,
		FavoritesOnly: sl.favoritesOnly,
		Favorites:     favs,
		SortBy:        sl.sortBy,
		SortAsc:       sl.sortAsc,
	}

	sl.filteredServers = vpn.FilterAndSort(sl.allServers, opts)
	sl.list.UnselectAll()
	sl.list.Refresh()

	if len(sl.filteredServers) == 0 {
		sl.emptyLabel.Show()
	} else {
		sl.emptyLabel.Hide()
	}

	updatedPart := ""
	if !sl.lastUpdated.IsZero() {
		updatedPart = fmt.Sprintf("  •  Updated %s", sl.lastUpdated.Format("15:04"))
	}
	sl.countLabel.SetText(fmt.Sprintf("%d / %d servers%s", len(sl.filteredServers), len(sl.allServers), updatedPart))
}

func (sl *ServerListView) updateDetailsFooter() {
	if sl.selectedServer == nil {
		sl.detailLabel.SetText("Select a server to inspect operator, uptime, log policy, or export .ovpn")
		sl.copyIPBtn.Hide()
		sl.exportBtn.Hide()
		sl.deleteCustomBtn.Hide()
		if sl.footer != nil {
			sl.footer.Refresh()
		}
		return
	}
	s := sl.selectedServer
	op := s.Operator
	if op == "" {
		op = "Community"
	}
	logPolicy := s.LogType
	if logPolicy == "" {
		logPolicy = "Unknown"
	}
	pingInfo := ""
	if s.LocalPingMs > 0 {
		pingInfo = fmt.Sprintf("  •  Local Ping: %d ms", s.LocalPingMs)
	}
	sl.detailLabel.SetText(fmt.Sprintf(
		"%s (%s)  •  Operator: %s  •  Uptime: %s  •  Sessions: %d  •  Logs: %s%s",
		s.Hostname, s.IP, op, vpn.FormatUptime(s.UptimeMs), s.Sessions, logPolicy, pingInfo,
	))
	sl.copyIPBtn.Show()
	sl.exportBtn.Show()
	if s.Custom {
		sl.deleteCustomBtn.Show()
	} else {
		sl.deleteCustomBtn.Hide()
	}
	if sl.footer != nil {
		sl.footer.Refresh()
	}
}

func defaultAscFor(f vpn.SortField) bool {
	return f == vpn.SortByPing || f == vpn.SortByCountry
}

func sortDirLabel(asc bool) string {
	if asc {
		return "↑ Asc"
	}
	return "↓ Desc"
}
