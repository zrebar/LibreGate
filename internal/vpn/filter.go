package vpn

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// SortField identifies which server attribute to sort by.
type SortField string

const (
	SortByScore    SortField = "score"
	SortBySpeed    SortField = "speed"
	SortByPing     SortField = "ping"
	SortByCountry  SortField = "country"
	SortBySessions SortField = "sessions"
	SortByUptime   SortField = "uptime"
)

// FilterOptions specifies search, filtering, and sorting criteria for the server list.
type FilterOptions struct {
	Query         string
	Country       string // Empty or "All Countries" means no country filter.
	Protocol      string // Empty or "All" means no protocol filter ("TCP", "UDP").
	FavoritesOnly bool
	Favorites     map[string]bool
	SortBy        SortField
	SortAsc       bool
}

// CountryCount represents a country and its available server count.
type CountryCount struct {
	Name  string
	Code  string
	Count int
}

// FilterAndSort returns a new slice of servers filtered and sorted according to opts.
func FilterAndSort(servers []Server, opts FilterOptions) []Server {
	query := strings.ToLower(strings.TrimSpace(opts.Query))
	protoFilter := strings.ToUpper(strings.TrimSpace(opts.Protocol))
	if protoFilter == "ALL" {
		protoFilter = ""
	}
	countryFilter := strings.TrimSpace(opts.Country)
	if countryFilter == "All Countries" {
		countryFilter = ""
	}

	result := make([]Server, 0, len(servers))
	for _, s := range servers {
		if opts.FavoritesOnly && !opts.Favorites[s.Key()] {
			continue
		}
		if countryFilter != "" && !strings.EqualFold(s.Country, countryFilter) {
			continue
		}
		if protoFilter != "" && !strings.EqualFold(s.Protocol, protoFilter) {
			continue
		}
		if query != "" && !matchesQuery(s, query) {
			continue
		}
		result = append(result, s)
	}

	sortField := opts.SortBy
	if sortField == "" {
		sortField = SortByScore
	}

	sort.SliceStable(result, func(i, j int) bool {
		a, b := result[i], result[j]

		// Sorting by ping never mixes the two kinds of figure, whichever the
		// direction: latencies measured from this machine come first, then
		// VPN Gate's own figures, then servers with no figure or no reply.
		if sortField == SortByPing {
			if ta, tb := pingTier(a), pingTier(b); ta != tb {
				return ta < tb
			}
		}

		cmp := compareServers(a, b, sortField)
		if cmp == 0 {
			// Deterministic tie-breaker: higher score first, then hostname.
			if a.Score != b.Score {
				return a.Score > b.Score
			}
			return a.Hostname < b.Hostname
		}
		if opts.SortAsc {
			return cmp < 0
		}
		return cmp > 0
	})

	return result
}

func pingTier(s Server) int {
	switch {
	case s.LocalPingMs > 0:
		return 0
	case s.LocalPingMs == PingNoReply:
		return 3
	case s.PingMs > 0:
		return 1
	}
	return 2
}

func matchesQuery(s Server, q string) bool {
	return strings.Contains(strings.ToLower(s.Country), q) ||
		strings.Contains(strings.ToLower(s.CountryCode), q) ||
		strings.Contains(strings.ToLower(s.Hostname), q) ||
		strings.Contains(strings.ToLower(s.IP), q) ||
		strings.Contains(strings.ToLower(s.Operator), q) ||
		strings.Contains(strings.ToLower(s.ProtocolDisplay()), q)
}

func compareServers(a, b Server, field SortField) int {
	switch field {
	case SortBySpeed:
		return cmpInt64(a.SpeedBps, b.SpeedBps)
	case SortByPing:
		return cmpInt(a.EffectivePingMs(), b.EffectivePingMs())
	case SortByCountry:
		return strings.Compare(strings.ToLower(a.Country), strings.ToLower(b.Country))
	case SortBySessions:
		return cmpInt(a.Sessions, b.Sessions)
	case SortByUptime:
		return cmpInt64(a.UptimeMs, b.UptimeMs)
	case SortByScore:
		fallthrough
	default:
		return cmpInt(a.Score, b.Score)
	}
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func cmpInt64(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// UniqueCountries returns all countries present in servers, sorted alphabetically with counts.
func UniqueCountries(servers []Server) []CountryCount {
	counts := make(map[string]*CountryCount)
	for _, s := range servers {
		if s.Country == "" {
			continue
		}
		if entry, ok := counts[s.Country]; ok {
			entry.Count++
		} else {
			counts[s.Country] = &CountryCount{
				Name:  s.Country,
				Code:  s.CountryCode,
				Count: 1,
			}
		}
	}

	out := make([]CountryCount, 0, len(counts))
	for _, c := range counts {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

// RankedServers returns a copy of servers ordered from best to worst for Quick Connect failover.
func RankedServers(servers []Server) []Server {
	if len(servers) == 0 {
		return nil
	}
	ranked := make([]Server, len(servers))
	copy(ranked, servers)
	sort.SliceStable(ranked, func(i, j int) bool {
		return serverQualityRank(ranked[i]) > serverQualityRank(ranked[j])
	})
	return ranked
}

// BestServer selects the optimal server for Quick Connect from a candidate list.
func BestServer(servers []Server) (Server, bool) {
	if len(servers) == 0 {
		return Server{}, false
	}
	best := servers[0]
	bestRank := serverQualityRank(best)
	for _, s := range servers[1:] {
		if r := serverQualityRank(s); r > bestRank {
			best = s
			bestRank = r
		}
	}
	return best, true
}

func serverQualityRank(s Server) float64 {
	// Combine VPN Gate score and bandwidth, preferring servers with known low ping.
	rank := float64(s.Score) + float64(s.SpeedBps)/1_000_000.0*10_000.0
	if ping := s.EffectivePingMs(); ping > 0 {
		rank += 500_000.0 / float64(ping+5)
	}
	return rank
}

// FormatSpeed converts bits per second into a human-readable speed string.
func FormatSpeed(bps int64) string {
	switch {
	case bps <= 0:
		return "—"
	case bps >= 1_000_000_000:
		return fmt.Sprintf("%.2f Gbps", float64(bps)/1_000_000_000.0)
	case bps >= 1_000_000:
		return fmt.Sprintf("%.1f Mbps", float64(bps)/1_000_000.0)
	case bps >= 1_000:
		return fmt.Sprintf("%.0f Kbps", float64(bps)/1_000.0)
	default:
		return fmt.Sprintf("%d bps", bps)
	}
}

// FormatPing formats latency in milliseconds.
func FormatPing(ms int) string {
	if ms <= 0 {
		return "—"
	}
	return fmt.Sprintf("%d ms", ms)
}

// FormatServerPing formats a server's best-known ping, showing "no reply" for
// a server that didn't answer a probe.
func FormatServerPing(s Server) string {
	if s.LocalPingMs == PingNoReply {
		return "no reply"
	}
	return FormatPing(s.EffectivePingMs())
}

// FormatBytes formats a byte count using IEC units.
func FormatBytes(b uint64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.2f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

// FormatRate formats bytes/sec into a concise throughput label.
func FormatRate(bytesPerSec uint64) string {
	return FormatBytes(bytesPerSec) + "/s"
}

// FormatUptime formats server uptime (provided in milliseconds by VPN Gate).
func FormatUptime(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	d := time.Duration(ms) * time.Millisecond
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	default:
		return fmt.Sprintf("%dm", max(mins, 1))
	}
}

// FormatScore formats a VPN Gate score compactly.
func FormatScore(score int) string {
	switch {
	case score <= 0:
		return "—"
	case score >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(score)/1_000_000.0)
	case score >= 1_000:
		return fmt.Sprintf("%.0fK", float64(score)/1_000.0)
	default:
		return fmt.Sprintf("%d", score)
	}
}

// FormatDuration formats an active connection duration as HH:MM:SS.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSec := int(d.Seconds())
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}
