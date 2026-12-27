package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/vpn"
)

const (
	cacheTTL         = 15 * time.Minute
	exitOK           = 0
	exitError        = 1
	exitUsage        = 2
	exitInterrupted  = 130
	maxFailoverTries = 5
)

var validSorts = []vpn.SortField{vpn.SortByScore, vpn.SortBySpeed, vpn.SortByPing, vpn.SortByCountry, vpn.SortBySessions, vpn.SortByUptime}

func runCLI(args []string, cfg *config.Config, store *vpn.Store, connector *vpn.Connector) int {
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch sub {
	case "list", "ls":
		return cliList(rest, store)
	case "countries":
		return cliCountries(rest, store)
	case "connect", "up":
		return cliConnect(rest, cfg, store, connector)
	case "ip", "check-ip":
		return cliIPCheck()
	case "doctor", "check":
		return cliDoctor(cfg, store)
	case "version", "-v", "--version":
		fmt.Printf("LibreGate %s\n", Version)
		return exitOK
	case "help", "-h", "--help":
		if len(rest) > 0 && !strings.EqualFold(rest[0], "help") {
			return runCLI([]string{rest[0], "-h"}, cfg, store, connector)
		}
		printCLIHelp()
		return exitOK
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q. Run 'libregate help' for usage.\n", args[0])
		return exitUsage
	}
}

func printCLIHelp() {
	fmt.Printf(`LibreGate %s: free VPN Gate client

Usage:
  libregate                    Launch the desktop app
  libregate <command> [args]   Run in the terminal

Commands:
  list [COUNTRY]      List relays, best first                    (alias: ls)
  countries           List countries that have relays
  connect [TARGET]    Connect to the best relay. TARGET is a     (alias: up)
                      country name/code, server IP or hostname
  ip                  Show your public IP and location
  doctor              Check OpenVPN, config and server cache
  version             Print version
  help [COMMAND]      Show flags for a command

Examples:
  libregate list jp --ping --sort ping
  libregate connect japan
  libregate connect 219.100.37.84 --verbose
  libregate list --json | jq '.[0].ip'
`, Version)
}

// newFlagSet builds a subcommand FlagSet with a friendly usage message.
func newFlagSet(name, synopsis, desc string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() {
		out := fs.Output()
		fmt.Fprintf(out, "Usage: libregate %s %s\n\n%s\n", name, synopsis, desc)
		hasFlags := false
		fs.VisitAll(func(*flag.Flag) { hasFlags = true })
		if hasFlags {
			fmt.Fprintln(out, "\nFlags:")
			fs.PrintDefaults()
		}
	}
	return fs
}

// parseArgs parses flags while allowing them before or after positional arguments
// (e.g. "connect jp --verbose" and "connect --verbose jp" behave the same).
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

// flagExitCode maps a flag parse error to an exit code (-h/--help is not an error).
func flagExitCode(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	return exitUsage
}

// matchesCountry matches a 2-letter code exactly or a (partial) country name, case-insensitively.
func matchesCountry(s vpn.Server, c string) bool {
	c = strings.TrimSpace(c)
	if c == "" {
		return true
	}
	if strings.EqualFold(s.CountryCode, c) {
		return true
	}
	return len(c) > 2 && strings.Contains(strings.ToLower(s.Country), strings.ToLower(c))
}

func filterCountry(servers []vpn.Server, country string) []vpn.Server {
	if strings.TrimSpace(country) == "" {
		return servers
	}
	out := make([]vpn.Server, 0, len(servers))
	for _, s := range servers {
		if matchesCountry(s, country) {
			out = append(out, s)
		}
	}
	return out
}

func validateProto(p string) (string, error) {
	p = strings.ToUpper(strings.TrimSpace(p))
	if p != "" && p != "TCP" && p != "UDP" {
		return "", fmt.Errorf("invalid --proto %q (use TCP or UDP)", p)
	}
	return p, nil
}

// loadServers returns cached servers when fresh, otherwise fetches from VPN Gate.
// If fetching fails, it falls back to a stale cache rather than failing outright.
func loadServers(ctx context.Context, store *vpn.Store, forceRefresh bool) ([]vpn.Server, error) {
	cache, _ := store.LoadCache()
	if forceRefresh || len(cache.Servers) == 0 || time.Since(cache.FetchedAt) >= cacheTTL {
		fmt.Fprintln(os.Stderr, "Fetching server list from VPN Gate...")
		fresh, err := store.Fetch(ctx)
		switch {
		case err == nil:
			cache = fresh
		case len(cache.Servers) > 0:
			fmt.Fprintf(os.Stderr, "Warning: refresh failed (%v); using cached list from %s.\n", err, ago(cache.FetchedAt))
		default:
			return nil, fmt.Errorf("could not fetch server list: %w (check your network, or set a mirror/proxy in Settings)", err)
		}
	}
	custom, _ := store.LoadCustomServers()
	return append(custom, cache.Servers...), nil
}

func cliList(args []string, store *vpn.Store) int {
	fs := newFlagSet("list", "[COUNTRY] [flags]", "List available VPN Gate relays. COUNTRY is a 2-letter code or (partial) name.")
	country := fs.String("country", "", "filter by country code or name (same as COUNTRY)")
	proto := fs.String("proto", "", "filter by protocol: TCP or UDP")
	sortBy := fs.String("sort", "score", "sort by: score, speed, ping, country, sessions, uptime")
	limit := fs.Int("limit", 25, "max servers to show (0 = all)")
	refresh := fs.Bool("refresh", false, "ignore the cache and fetch a fresh list")
	probePing := fs.Bool("ping", false, "measure latency from this machine with an OpenVPN handshake (TCP or UDP)")
	asJSON := fs.Bool("json", false, "print JSON instead of a table")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagExitCode(err)
	}
	if len(pos) > 0 && *country == "" {
		*country = strings.Join(pos, " ")
	}
	protoFilter, err := validateProto(*proto)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return exitUsage
	}
	field := vpn.SortField(strings.ToLower(strings.TrimSpace(*sortBy)))
	if !slices.Contains(validSorts, field) {
		fmt.Fprintf(os.Stderr, "Error: invalid --sort %q (use score, speed, ping, country, sessions or uptime)\n", *sortBy)
		return exitUsage
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	servers, err := loadServers(ctx, store, *refresh)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return exitError
	}

	asc := field == vpn.SortByPing || field == vpn.SortByCountry
	filtered := vpn.FilterAndSort(filterCountry(servers, *country), vpn.FilterOptions{
		Protocol: protoFilter,
		SortBy:   field,
		SortAsc:  asc,
	})
	total := len(filtered)
	if total == 0 {
		fmt.Fprintln(os.Stderr, "No servers match your filters. Try 'libregate countries' to see what's available.")
		return exitError
	}
	if *limit > 0 && len(filtered) > *limit {
		filtered = filtered[:*limit]
	}

	if *probePing {
		fmt.Fprintf(os.Stderr, "Measuring latency to %d servers...\n", len(filtered))
		var mu sync.Mutex
		latencies := make(map[string]int, len(filtered))
		vpn.ProbeLatencies(ctx, filtered, 16, func(key string, ms int) {
			mu.Lock()
			latencies[key] = ms
			mu.Unlock()
		})
		for i := range filtered {
			filtered[i].LocalPingMs = latencies[filtered[i].Key()]
		}
		if field == vpn.SortByPing {
			filtered = vpn.FilterAndSort(filtered, vpn.FilterOptions{SortBy: vpn.SortByPing, SortAsc: true})
		}
	}

	if *asJSON {
		type jsonServer struct {
			vpn.Server
			OpenVPNBase64 string `json:"openvpn_base64,omitempty"` // shadows the embedded field to keep output small
		}
		out := make([]jsonServer, len(filtered))
		for i, s := range filtered {
			out[i] = jsonServer{Server: s}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			return exitError
		}
		return exitOK
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "CODE\tCOUNTRY\tHOSTNAME\tIP\tPROTO\tSPEED\tPING\tUPTIME\tSCORE")
	for _, s := range filtered {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			s.CountryCode, s.Country, s.Hostname, s.IP, s.ProtocolDisplay(),
			vpn.FormatSpeed(s.SpeedBps), vpn.FormatServerPing(s),
			vpn.FormatUptime(s.UptimeMs), vpn.FormatScore(s.Score))
	}
	_ = w.Flush()
	fmt.Fprintf(os.Stderr, "\nShowing %d of %d servers. Connect with: libregate connect <IP>\n", len(filtered), total)
	if !*probePing {
		fmt.Fprintln(os.Stderr, "PING is the figure VPN Gate lists, not measured from here; add --ping to measure yours.")
	}
	return exitOK
}

func cliCountries(args []string, store *vpn.Store) int {
	fs := newFlagSet("countries", "[flags]", "List countries that currently have VPN Gate relays.")
	refresh := fs.Bool("refresh", false, "ignore the cache and fetch a fresh list")
	if _, err := parseArgs(fs, args); err != nil {
		return flagExitCode(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	servers, err := loadServers(ctx, store, *refresh)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return exitError
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "CODE\tCOUNTRY\tSERVERS")
	for _, c := range vpn.UniqueCountries(servers) {
		fmt.Fprintf(w, "%s\t%s\t%d\n", c.Code, c.Name, c.Count)
	}
	_ = w.Flush()
	return exitOK
}

func cliConnect(args []string, cfg *config.Config, store *vpn.Store, connector *vpn.Connector) int {
	snap := cfg.Snapshot()
	fs := newFlagSet("connect", "[TARGET] [flags]",
		"Connect to the best relay and stay connected until Ctrl+C.\n"+
			"TARGET is a server IP/hostname, or a country code/name. Without TARGET,\n"+
			"your preferred country from Settings is used (or the best relay worldwide).")
	country := fs.String("country", snap.PreferredCountry, "preferred country code or name")
	proto := fs.String("proto", "", "filter by protocol: TCP or UDP")
	ip := fs.String("ip", "", "connect to this exact server IP or hostname")
	failover := fs.Bool("failover", snap.AutoFailover, fmt.Sprintf("try up to %d servers if one fails (disable with --failover=false)", maxFailoverTries))
	timeoutSec := fs.Int("timeout", snap.ConnectTimeoutSec, "per-server connection timeout in seconds")
	refresh := fs.Bool("refresh", false, "ignore the cache and fetch a fresh list")
	verbose := fs.Bool("verbose", false, "stream OpenVPN logs to stderr")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagExitCode(err)
	}
	protoFilter, err := validateProto(*proto)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return exitUsage
	}
	if *timeoutSec <= 0 {
		fmt.Fprintln(os.Stderr, "Error: --timeout must be greater than 0")
		return exitUsage
	}

	vpn.CleanupStaleRuntimeFiles()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fetchCtx, fetchCancel := context.WithTimeout(ctx, 45*time.Second)
	servers, err := loadServers(fetchCtx, store, *refresh)
	fetchCancel()
	if err != nil {
		if ctx.Err() != nil {
			return exitInterrupted
		}
		fmt.Fprintln(os.Stderr, "Error:", err)
		return exitError
	}

	// Resolve TARGET: an exact server match wins; otherwise treat it as a country.
	target, exact := strings.TrimSpace(*ip), true
	if target == "" && len(pos) > 0 {
		target, exact = strings.Join(pos, " "), false
	}
	var candidates []vpn.Server
	if target != "" {
		for _, s := range servers {
			if strings.EqualFold(s.IP, target) || strings.EqualFold(s.Hostname, target) {
				candidates = []vpn.Server{s}
				break
			}
		}
		if len(candidates) == 0 && exact {
			fmt.Fprintf(os.Stderr, "Error: server %q not found. Run 'libregate list' to see available servers.\n", target)
			return exitError
		}
		if len(candidates) == 0 {
			*country = target
		}
	}
	if len(candidates) == 0 {
		pool := vpn.FilterAndSort(filterCountry(servers, *country), vpn.FilterOptions{Protocol: protoFilter})
		candidates = vpn.RankedServers(pool)
		if len(candidates) == 0 {
			fmt.Fprintf(os.Stderr, "Error: no servers match country %q. Run 'libregate countries' to see what's available.\n", *country)
			return exitError
		}
	}
	tries := 1
	if *failover {
		tries = min(len(candidates), maxFailoverTries)
	}
	candidates = candidates[:tries]

	// Print state transitions; signal `ended` once an established session stops.
	var (
		printMu   sync.Mutex
		last      vpn.Status
		armed     atomic.Bool
		hinted    bool
		ended     = make(chan vpn.Status, 1)
		stopped   = func(s vpn.ConnectionState) bool { return s == vpn.StateDisconnected || s == vpn.StateError }
		signalEnd = func(st vpn.Status) {
			select {
			case ended <- st:
			default:
			}
		}
	)
	connector.SetStatusHandler(func(st vpn.Status) {
		printMu.Lock()
		defer printMu.Unlock()
		if armed.Load() && stopped(st.State) {
			signalEnd(st)
		}
		if st.State == last.State && st.Detail == last.Detail && st.PublicIP == last.PublicIP {
			return
		}
		prev := last
		last = st
		ts := time.Now().Format("15:04:05")
		switch {
		case st.State == vpn.StateConnected && prev.State == vpn.StateConnected && st.PublicIP != prev.PublicIP:
			fmt.Printf("[%s] Public IP verified: %s\n", ts, st.PublicIP)
			return
		case st.State == vpn.StateConnected && prev.State == vpn.StateConnected:
			return
		}
		where := ""
		if st.Server != nil {
			where = fmt.Sprintf(" %s (%s)", st.Server.Country, st.Server.IP)
		}
		detail := st.Detail
		if st.State == vpn.StateConnected {
			detail = "tunnel IP " + st.LocalIP
		}
		if detail != "" {
			detail = ": " + detail
		}
		fmt.Printf("[%s] %s%s%s\n", ts, st.State, where, detail)
		if st.State == vpn.StateConnected && !hinted {
			hinted = true
			if st.Warning != "" {
				fmt.Printf("Warning: %s\n", st.Warning)
			}
			fmt.Println("Press Ctrl+C to disconnect.")
		}
	})
	if *verbose {
		connector.SetLogHandler(func(e vpn.LogEntry) {
			printMu.Lock()
			defer printMu.Unlock()
			fmt.Fprintf(os.Stderr, "  %s %-5s %s\n", e.Time.Format("15:04:05"), e.Level, e.Message)
		})
	}

	opts := vpn.ConnectOptions{
		VPNCommand:        snap.VPNCommand,
		LegacyCiphers:     snap.LegacyCiphers,
		DNSLeakProtection: snap.DNSLeakProtection,
		BlockIPv6:         snap.BlockIPv6,
		ConnectTimeout:    time.Duration(*timeoutSec) * time.Second,
		ExtraArgs:         snap.ExtraArgs,
	}

	if tries > 1 {
		fmt.Printf("Trying up to %d servers (best first)...\n", tries)
	}
	// ConnectWithFailover blocks until the tunnel is up, every candidate failed, or ctx is cancelled.
	if err := connector.ConnectWithFailover(ctx, candidates, opts); err != nil {
		if ctx.Err() != nil || errors.Is(err, vpn.ErrCancelled) {
			fmt.Println("\nCancelled.")
			return exitInterrupted
		}
		fmt.Fprintf(os.Stderr, "Connection failed: %v\n", err)
		if !*verbose {
			fmt.Fprintln(os.Stderr, "Tip: re-run with --verbose to see OpenVPN logs, or 'libregate doctor' to check your setup.")
		}
		return exitError
	}
	armed.Store(true)
	if st := connector.Status(); stopped(st.State) {
		signalEnd(st) // session ended (e.g. auth cancelled) before we started watching
	}

	select {
	case <-ctx.Done():
		final := connector.Status()
		fmt.Println("\nDisconnecting...")
		_ = connector.Disconnect()
		printSessionSummary(final)
		return exitOK
	case st := <-ended:
		_ = connector.Disconnect()
		printSessionSummary(st)
		fmt.Fprintln(os.Stderr, "VPN session ended unexpectedly.")
		return exitError
	}
}

// ago formats a past time as a short relative age, e.g. "just now" or "3h12m0s ago".
func ago(t time.Time) string {
	d := time.Since(t)
	if d < time.Minute {
		return "just now"
	}
	return d.Round(time.Minute).String() + " ago"
}

func printSessionSummary(st vpn.Status) {
	if st.ConnectedAt.IsZero() {
		return
	}
	fmt.Printf("Session %s, %s down, %s up.\n",
		vpn.FormatDuration(time.Since(st.ConnectedAt)), vpn.FormatBytes(st.BytesIn), vpn.FormatBytes(st.BytesOut))
}

func cliIPCheck() int {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	info := vpn.FetchIPInfo(ctx)
	if info.IP == "" {
		fmt.Fprintln(os.Stderr, "Error: could not determine your public IP (are you online?).")
		return exitError
	}
	fmt.Printf("Public IP: %s\n", info.IP)
	if info.Country != "" {
		if info.City != "" {
			fmt.Printf("Location:  %s, %s\n", info.City, info.Country)
		} else {
			fmt.Printf("Location:  %s\n", info.Country)
		}
	}
	if info.Org != "" {
		fmt.Printf("ISP / Org: %s\n", info.Org)
	}
	return exitOK
}

func cliDoctor(cfg *config.Config, store *vpn.Store) int {
	code := exitOK
	snap := cfg.Snapshot()

	if bin, ver, err := vpn.CheckOpenVPN(snap.VPNCommand); err != nil {
		code = exitError
		fmt.Printf("✗ OpenVPN    not found: %v\n", err)
		fmt.Printf("             install it with: %s\n", openVPNInstallHint())
	} else {
		fmt.Printf("✓ OpenVPN    %s (%s)\n", ver, bin)
		switch ok, msg := vpn.DNSProtectionStatus(snap.VPNCommand); {
		case !snap.DNSLeakProtection:
			fmt.Println("• DNS        leak protection is turned off in Settings")
		case ok:
			fmt.Println("✓ DNS        leak protection available")
		default:
			fmt.Printf("✗ DNS        %s\n", msg)
		}
	}

	if p := cfg.Path(); p == "" {
		fmt.Println("• Config     using defaults")
	} else if _, err := os.Stat(p); err != nil {
		fmt.Printf("• Config     using defaults (%s not created yet)\n", p)
	} else {
		fmt.Printf("✓ Config     %s\n", p)
	}

	cache, err := store.LoadCache()
	switch {
	case err != nil:
		fmt.Printf("✗ Cache      unreadable: %v (run 'libregate list --refresh')\n", err)
	case len(cache.Servers) == 0:
		fmt.Println("• Cache      empty (run 'libregate list' to fetch servers)")
	default:
		fmt.Printf("✓ Cache      %d servers, updated %s\n", len(cache.Servers), ago(cache.FetchedAt))
	}
	if custom, _ := store.LoadCustomServers(); len(custom) > 0 {
		fmt.Printf("✓ Imported   %d custom .ovpn profiles\n", len(custom))
	}
	if snap.ProxyURL != "" || len(snap.MirrorURLs) > 0 {
		fmt.Printf("• Network    proxy configured: %t, custom mirrors: %d\n", snap.ProxyURL != "", len(snap.MirrorURLs))
	}
	return code
}

func openVPNInstallHint() string {
	switch runtime.GOOS {
	case "darwin":
		return "brew install openvpn"
	case "windows":
		return "winget install OpenVPNTechnologies.OpenVPN"
	case "linux":
		return "sudo apt install openvpn  (or dnf / pacman / zypper)"
	default:
		return "your system package manager (e.g. pkg install openvpn)"
	}
}
