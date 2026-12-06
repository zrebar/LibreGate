package vpngate

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultAPIURL is the official VPN Gate CSV server list endpoint (HTTPS).
	DefaultAPIURL = "https://www.vpngate.net/api/iphone/"
	// FallbackAPIURL is an unencrypted fallback used only when explicitly opted in.
	FallbackAPIURL = "http://www.vpngate.net/api/iphone/"
)

// ClientOptions configures how Client connects to VPN Gate endpoints and mirrors.
type ClientOptions struct {
	// MirrorURLs are tried in order before the default official endpoint.
	MirrorURLs []string
	// AllowHTTPFallback enables falling back to plain HTTP if HTTPS fails.
	AllowHTTPFallback bool
	// ProxyURL specifies an optional HTTP, HTTPS, or SOCKS5 proxy for API requests.
	ProxyURL string
	// Timeout overrides the default 20-second HTTP request timeout.
	Timeout time.Duration
}

// Server represents a single VPN relay returned by the VPN Gate API.
type Server struct {
	HostName                string
	IP                      string
	Score                   int
	Ping                    int
	Speed                   int64
	CountryLong             string
	CountryShort            string
	NumVPNSessions          int
	Uptime                  int64
	TotalUsers              int64
	TotalTraffic            int64
	LogType                 string
	Operator                string
	Message                 string
	OpenVPNConfigDataBase64 string
}

// Client fetches public VPN server lists from VPN Gate.
type Client struct {
	httpClient *http.Client
	urls       []string
}

// NewClient creates a VPN Gate API client using HTTPS by default.
func NewClient() *Client {
	c, _ := NewClientWithOptions(ClientOptions{})
	return c
}

// NewClientWithOptions creates a VPN Gate API client with custom mirrors, proxy, and fallback settings.
func NewClientWithOptions(opts ClientOptions) (*Client, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxyStr := strings.TrimSpace(opts.ProxyURL); proxyStr != "" {
		parsed, err := url.Parse(proxyStr)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return nil, fmt.Errorf("invalid proxy URL %q: expected scheme://host:port", proxyStr)
		}
		transport.Proxy = http.ProxyURL(parsed)
	}

	urls := make([]string, 0, len(opts.MirrorURLs)+2)
	seen := make(map[string]bool)
	addURL := func(raw string) {
		u := strings.TrimSpace(raw)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		urls = append(urls, u)
	}

	for _, m := range opts.MirrorURLs {
		addURL(m)
	}
	addURL(DefaultAPIURL)
	if opts.AllowHTTPFallback {
		addURL(FallbackAPIURL)
	}

	return &Client{
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
		urls: urls,
	}, nil
}

// NewClientWithURL creates a client targeting a custom endpoint (useful for tests or mirrors).
func NewClientWithURL(apiURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{
		httpClient: httpClient,
		urls:       []string{apiURL},
	}
}

// GetServers fetches and parses the current VPN Gate server list.
func (c *Client) GetServers(ctx context.Context) ([]Server, error) {
	var lastErr error
	for _, u := range c.urls {
		servers, err := c.fetchURL(ctx, u)
		if err == nil {
			return servers, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, fmt.Errorf("failed to fetch VPN Gate server list: %w", lastErr)
}

func (c *Client) fetchURL(ctx context.Context, apiURL string) ([]Server, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LibreGate/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected HTTP status %d from %s", resp.StatusCode, apiURL)
	}

	return ParseCSV(resp.Body)
}

// ParseCSV parses the VPN Gate CSV format, skipping comments, header rows, and malformed entries.
func ParseCSV(r io.Reader) ([]Server, error) {
	reader := csv.NewReader(r)
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	var servers []Server
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("csv read error: %w", err)
		}
		if len(record) == 0 {
			continue
		}

		first := strings.TrimSpace(record[0])
		if first == "" || strings.HasPrefix(first, "*") || strings.HasPrefix(first, "#") {
			continue
		}

		server, ok := parseRecord(record)
		if !ok {
			continue
		}
		servers = append(servers, server)
	}

	return servers, nil
}

func parseRecord(record []string) (Server, bool) {
	if len(record) < 15 {
		return Server{}, false
	}

	ip := strings.TrimSpace(record[1])
	ovpn := strings.TrimSpace(record[14])
	if ip == "" || ovpn == "" {
		return Server{}, false
	}

	score, _ := strconv.Atoi(strings.TrimSpace(record[2]))
	ping, _ := strconv.Atoi(strings.TrimSpace(record[3]))
	speed, _ := strconv.ParseInt(strings.TrimSpace(record[4]), 10, 64)
	sessions, _ := strconv.Atoi(strings.TrimSpace(record[7]))
	uptime, _ := strconv.ParseInt(strings.TrimSpace(record[8]), 10, 64)
	totalUsers, _ := strconv.ParseInt(strings.TrimSpace(record[9]), 10, 64)
	totalTraffic, _ := strconv.ParseInt(strings.TrimSpace(record[10]), 10, 64)

	return Server{
		HostName:                strings.TrimSpace(record[0]),
		IP:                      ip,
		Score:                   score,
		Ping:                    ping,
		Speed:                   speed,
		CountryLong:             strings.TrimSpace(record[5]),
		CountryShort:            strings.ToUpper(strings.TrimSpace(record[6])),
		NumVPNSessions:          sessions,
		Uptime:                  uptime,
		TotalUsers:              totalUsers,
		TotalTraffic:            totalTraffic,
		LogType:                 strings.TrimSpace(record[11]),
		Operator:                strings.TrimSpace(record[12]),
		Message:                 strings.TrimSpace(record[13]),
		OpenVPNConfigDataBase64: ovpn,
	}, true
}
