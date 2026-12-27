package vpn

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// IPv4-only endpoints, so the result can be compared with the relay's IPv4 address.
var ipEndpoints = []string{
	"https://api.ipify.org",
	"https://ipv4.icanhazip.com",
}

// ipv6Endpoint only answers over IPv6, so any answer means IPv6 traffic reaches the internet.
const ipv6Endpoint = "https://api6.ipify.org"

// IPInfo holds verified external IP address and optional geolocation/ISP metadata.
type IPInfo struct {
	IP      string
	Country string
	City    string
	Org     string
}

// FetchPublicIP resolves the current external IPv4 address with a short timeout.
func FetchPublicIP(ctx context.Context) string {
	for _, endpoint := range ipEndpoints {
		if ip := fetchIP(ctx, endpoint); ip != nil && ip.To4() != nil {
			return ip.String()
		}
	}
	return ""
}

// FetchPublicIPv6 returns the external IPv6 address if this machine can reach the internet
// over IPv6, or "" if it cannot (which is what you want while IPv6 is blocked).
func FetchPublicIPv6(ctx context.Context) string {
	if ip := fetchIP(ctx, ipv6Endpoint); ip != nil && ip.To4() == nil {
		return ip.String()
	}
	return ""
}

func fetchIP(ctx context.Context, endpoint string) net.IP {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil
	}
	return net.ParseIP(strings.TrimSpace(string(body)))
}

// TunnelVerdict is the outcome of comparing the public IP with the VPN relay.
type TunnelVerdict int

const (
	// TunnelUnconfirmed means the public IP is neither the relay's nor the known direct IP.
	TunnelUnconfirmed TunnelVerdict = iota
	// TunnelVerified means traffic exits from the relay's own address.
	TunnelVerified
	// TunnelLeaking means traffic still exits from the user's normal (direct) address.
	TunnelLeaking
)

// CheckTunnel decides whether traffic goes through the relay. directIP is the public IP seen
// while disconnected, if known. A matching country proves nothing: the relay may be in the
// user's own country.
func CheckTunnel(publicIP, relayIP, directIP string) TunnelVerdict {
	switch {
	case publicIP == "":
		return TunnelUnconfirmed
	case publicIP == relayIP:
		return TunnelVerified
	case directIP != "" && publicIP == directIP:
		return TunnelLeaking
	default:
		return TunnelUnconfirmed
	}
}

// FetchIPInfo resolves the external IP plus country/city/ISP metadata for leak verification.
func FetchIPInfo(ctx context.Context) IPInfo {
	client := &http.Client{Timeout: 6 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://ipwho.is/", nil)
	if err == nil {
		resp, err := client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var payload struct {
					Success    bool   `json:"success"`
					IP         string `json:"ip"`
					Country    string `json:"country"`
					City       string `json:"city"`
					Connection struct {
						ISP string `json:"isp"`
						Org string `json:"org"`
					} `json:"connection"`
				}
				if err := json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&payload); err == nil && payload.Success && net.ParseIP(payload.IP) != nil {
					org := payload.Connection.ISP
					if org == "" {
						org = payload.Connection.Org
					}
					return IPInfo{
						IP:      payload.IP,
						Country: payload.Country,
						City:    payload.City,
						Org:     org,
					}
				}
			}
		}
	}

	// Fallback to plain IP endpoints.
	return IPInfo{IP: FetchPublicIP(ctx)}
}
