package vpn

import (
	"context"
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
