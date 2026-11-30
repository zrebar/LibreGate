package gui

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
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
	sortSelect     *widget.Select
	sortDirBtn     *widget.Button

	hdrCountry *widget.Button
	hdrSpeed   *widget.Button
	hdrPing    *widget.Button
	hdrScore   *widget.Button

	list        *widget.List
	emptyLabel  *widget.Label
	listStack   *fyne.Container
	footer      *fyne.Container
	detailLabel *widget.Label
	copyIPBtn   *widget.Button
	exportBtn   *widget.Button
	countLabel  *widget.Label

	onConnect    func(vpn.Server)
	onDisconnect func()
	onExport     func(vpn.Server)
	onCopyIP     func(string)
}

func NewServerListView(
	cfg *config.Config,
	onConnect func(vpn.Server),
	onDisconnect func(),
	onExport func(vpn.Server),
	onCopyIP func(string),
) *ServerListView {
	snap := cfg.Snapshot()
	sl := &ServerListView{
		cfg:          cfg,
		countryMap:   make(map[string]string),
		sortBy:       vpn.SortField(snap.SortBy),
		sortAsc:      snap.SortAsc,
		onConnect:    onConnect,
		onDisconnect: onDisconnect,
		onExport:     onExport,
		onCopyIP:     onCopyIP,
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
			widget.NewLabel("Sort:"),
			sl.sortSelect,
			sl.sortDirBtn,
		),
		searchBox,
	)

	// Sticky table header aligned identically with rows.
	headerBar := sl.buildHeaderBar()

	// Virtualized server list.
	sl.list = widget.NewList(
		func() int { return len(sl.filteredServers) },
		func() fyne.CanvasObject {
			favBtn := widget.NewButtonWithIcon("", iconStarOutline, nil)
			favBtn.Importance = widget.LowImportance

			countryLbl := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			countryLbl.Truncation = fyne.TextTruncateEllipsis

			serverLbl := widget.NewLabel("")
			serverLbl.Truncation = fyne.TextTruncateEllipsis

			speedLbl := widget.NewLabelWithStyle("", fyne.TextAlignTrailing, fyne.TextStyle{Monospace: true})
			pingLbl := widget.NewLabelWithStyle("", fyne.TextAlignTrailing, fyne.TextStyle{Monospace: true})
			protoLbl := widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Monospace: true})
			scoreLbl := widget.NewLabelWithStyle("", fyne.TextAlignTrailing, fyne.TextStyle{Monospace: true})

			actionBtn := widget.NewButton("Connect", nil)
			actionBtn.Importance = widget.MediumImportance

			return container.New(newServerRowLayout(),
				favBtn,
				countryLbl,
				serverLbl,
				speedLbl,
				pingLbl,
				protoLbl,
				scoreLbl,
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

			countryText := srv.Country
			if srv.CountryCode != "" {
				countryText = fmt.Sprintf("[%s] %s", srv.CountryCode, srv.Country)
			}
			row[1].(*widget.Label).SetText(countryText)

			row[2].(*widget.Label).SetText(fmt.Sprintf("%s  (%s)", srv.Hostname, srv.IP))
			row[3].(*widget.Label).SetText(vpn.FormatSpeed(srv.SpeedBps))
			row[4].(*widget.Label).SetText(vpn.FormatPing(srv.PingMs))
			row[5].(*widget.Label).SetText(srv.ProtocolDisplay())
			row[6].(*widget.Label).SetText(vpn.FormatScore(srv.Score))

			actionBtn := row[7].(*widget.Button)
			isCurrent := sl.activeStatus.Server != nil && sl.activeStatus.Server.Key() == srv.Key()
			switch {
			case isCurrent && sl.activeStatus.State == vpn.StateConnected:
				actionBtn.SetText("Disconnect")
				actionBtn.Importance = widget.DangerImportance
				actionBtn.Enable()
				actionBtn.OnTapped = sl.onDisconnect
			case isCurrent && (sl.activeStatus.State == vpn.StateConnecting || sl.activeStatus.State == vpn.StateReconnecting):
				actionBtn.SetText("Cancel")
				actionBtn.Importance = widget.DangerImportance
				actionBtn.Enable()
				actionBtn.OnTapped = sl.onDisconnect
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
					sl.onConnect(s)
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
	sl.detailLabel = widget.NewLabel("Select a server to inspect operator, uptime, and export OpenVPN profile")
	sl.detailLabel.Truncation = fyne.TextTruncateEllipsis

	sl.copyIPBtn = widget.NewButtonWithIcon("Copy IP", theme.ContentCopyIcon(), func() {
		if sl.selectedServer != nil {
			sl.onCopyIP(sl.selectedServer.IP)
		}
	})
	sl.copyIPBtn.Importance = widget.LowImportance
	sl.copyIPBtn.Hide()

	sl.exportBtn = widget.NewButtonWithIcon("Export .ovpn", theme.DocumentSaveIcon(), func() {
		if sl.selectedServer != nil {
			sl.onExport(*sl.selectedServer)
		}
	})
	sl.exportBtn.Importance = widget.LowImportance
	sl.exportBtn.Hide()

	sl.countLabel = widget.NewLabelWithStyle("0 servers", fyne.TextAlignTrailing, fyne.TextStyle{Monospace: true})

	sl.footer = container.NewVBox(
		widget.NewSeparator(),
		container.NewPadded(
			container.NewBorder(
				nil,
				nil,
				nil,
				container.NewHBox(sl.copyIPBtn, sl.exportBtn, widget.NewSeparator(), sl.countLabel),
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
		sl.detailLabel.SetText("Select a server to inspect details or export its OpenVPN profile")
		sl.copyIPBtn.Hide()
		sl.exportBtn.Hide()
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
	sl.detailLabel.SetText(fmt.Sprintf(
		"%s (%s)  •  Operator: %s  •  Uptime: %s  •  Sessions: %d  •  Logs: %s",
		s.Hostname, s.IP, op, vpn.FormatUptime(s.UptimeMs), s.Sessions, logPolicy,
	))
	sl.copyIPBtn.Show()
	sl.exportBtn.Show()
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
