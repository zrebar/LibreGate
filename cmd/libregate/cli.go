package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/vpn"
)

func runCLI(args []string, cfg *config.Config, store *vpn.Store, connector *vpn.Connector) int {
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "list", "ls":
		return cliList(args[1:], store)
	case "connect", "up":
		return cliConnect(args[1:], cfg, store, connector)
	case "ip", "check-ip":
		return cliIPCheck()
	case "version", "-v", "--version":
		fmt.Printf("LibreGate %s\n", Version)
		return 0
	case "help", "-h", "--help":
		printCLIHelp()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", args[0])
		printCLIHelp()
		return 2
	}
}

func printCLIHelp() {
	fmt.Printf(`LibreGate %s — Free & Open Source VPN Gate Client

Usage:
  libregate                       Launch the desktop GUI
  libregate list [flags]          List available VPN Gate relays
  libregate connect [flags]       Connect to a relay in headless CLI mode
  libregate ip                    Check your current public IP & geolocation
  libregate version               Print version and exit

Examples:
  libregate list --country Japan --proto TCP --limit 15
  libregate list --country US --ping
  libregate connect --country JP --failover
  libregate connect --ip 219.100.37.84
`, Version)
}

func loadOrFetchServers(ctx context.Context, store *vpn.Store, forceRefresh bool) ([]vpn.Server, error) {
	var remote []vpn.Server
	if !forceRefresh {
		if cache, err := store.LoadCache(); err == nil && len(cache.Servers) > 0 && time.Since(cache.FetchedAt) < 15*time.Minute {
			remote = cache.Servers
		}
	}
	if len(remote) == 0 {
		fmt.Fprintln(os.Stderr, "Fetching server list from VPN Gate...")
		cache, err := store.Fetch(ctx)
		if err != nil {
			return nil, err
		}
		remote = cache.Servers
	}
	custom, _ := store.LoadCustomServers()
	if len(custom) > 0 {
		return append(custom, remote...), nil
	}
	return remote, nil
}

func cliList(args []string, store *vpn.Store) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	country := fs.String("country", "", "Filter by country name or 2-letter code (e.g. Japan or JP)")
	proto := fs.String("proto", "", "Filter by protocol (TCP or UDP)")
	sortBy := fs.String("sort", "score", "Sort by: score, speed, ping, country, sessions, uptime")
	limit := fs.Int("limit", 25, "Maximum number of servers to display (0 = all)")
	refresh := fs.Bool("refresh", false, "Force refresh server list from VPN Gate")
	probePing := fs.Bool("ping", false, "Measure real client-side TCP latency for listed servers")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	servers, err := loadOrFetchServers(ctx, store, *refresh)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	// Support both country name and 2-letter country code in CLI.
	countryFilter := strings.TrimSpace(*country)
	query := ""
	if len(countryFilter) == 2 {
		query = countryFilter
		countryFilter = ""
	}

	field := vpn.SortField(strings.ToLower(*sortBy))
	asc := field == vpn.SortByPing || field == vpn.SortByCountry

	filtered := vpn.FilterAndSort(servers, vpn.FilterOptions{
		Query:    query,
		Country:  countryFilter,
		Protocol: *proto,
		SortBy:   field,
		SortAsc:  asc,
	})
	if len(query) == 2 {
		exact := filtered[:0]
		for _, s := range filtered {
			if strings.EqualFold(s.CountryCode, query) {
				exact = append(exact, s)
			}
		}
		filtered = exact
	}

	if *limit > 0 && len(filtered) > *limit {
		filtered = filtered[:*limit]
	}

	if *probePing && len(filtered) > 0 {
		fmt.Fprintf(os.Stderr, "Probing local TCP latency for %d servers...\n", len(filtered))
		latencies := make(map[string]int, len(filtered))
		vpn.ProbeLatencies(ctx, filtered, 16, func(key string, ms int) {
			if ms > 0 {
				latencies[key] = ms
			}
		})
		for i := range filtered {
			if ms, ok := latencies[filtered[i].Key()]; ok {
				filtered[i].LocalPingMs = ms
			}
		}
		if field == vpn.SortByPing {
			filtered = vpn.FilterAndSort(filtered, vpn.FilterOptions{SortBy: vpn.SortByPing, SortAsc: true})
		}
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "CODE\tCOUNTRY\tHOSTNAME\tIP\tPROTO\tSPEED\tPING\tSCORE")
	for _, s := range filtered {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			s.CountryCode,
			s.Country,
			s.Hostname,
			s.IP,
			s.ProtocolDisplay(),
			vpn.FormatSpeed(s.SpeedBps),
			vpn.FormatPing(s.EffectivePingMs()),
			vpn.FormatScore(s.Score),
		)
	}
	_ = w.Flush()
	return 0
}

func cliConnect(args []string, cfg *config.Config, store *vpn.Store, connector *vpn.Connector) int {
	snap := cfg.Snapshot()
	fs := flag.NewFlagSet("connect", flag.ContinueOnError)
	country := fs.String("country", snap.PreferredCountry, "Preferred country name or 2-letter code")
	proto := fs.String("proto", "", "Filter by protocol (TCP or UDP)")
	ip := fs.String("ip", "", "Connect directly to a specific server IP or hostname")
	failover := fs.Bool("failover", snap.AutoFailover, "Automatically fail over to next best server on error/timeout")
	timeoutSec := fs.Int("timeout", snap.ConnectTimeoutSec, "Connection timeout in seconds")
	refresh := fs.Bool("refresh", false, "Force refresh server list before connecting")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	vpn.CleanupStaleRuntimeFiles()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fetchCtx, fetchCancel := context.WithTimeout(ctx, 25*time.Second)
	servers, err := loadOrFetchServers(fetchCtx, store, *refresh)
	fetchCancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	var candidates []vpn.Server
	if targetIP := strings.TrimSpace(*ip); targetIP != "" {
		for _, s := range servers {
			if strings.EqualFold(s.IP, targetIP) || strings.EqualFold(s.Hostname, targetIP) {
				candidates = append(candidates, s)
				break
			}
		}
		if len(candidates) == 0 {
			fmt.Fprintf(os.Stderr, "Server %q not found in server list.\n", targetIP)
			return 1
		}
	} else {
		pool := servers
		if p := strings.TrimSpace(*proto); p != "" {
			pool = vpn.FilterAndSort(pool, vpn.FilterOptions{Protocol: p})
		}
		if c := strings.TrimSpace(*country); c != "" {
			var matched []vpn.Server
			for _, s := range pool {
				if strings.EqualFold(s.Country, c) || strings.EqualFold(s.CountryCode, c) {
					matched = append(matched, s)
				}
			}
			pool = matched
		}
		candidates = vpn.RankedServers(pool)
		if len(candidates) == 0 {
			fmt.Fprintln(os.Stderr, "No matching servers found.")
			return 1
		}
	}

	var lastState vpn.ConnectionState
	var lastPublicIP string
	connector.SetStatusHandler(func(st vpn.Status) {
		if st.State != lastState || (st.PublicIP != "" && st.PublicIP != lastPublicIP) {
			lastState = st.State
			if st.PublicIP != "" {
				lastPublicIP = st.PublicIP
			}
			srvDesc := ""
			if st.Server != nil {
				srvDesc = fmt.Sprintf(" [%s - %s]", st.Server.Country, st.Server.IP)
			}
			extra := st.Detail
			if st.State == vpn.StateConnected && st.PublicIP != "" {
				extra = fmt.Sprintf("Tunnel IP: %s | Verified Public IP: %s", st.LocalIP, st.PublicIP)
			}
			fmt.Printf("[%s] %s%s — %s\n", time.Now().Format("15:04:05"), st.State.String(), srvDesc, extra)
		}
	})

	opts := vpn.ConnectOptions{
		VPNCommand:        snap.VPNCommand,
		LegacyCiphers:     snap.LegacyCiphers,
		DNSLeakProtection: snap.DNSLeakProtection,
		ConnectTimeout:    time.Duration(*timeoutSec) * time.Second,
		ExtraArgs:         snap.ExtraArgs,
	}

	var connErr error
	if *failover && len(candidates) > 1 {
		connErr = connector.ConnectWithFailover(ctx, candidates, opts)
	} else {
		connErr = connector.Connect(candidates[0], opts)
	}
	if connErr != nil {
		fmt.Fprintf(os.Stderr, "Connection failed: %v\n", connErr)
		return 1
	}

	fmt.Println("Press Ctrl+C to disconnect.")
	<-ctx.Done()
	fmt.Println("\nDisconnecting...")
	_ = connector.Disconnect()
	return 0
}

func cliIPCheck() int {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	info := vpn.FetchIPInfo(ctx)
	if info.IP == "" {
		fmt.Fprintln(os.Stderr, "Failed to resolve external IP address.")
		return 1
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
	return 0
}
