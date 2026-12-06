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

var ipEndpoints = []string{
	"https://api.ipify.org",
	"https://icanhazip.com",
}

// IPInfo holds verified external IP address and optional geolocation/ISP metadata.
type IPInfo struct {
	IP      string
	Country string
	City    string
	Org     string
}

// FetchPublicIP resolves the current external IP address with a short timeout.
func FetchPublicIP(ctx context.Context) string {
	client := &http.Client{Timeout: 5 * time.Second}
	for _, endpoint := range ipEndpoints {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			continue
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 128))
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			continue
		}
		candidate := strings.TrimSpace(string(body))
		if net.ParseIP(candidate) != nil {
			return candidate
		}
	}
	return ""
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
