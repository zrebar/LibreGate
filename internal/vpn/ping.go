package vpn

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"
)

// ProbeServerLatency measures the TCP handshake latency from the local machine to a server.
// Returns the round-trip time in milliseconds, or 0 if unreachable.
func ProbeServerLatency(ctx context.Context, srv Server, timeout time.Duration) int {
	if srv.IP == "" {
		return 0
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}

	port := srv.Port
	if port <= 0 {
		port = 443
	}
	addr := net.JoinHostPort(srv.IP, strconv.Itoa(port))

	dialer := net.Dialer{Timeout: timeout}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		// If the server is UDP-only, try TCP 443 as a secondary reachability/RTT probe.
		if srv.Protocol == "UDP" && port != 443 && ctx.Err() == nil {
			start = time.Now()
			conn, err = dialer.DialContext(ctx, "tcp", net.JoinHostPort(srv.IP, "443"))
		}
		if err != nil {
			return 0
		}
	}
	ms := int(time.Since(start).Milliseconds())
	_ = conn.Close()
	if ms < 1 {
		ms = 1
	}
	return ms
}

// ProbeLatencies concurrently measures local TCP latency for a slice of servers.
// onResult is invoked for each server as soon as its measurement finishes (ms == 0 means unreachable).
func ProbeLatencies(ctx context.Context, servers []Server, concurrency int, onResult func(key string, ms int)) {
	if len(servers) == 0 {
		return
	}
	if concurrency <= 0 {
		concurrency = 16
	}
	if concurrency > len(servers) {
		concurrency = len(servers)
	}

	jobs := make(chan Server)
	var wg sync.WaitGroup
	for range concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for srv := range jobs {
				if ctx.Err() != nil {
					return
				}
				ms := ProbeServerLatency(ctx, srv, 2*time.Second)
				if ctx.Err() != nil {
					return
				}
				if onResult != nil {
					onResult(srv.Key(), ms)
				}
			}
		}()
	}

	for _, srv := range servers {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return
		case jobs <- srv:
		}
	}
	close(jobs)
	wg.Wait()
}
