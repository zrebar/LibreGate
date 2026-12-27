package vpn

import (
	"fmt"
	"time"
)

// Server represents a VPN Gate relay enriched with OpenVPN config metadata.
type Server struct {
	IP            string `json:"ip"`
	Hostname      string `json:"hostname"`
	Country       string `json:"country"`
	CountryCode   string `json:"country_code"`
	SpeedBps      int64  `json:"speed_bps"`
	PingMs        int    `json:"ping_ms"`
	LocalPingMs   int    `json:"local_ping_ms,omitempty"`
	Score         int    `json:"score"`
	Sessions      int    `json:"sessions"`
	UptimeMs      int64  `json:"uptime_ms"`
	TotalUsers    int64  `json:"total_users"`
	TotalTraffic  int64  `json:"total_traffic"`
	LogType       string `json:"log_type"`
	Operator      string `json:"operator"`
	Message       string `json:"message,omitempty"`
	Protocol      string `json:"protocol"`
	Port          int    `json:"port"`
	Custom        bool   `json:"custom,omitempty"`
	OpenVPNBase64 string `json:"openvpn_base64"`
}

// EffectivePingMs returns the latency measured from this machine when
// available, otherwise the ping VPN Gate reports. It returns 0 (unknown) for a
// server that didn't answer a probe.
func (s Server) EffectivePingMs() int {
	switch {
	case s.LocalPingMs > 0:
		return s.LocalPingMs
	case s.LocalPingMs == PingNoReply:
		return 0
	}
	return s.PingMs
}

// PingMeasured reports whether LocalPingMs holds a probe result, either a
// latency or PingNoReply, rather than nothing.
func (s Server) PingMeasured() bool {
	return s.LocalPingMs > 0 || s.LocalPingMs == PingNoReply
}

// Key returns a stable identifier for a server (used for favorites & active tracking).
func (s Server) Key() string {
	if s.IP != "" {
		return s.IP
	}
	return s.Hostname
}

// ProtocolDisplay formats the server protocol and port cleanly (e.g. "TCP 443").
func (s Server) ProtocolDisplay() string {
	if s.Protocol == "" {
		return "—"
	}
	if s.Port > 0 {
		return fmt.Sprintf("%s %d", s.Protocol, s.Port)
	}
	return s.Protocol
}

// ConnectionState represents the current lifecycle stage of the VPN tunnel.
type ConnectionState int

const (
	StateDisconnected ConnectionState = iota
	StateConnecting
	StateConnected
	StateReconnecting
	StateDisconnecting
	StateError
)

func (s ConnectionState) String() string {
	switch s {
	case StateDisconnected:
		return "Disconnected"
	case StateConnecting:
		return "Connecting"
	case StateConnected:
		return "Connected"
	case StateReconnecting:
		return "Reconnecting"
	case StateDisconnecting:
		return "Disconnecting"
	case StateError:
		return "Error"
	default:
		return "Unknown"
	}
}

// IsActive reports whether a VPN connection is established or in transition.
func (s ConnectionState) IsActive() bool {
	return s == StateConnecting || s == StateConnected || s == StateReconnecting || s == StateDisconnecting
}

// Status holds a snapshot of the VPN connection state and live telemetry.
type Status struct {
	State     ConnectionState
	Server    *Server
	LocalIP   string
	PublicIP  string
	Detail    string
	LastError string
	// Warning describes a protection that was requested but is not active (e.g. DNS).
	Warning string
	// Dropped is set when an established tunnel ended without the user disconnecting.
	Dropped     bool
	ConnectedAt time.Time
	BytesIn     uint64
	BytesOut    uint64
	SpeedIn     uint64
	SpeedOut    uint64
}

// LogEntry represents a single timestamped OpenVPN log line.
type LogEntry struct {
	Time    time.Time
	Level   string
	Message string
}
