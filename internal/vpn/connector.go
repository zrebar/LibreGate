package vpn

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxLogEntries         = 500
	defaultCiphers        = "AES-256-GCM:AES-128-GCM:CHACHA20-POLY1305:AES-128-CBC"
	defaultConnectTimeout = 25 * time.Second
	maxFailoverCandidates = 5
)

// ConnectOptions configures how OpenVPN is invoked for a connection.
type ConnectOptions struct {
	VPNCommand        string
	LegacyCiphers     bool
	DNSLeakProtection bool
	// BlockIPv6 routes all IPv6 traffic into the tunnel and rejects it there, so dual-stack
	// machines cannot leak IPv6 around IPv4-only relays.
	BlockIPv6      bool
	ConnectTimeout time.Duration
	ExtraArgs      []string
}

type activeSession struct {
	cancel         context.CancelFunc
	listener       net.Listener
	mgmtConn       net.Conn
	mgmtMu         sync.Mutex
	cmd            *exec.Cmd
	done           chan struct{}
	connectedCh    chan struct{}
	connectedOnce  sync.Once
	userDisconnect atomic.Bool
	authCancelled  atomic.Bool
	timedOut       atomic.Bool
	ovpnPath       string
	authPath       string
}

func (s *activeSession) markConnected() {
	s.connectedOnce.Do(func() {
		if s.connectedCh != nil {
			close(s.connectedCh)
		}
	})
}

// Connector manages OpenVPN connections via the authenticated localhost management interface.
type Connector struct {
	opMu     sync.Mutex // serializes Connect/Disconnect operations
	mu       sync.RWMutex
	status   Status
	session  *activeSession
	failover *failoverRun
	logs     []LogEntry
	onStatus func(Status)
	onLog    func(LogEntry)

	// Test hooks (default to production implementations when nil).
	findOpenVPNFn func(string) (string, error)
	buildCmdFn    func(context.Context, string, []string) (*exec.Cmd, error)
	versionFn     func(string) openVPNVersion
}

// NewConnector creates a ready-to-use Connector in the Disconnected state.
func NewConnector() *Connector {
	return &Connector{
		status: Status{State: StateDisconnected},
	}
}

// SetStatusHandler registers a callback invoked whenever connection status changes.
func (c *Connector) SetStatusHandler(fn func(Status)) {
	c.mu.Lock()
	c.onStatus = fn
	c.mu.Unlock()
}

// SetLogHandler registers a callback invoked whenever a new OpenVPN log entry arrives.
func (c *Connector) SetLogHandler(fn func(LogEntry)) {
	c.mu.Lock()
	c.onLog = fn
	c.mu.Unlock()
}

// Status returns a snapshot of the current connection status.
func (c *Connector) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	st := c.status
	if c.status.Server != nil {
		cp := *c.status.Server
		st.Server = &cp
	}
	return st
}

// Logs returns a copy of buffered OpenVPN log entries.
func (c *Connector) Logs() []LogEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]LogEntry, len(c.logs))
	copy(out, c.logs)
	return out
}

// ClearLogs empties the in-memory log buffer.
func (c *Connector) ClearLogs() {
	c.mu.Lock()
	c.logs = nil
	c.mu.Unlock()
}

// CheckOpenVPN verifies that OpenVPN is available and returns its path and version line.
func CheckOpenVPN(customPath string) (string, string, error) {
	bin, err := FindOpenVPN(customPath)
	if err != nil {
		return "", "", err
	}
	firstLine := detectOpenVPNVersion(bin).firstLine
	if firstLine == "" {
		firstLine = "OpenVPN installed"
	}
	return bin, firstLine, nil
}

// CleanupStaleRuntimeFiles removes leftover temporary .ovpn/.auth files from prior crashed runs.
func CleanupStaleRuntimeFiles() {
	dir, err := runtimeCacheDir()
	if err != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".ovpn") || strings.HasSuffix(name, ".auth") {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// Connect establishes a VPN tunnel to the specified server.
// If another connection is currently active, it disconnects cleanly first.
func (c *Connector) Connect(server Server, opts ConnectOptions) error {
	c.cancelFailover()
	c.opMu.Lock()
	defer c.opMu.Unlock()
	_, err := c.connectLocked(server, opts)
	return err
}

// ErrCancelled is returned by ConnectWithFailover when the user stopped the attempt:
// Disconnect, connecting to another server, or dismissing the administrator prompt.
var ErrCancelled = errors.New("connection attempt cancelled")

// failoverRun identifies one ConnectWithFailover call, so a finished run never clears or
// cancels a newer one.
type failoverRun struct{ cancel context.CancelFunc }

// ConnectWithFailover tries each candidate server in order (up to 5) until one establishes a tunnel.
// It stops when the user cancels authentication, clicks Disconnect, connects elsewhere, or ctx is
// cancelled. User cancellation returns ErrCancelled; cancelling ctx returns ctx.Err().
func (c *Connector) ConnectWithFailover(ctx context.Context, candidates []Server, opts ConnectOptions) error {
	if len(candidates) == 0 {
		return errors.New("no candidate servers provided")
	}
	if len(candidates) > maxFailoverCandidates {
		candidates = candidates[:maxFailoverCandidates]
	}

	c.cancelFailover()
	fCtx, fCancel := context.WithCancel(ctx)
	run := &failoverRun{cancel: fCancel}
	c.mu.Lock()
	c.failover = run
	c.mu.Unlock()
	defer func() {
		fCancel()
		c.mu.Lock()
		if c.failover == run {
			c.failover = nil
		}
		c.mu.Unlock()
	}()
	cancelled := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return ErrCancelled
	}

	var lastErr error
	for i, srv := range candidates {
		if i > 0 {
			c.appendLog("INFO", fmt.Sprintf("Failover (%d/%d): trying %s (%s)...", i+1, len(candidates), srv.Hostname, srv.Country))
		}

		// Check for cancellation while holding opMu: Connect and Disconnect cancel the run
		// before taking opMu, so a cancelled run can never start a session over theirs.
		c.opMu.Lock()
		if fCtx.Err() != nil {
			c.opMu.Unlock()
			return cancelled()
		}
		sess, err := c.connectLocked(srv, opts)
		c.opMu.Unlock()
		if err != nil {
			lastErr = err
			continue
		}

		select {
		case <-sess.connectedCh:
			return nil
		case <-sess.done:
			if sess.userDisconnect.Load() || sess.authCancelled.Load() {
				return cancelled()
			}
			st := c.Status()
			if st.LastError != "" {
				lastErr = errors.New(st.LastError)
			} else {
				lastErr = fmt.Errorf("connection to %s closed before tunnel established", srv.Hostname)
			}
		case <-fCtx.Done():
			c.disconnectSession(sess)
			return cancelled()
		}
	}

	if lastErr == nil {
		lastErr = errors.New("all failover candidates failed")
	}
	return lastErr
}

func (c *Connector) cancelFailover() {
	c.mu.Lock()
	run := c.failover
	c.failover = nil
	c.mu.Unlock()
	if run != nil {
		run.cancel()
	}
}

// disconnectSession stops sess only if it is still the active session, so cleanup from an
// older attempt never tears down a connection the user started since.
func (c *Connector) disconnectSession(sess *activeSession) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	c.mu.RLock()
	current := c.session == sess
	c.mu.RUnlock()
	if current {
		_ = c.disconnectLocked()
	}
}

func (c *Connector) connectLocked(server Server, opts ConnectOptions) (*activeSession, error) {
	// Disconnect any active session cleanly before connecting to a new server.
	if c.Status().State.IsActive() {
		_ = c.disconnectLocked()
	}

	findFn := c.findOpenVPNFn
	if findFn == nil {
		findFn = FindOpenVPN
	}
	bin, err := findFn(opts.VPNCommand)
	if err != nil {
		c.setError(&server, err.Error())
		return nil, err
	}

	rawConfigBytes, err := DecodeConfig(server)
	if err != nil {
		c.setError(&server, err.Error())
		return nil, err
	}

	configBytes, stripped, err := SanitizeOpenVPNConfig(rawConfigBytes)
	if err != nil {
		err = fmt.Errorf("refusing to use this server's OpenVPN profile: %w", err)
		c.appendLog("ERROR", err.Error())
		c.setError(&server, err.Error())
		return nil, err
	}
	if len(stripped) > 0 {
		c.appendLog("WARN", fmt.Sprintf("Removed OpenVPN directives that are not on the allowlist: %s", strings.Join(stripped, ", ")))
	}

	runtimeDir, err := runtimeCacheDir()
	if err != nil {
		c.setError(&server, err.Error())
		return nil, err
	}

	sessionID, err := randomHex(6)
	if err != nil {
		c.setError(&server, err.Error())
		return nil, err
	}

	ovpnPath := filepath.Join(runtimeDir, "session-"+sessionID+".ovpn")
	if err := os.WriteFile(ovpnPath, configBytes, 0o600); err != nil {
		err = fmt.Errorf("failed to write OpenVPN profile: %w", err)
		c.setError(&server, err.Error())
		return nil, err
	}

	password, err := randomHex(16)
	if err != nil {
		_ = os.Remove(ovpnPath)
		c.setError(&server, err.Error())
		return nil, err
	}

	authPath := filepath.Join(runtimeDir, "session-"+sessionID+".auth")
	if err := os.WriteFile(authPath, []byte(password+"\n"), 0o600); err != nil {
		_ = os.Remove(ovpnPath)
		err = fmt.Errorf("failed to write management credentials: %w", err)
		c.setError(&server, err.Error())
		return nil, err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = os.Remove(ovpnPath)
		_ = os.Remove(authPath)
		err = fmt.Errorf("failed to open management listener: %w", err)
		c.setError(&server, err.Error())
		return nil, err
	}
	port := ln.Addr().(*net.TCPAddr).Port

	args := []string{
		"--config", ovpnPath,
		"--management-client",
		"--management-hold",
		"--management", "127.0.0.1", strconv.Itoa(port), authPath,
		"--auth-nocache",
	}
	versionFn := c.versionFn
	if versionFn == nil {
		versionFn = detectOpenVPNVersion
	}
	ver := versionFn(bin)
	securityArgs, dnsWarning := platformSecurityArgs(opts.DNSLeakProtection, ver)
	args = append(args, securityArgs...)

	if opts.BlockIPv6 && ipv6Available() {
		args = append(args, blockIPv6Args...)
	}

	// --data-ciphers exists since OpenVPN 2.5; assume a modern build if the version is unknown.
	if opts.LegacyCiphers && (!ver.known() || ver.atLeast(2, 5)) {
		args = append(args, "--data-ciphers", defaultCiphers)
	}
	for _, extra := range opts.ExtraArgs {
		if trimmed := strings.TrimSpace(extra); trimmed != "" {
			args = append(args, trimmed)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	buildFn := c.buildCmdFn
	if buildFn == nil {
		buildFn = buildElevatedCmd
	}
	cmd, err := buildFn(ctx, bin, args)
	if err != nil {
		cancel()
		_ = ln.Close()
		_ = os.Remove(ovpnPath)
		_ = os.Remove(authPath)
		c.setError(&server, err.Error())
		return nil, err
	}

	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		cancel()
		_ = ln.Close()
		_ = os.Remove(ovpnPath)
		_ = os.Remove(authPath)
		err = fmt.Errorf("failed to start OpenVPN: %w", err)
		c.setError(&server, err.Error())
		return nil, err
	}

	srvCopy := server
	sess := &activeSession{
		cancel:      cancel,
		listener:    ln,
		cmd:         cmd,
		done:        make(chan struct{}),
		connectedCh: make(chan struct{}),
		ovpnPath:    ovpnPath,
		authPath:    authPath,
	}

	c.mu.Lock()
	c.session = sess
	c.status = Status{
		State:   StateConnecting,
		Server:  &srvCopy,
		Detail:  "Awaiting administrator approval...",
		Warning: dnsWarning,
	}
	cb := c.onStatus
	st := c.snapshotLocked()
	c.mu.Unlock()

	c.appendLog("INFO", fmt.Sprintf("Connecting to %s (%s - %s)...", server.Hostname, server.Country, server.IP))
	if dnsWarning != "" {
		c.appendLog("WARN", dnsWarning)
	}
	if cb != nil {
		cb(st)
	}

	timeout := opts.ConnectTimeout
	if timeout <= 0 {
		timeout = defaultConnectTimeout
	}

	go c.runSession(sess, srvCopy, password, timeout, &stderrBuf)
	return sess, nil
}

// Disconnect terminates the active VPN tunnel cleanly via OpenVPN's management interface.
func (c *Connector) Disconnect() error {
	c.cancelFailover()
	c.opMu.Lock()
	defer c.opMu.Unlock()
	return c.disconnectLocked()
}

func (c *Connector) disconnectLocked() error {
	c.mu.Lock()
	sess := c.session
	if sess == nil {
		if c.status.State != StateDisconnected {
			c.status = Status{State: StateDisconnected}
			cb := c.onStatus
			st := c.snapshotLocked()
			c.mu.Unlock()
			if cb != nil {
				cb(st)
			}
			return nil
		}
		c.mu.Unlock()
		return nil
	}

	sess.userDisconnect.Store(true)
	c.status.State = StateDisconnecting
	c.status.Detail = "Disconnecting..."
	cb := c.onStatus
	st := c.snapshotLocked()
	c.mu.Unlock()

	c.appendLog("INFO", "Disconnecting VPN tunnel...")
	if cb != nil {
		cb(st)
	}

	// Send SIGTERM over the management channel so OpenVPN shuts down cleanly without requiring root again.
	sess.mgmtMu.Lock()
	conn := sess.mgmtConn
	if conn != nil {
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.Write([]byte("signal SIGTERM\n"))
	}
	sess.mgmtMu.Unlock()

	// Also close listener if still waiting for OpenVPN to connect (e.g. during auth prompt).
	if sess.listener != nil {
		_ = sess.listener.Close()
	}

	// Wait briefly for clean shutdown; force cancel if OpenVPN doesn't exit promptly.
	select {
	case <-sess.done:
	case <-time.After(4 * time.Second):
		sess.cancel()
		sess.mgmtMu.Lock()
		if sess.mgmtConn != nil {
			_ = sess.mgmtConn.Close()
		}
		sess.mgmtMu.Unlock()
		select {
		case <-sess.done:
		case <-time.After(2 * time.Second):
		}
	}

	return nil
}

func (c *Connector) runSession(sess *activeSession, server Server, password string, connectTimeout time.Duration, stderrBuf *bytes.Buffer) {
	defer close(sess.done)
	defer func() {
		sess.cancel()
		_ = sess.listener.Close()
		_ = os.Remove(sess.authPath)
		_ = os.Remove(sess.ovpnPath)

		c.mu.Lock()
		if c.session == sess {
			c.session = nil
		}
		c.mu.Unlock()
	}()

	cmdDone := make(chan error, 1)
	go func() {
		cmdDone <- sess.cmd.Wait()
	}()

	type acceptRes struct {
		conn net.Conn
		err  error
	}
	accepted := make(chan acceptRes, 1)
	go func() {
		conn, err := sess.listener.Accept()
		accepted <- acceptRes{conn: conn, err: err}
	}()

	var conn net.Conn
	select {
	case res := <-accepted:
		_ = sess.listener.Close()
		if res.err != nil {
			if sess.userDisconnect.Load() {
				c.setDisconnected("")
				return
			}
			c.setError(&server, fmt.Sprintf("management connection failed: %v", res.err))
			return
		}
		conn = res.conn
	case waitErr := <-cmdDone:
		_ = sess.listener.Close()
		if sess.userDisconnect.Load() {
			c.setDisconnected("")
			return
		}
		stderrStr := strings.TrimSpace(stderrBuf.String())
		if isAuthCancelled(waitErr, stderrStr) {
			sess.authCancelled.Store(true)
			c.appendLog("WARN", "Administrator authentication was cancelled.")
			c.setDisconnected("Authentication cancelled")
			return
		}
		msg := "OpenVPN exited before establishing management link"
		if stderrStr != "" {
			msg = fmt.Sprintf("OpenVPN failed: %s", firstMeaningfulLine(stderrStr))
		} else if waitErr != nil {
			msg = fmt.Sprintf("OpenVPN failed: %v", waitErr)
		}
		c.appendLog("ERROR", msg)
		c.setError(&server, msg)
		return
	}

	sess.mgmtMu.Lock()
	sess.mgmtConn = conn
	sess.mgmtMu.Unlock()
	defer conn.Close()

	// Remove password file once OpenVPN connects.
	_ = os.Remove(sess.authPath)

	reader := bufio.NewReader(conn)
	if err := authenticateMgmt(conn, reader, password); err != nil {
		c.appendLog("ERROR", err.Error())
		c.setError(&server, err.Error())
		return
	}

	// Enable real-time state, bytecount, and log streaming, then release hold.
	initCmds := "state on\nbytecount 1\nlog on\nhold release\n"
	if _, err := conn.Write([]byte(initCmds)); err != nil {
		c.setError(&server, fmt.Sprintf("failed to initialize OpenVPN session: %v", err))
		return
	}

	c.updateStatus(func(st *Status) {
		st.Detail = "Establishing tunnel..."
	})

	// Start connection timeout watchdog after authentication succeeds.
	stopTimeout := make(chan struct{})
	defer close(stopTimeout)
	if connectTimeout > 0 {
		go func() {
			timer := time.NewTimer(connectTimeout)
			defer timer.Stop()
			select {
			case <-sess.connectedCh:
				return
			case <-stopTimeout:
				return
			case <-timer.C:
				if sess.userDisconnect.Load() {
					return
				}
				sess.timedOut.Store(true)
				c.appendLog("ERROR", fmt.Sprintf("Connection timed out after %ds", int(connectTimeout.Seconds())))
				sess.mgmtMu.Lock()
				if sess.mgmtConn != nil {
					_ = sess.mgmtConn.SetWriteDeadline(time.Now().Add(time.Second))
					_, _ = sess.mgmtConn.Write([]byte("signal SIGTERM\n"))
				}
				sess.mgmtMu.Unlock()
				// Fallback close if OpenVPN ignores SIGTERM.
				select {
				case <-stopTimeout:
				case <-time.After(2 * time.Second):
					sess.cancel()
					sess.mgmtMu.Lock()
					if sess.mgmtConn != nil {
						_ = sess.mgmtConn.Close()
					}
					sess.mgmtMu.Unlock()
				}
			}
		}()
	}

	var lastBytesIn, lastBytesOut uint64
	var lastByteTime time.Time
	var exitError string

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			break
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		switch {
		case strings.HasPrefix(line, ">STATE:"):
			c.handleStateLine(sess, server, line[len(">STATE:"):], &exitError)
		case strings.HasPrefix(line, ">BYTECOUNT:"):
			c.handleByteCountLine(line[len(">BYTECOUNT:"):], &lastBytesIn, &lastBytesOut, &lastByteTime)
		case strings.HasPrefix(line, ">LOG:"):
			c.handleLogLine(line[len(">LOG:"):], &exitError)
		}
	}

	// Wait briefly for OS process to finish cleanup.
	select {
	case <-cmdDone:
	case <-time.After(2 * time.Second):
	}

	if sess.userDisconnect.Load() {
		c.appendLog("INFO", "VPN disconnected cleanly.")
		c.setDisconnected("")
		return
	}

	if isClosed(sess.connectedCh) {
		// The tunnel was up and ended without the user asking: traffic is unprotected now.
		msg := "Connection lost"
		if exitError != "" {
			msg = exitError
		}
		c.appendLog("WARN", "VPN connection lost: "+msg)
		c.setDropped(&server, msg)
		return
	}

	if sess.timedOut.Load() {
		c.setError(&server, fmt.Sprintf("Connection timed out after %ds (server unreachable or overloaded)", int(connectTimeout.Seconds())))
		return
	}

	if exitError != "" {
		c.setError(&server, exitError)
		return
	}
	c.appendLog("INFO", "VPN connection closed.")
	c.setDisconnected("")
}

func isClosed(ch chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// blockIPv6Args is OpenVPN's documented recipe for blocking IPv6 on IPv4-only tunnels: give
// the tunnel a private IPv6 address, route all IPv6 into it, and answer every IPv6 packet
// there with "no route to host" instead of letting it bypass the VPN.
var blockIPv6Args = []string{
	"--ifconfig-ipv6", "fd15:53b6:dead::2/64", "fd15:53b6:dead::1",
	"--redirect-gateway", "def1", "ipv6",
	"--block-ipv6",
}

func authenticateMgmt(conn net.Conn, r *bufio.Reader, password string) error {
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = conn.SetDeadline(time.Time{}) }()

	// OpenVPN writes "ENTER PASSWORD:" without a trailing newline.
	promptBuf := make([]byte, 0, 64)
	tmp := make([]byte, 1)
	for len(promptBuf) < 64 {
		n, err := r.Read(tmp)
		if err != nil {
			return fmt.Errorf("failed reading management password prompt: %w", err)
		}
		if n > 0 {
			promptBuf = append(promptBuf, tmp[0])
			if bytes.HasSuffix(promptBuf, []byte("PASSWORD:")) {
				break
			}
		}
	}

	if _, err := conn.Write([]byte(password + "\n")); err != nil {
		return fmt.Errorf("failed sending management password: %w", err)
	}

	resp, err := r.ReadString('\n')
	if err != nil {
		return fmt.Errorf("failed reading management auth response: %w", err)
	}
	if !strings.Contains(resp, "SUCCESS") {
		return fmt.Errorf("management authentication failed: %s", strings.TrimSpace(resp))
	}
	return nil
}

func (c *Connector) handleStateLine(sess *activeSession, server Server, payload string, exitError *string) {
	// Format: unix_ts,state_name,description,local_ip,remote_ip,remote_port,...
	parts := strings.Split(payload, ",")
	if len(parts) < 2 {
		return
	}
	stateName := strings.TrimSpace(parts[1])
	desc := ""
	localIP := ""
	if len(parts) >= 3 {
		desc = strings.TrimSpace(parts[2])
	}
	if len(parts) >= 4 {
		localIP = strings.TrimSpace(parts[3])
	}

	switch stateName {
	case "CONNECTING", "RESOLVE", "TCP_CONNECT":
		c.updateStatus(func(st *Status) {
			st.State = StateConnecting
			st.Detail = fmt.Sprintf("Connecting to %s...", server.IP)
		})
	case "WAIT":
		c.updateStatus(func(st *Status) {
			st.State = StateConnecting
			st.Detail = "Waiting for server response..."
		})
	case "AUTH":
		c.updateStatus(func(st *Status) {
			st.State = StateConnecting
			st.Detail = "Authenticating TLS handshake..."
		})
	case "GET_CONFIG":
		c.updateStatus(func(st *Status) {
			st.State = StateConnecting
			st.Detail = "Receiving tunnel configuration..."
		})
	case "ASSIGN_IP":
		c.updateStatus(func(st *Status) {
			st.State = StateConnecting
			st.LocalIP = localIP
			st.Detail = "Assigning virtual IP..."
		})
	case "ADD_ROUTES":
		c.updateStatus(func(st *Status) {
			st.State = StateConnecting
			if localIP != "" {
				st.LocalIP = localIP
			}
			st.Detail = "Configuring network routes..."
		})
	case "CONNECTED":
		wasConnected := c.Status().State == StateConnected
		sess.markConnected()
		c.updateStatus(func(st *Status) {
			st.State = StateConnected
			if localIP != "" {
				st.LocalIP = localIP
			}
			if st.ConnectedAt.IsZero() {
				st.ConnectedAt = time.Now()
			}
			st.Detail = "Tunnel active"
			st.LastError = ""
		})
		if !wasConnected {
			c.appendLog("INFO", fmt.Sprintf("Connected! Tunnel IP: %s", localIP))
			go c.resolvePublicIPAsync(sess)
		}
	case "RECONNECTING":
		c.updateStatus(func(st *Status) {
			st.State = StateReconnecting
			st.Detail = "Reconnecting..."
		})
	case "EXITING":
		if !sess.userDisconnect.Load() && desc != "" && desc != "SIGTERM" && desc != "exit-with-notification" {
			*exitError = fmt.Sprintf("Connection closed (%s)", desc)
		}
	}
}

func (c *Connector) handleByteCountLine(payload string, lastIn, lastOut *uint64, lastTime *time.Time) {
	parts := strings.Split(payload, ",")
	if len(parts) < 2 {
		return
	}
	inBytes, err1 := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 64)
	outBytes, err2 := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64)
	if err1 != nil || err2 != nil {
		return
	}

	now := time.Now()
	var speedIn, speedOut uint64
	if !lastTime.IsZero() {
		dt := now.Sub(*lastTime).Seconds()
		if dt > 0.2 {
			if inBytes >= *lastIn {
				speedIn = uint64(float64(inBytes-*lastIn) / dt)
			}
			if outBytes >= *lastOut {
				speedOut = uint64(float64(outBytes-*lastOut) / dt)
			}
		}
	}
	*lastIn = inBytes
	*lastOut = outBytes
	*lastTime = now

	c.updateStatus(func(st *Status) {
		st.BytesIn = inBytes
		st.BytesOut = outBytes
		st.SpeedIn = speedIn
		st.SpeedOut = speedOut
	})
}

func (c *Connector) handleLogLine(payload string, exitError *string) {
	// Format: unix_ts,flags,message
	parts := strings.SplitN(payload, ",", 3)
	if len(parts) < 3 {
		return
	}
	flags := strings.TrimSpace(parts[1])
	msg := strings.TrimSpace(parts[2])
	if msg == "" || strings.HasPrefix(msg, "MANAGEMENT: >STATE:") {
		return
	}

	level := "INFO"
	switch {
	case strings.Contains(flags, "F") || strings.Contains(flags, "N"):
		level = "ERROR"
	case strings.Contains(flags, "W"):
		level = "WARN"
	case strings.Contains(flags, "D"):
		level = "DEBUG"
	}

	if strings.Contains(msg, "AUTH_FAILED") {
		*exitError = "Server rejected authentication (server may be full or offline)"
	} else if strings.Contains(msg, "TLS handshake failed") {
		*exitError = "TLS handshake failed (server unreachable or blocked)"
	}

	c.appendLog(level, msg)
}

func (c *Connector) resolvePublicIPAsync(sess *activeSession) {
	// Wait briefly for OS routes and DNS to settle after tunnel comes up.
	select {
	case <-time.After(1500 * time.Millisecond):
	case <-sess.done:
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	pubIP := FetchPublicIP(ctx)
	if pubIP == "" {
		return
	}

	c.mu.Lock()
	if c.session != sess || c.status.State != StateConnected {
		c.mu.Unlock()
		return
	}
	c.status.PublicIP = pubIP
	cb := c.onStatus
	st := c.snapshotLocked()
	c.mu.Unlock()

	if cb != nil {
		cb(st)
	}
}

func (c *Connector) updateStatus(fn func(*Status)) {
	c.mu.Lock()
	fn(&c.status)
	cb := c.onStatus
	st := c.snapshotLocked()
	c.mu.Unlock()
	if cb != nil {
		cb(st)
	}
}

func (c *Connector) setDisconnected(detail string) {
	c.mu.Lock()
	c.status = Status{
		State:  StateDisconnected,
		Detail: detail,
	}
	cb := c.onStatus
	st := c.snapshotLocked()
	c.mu.Unlock()
	if cb != nil {
		cb(st)
	}
}

// setDropped records that an established tunnel ended unexpectedly.
func (c *Connector) setDropped(server *Server, msg string) { c.setErrorState(server, msg, true) }

func (c *Connector) setError(server *Server, msg string) { c.setErrorState(server, msg, false) }

func (c *Connector) setErrorState(server *Server, msg string, dropped bool) {
	c.mu.Lock()
	var srvCopy *Server
	if server != nil {
		cp := *server
		srvCopy = &cp
	}
	c.status = Status{
		State:     StateError,
		Server:    srvCopy,
		LastError: msg,
		Detail:    msg,
		Dropped:   dropped,
	}
	cb := c.onStatus
	st := c.snapshotLocked()
	c.mu.Unlock()
	if cb != nil {
		cb(st)
	}
}

func (c *Connector) snapshotLocked() Status {
	st := c.status
	if c.status.Server != nil {
		cp := *c.status.Server
		st.Server = &cp
	}
	return st
}

func (c *Connector) appendLog(level, msg string) {
	entry := LogEntry{
		Time:    time.Now(),
		Level:   level,
		Message: msg,
	}
	c.mu.Lock()
	c.logs = append(c.logs, entry)
	if len(c.logs) > maxLogEntries {
		c.logs = c.logs[len(c.logs)-maxLogEntries:]
	}
	cb := c.onLog
	c.mu.Unlock()
	if cb != nil {
		cb(entry)
	}
}

func runtimeCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "libregate", "runtime")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func firstMeaningfulLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}
	return errors.New("unknown error").Error()
}
