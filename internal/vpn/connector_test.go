package vpn

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConnectorStateAndByteCountParsing(t *testing.T) {
	c := NewConnector()
	sess := &activeSession{done: make(chan struct{}), connectedCh: make(chan struct{})}
	srv := Server{Hostname: "vpn-jp", Country: "Japan", IP: "219.100.37.84"}

	c.status.Server = &srv
	var exitErr string

	c.handleStateLine(sess, srv, "1700000000,AUTH,,,,,,", &exitErr)
	if st := c.Status(); st.State != StateConnecting {
		t.Fatalf("expected StateConnecting after AUTH, got %v", st.State)
	}

	c.handleStateLine(sess, srv, "1700000001,CONNECTED,SUCCESS,10.211.1.5,219.100.37.84,443,,", &exitErr)
	st := c.Status()
	if st.State != StateConnected || st.LocalIP != "10.211.1.5" {
		t.Fatalf("expected StateConnected with LocalIP 10.211.1.5, got %+v", st)
	}

	var lastIn, lastOut uint64
	var lastTime time.Time
	c.handleByteCountLine("1024,512", &lastIn, &lastOut, &lastTime)
	lastTime = time.Now().Add(-1 * time.Second)
	c.handleByteCountLine("5120,1536", &lastIn, &lastOut, &lastTime)

	st = c.Status()
	if st.BytesIn != 5120 || st.BytesOut != 1536 || st.SpeedIn == 0 {
		t.Fatalf("unexpected bytecount telemetry: %+v", st)
	}

	c.handleLogLine("1700000002,F,AUTH: Received control message: AUTH_FAILED", &exitErr)
	if exitErr == "" {
		t.Fatal("expected exitErr to capture AUTH_FAILED")
	}
	if len(c.Logs()) == 0 {
		t.Fatal("expected log entry to be recorded")
	}
}

func TestCustomProfileImportAndPersistence(t *testing.T) {
	raw := "client\ndev tun\nproto udp\nremote 198.51.100.10 1194\n"
	srv, _, err := ImportConfigBytes("my-office.ovpn", []byte(raw))
	if err != nil {
		t.Fatalf("ImportConfigBytes failed: %v", err)
	}
	if !srv.Custom || srv.IP != "198.51.100.10" || srv.Protocol != "UDP" || srv.Port != 1194 || srv.Hostname != "my-office" {
		t.Fatalf("unexpected imported server: %+v", srv)
	}

	store := NewStoreWithPath(nil, filepath.Join(t.TempDir(), "servers.json"))
	if err := store.SaveCustomServer(srv); err != nil {
		t.Fatalf("SaveCustomServer failed: %v", err)
	}
	loaded, err := store.LoadCustomServers()
	if err != nil || len(loaded) != 1 || loaded[0].IP != "198.51.100.10" {
		t.Fatalf("LoadCustomServers mismatch: %+v, err=%v", loaded, err)
	}
	if err := store.DeleteCustomServer(srv.Key()); err != nil {
		t.Fatalf("DeleteCustomServer failed: %v", err)
	}
	loaded, _ = store.LoadCustomServers()
	if len(loaded) != 0 {
		t.Fatalf("expected 0 custom servers after delete, got %d", len(loaded))
	}
}

// TestConnectorMockManagementLifecycle exercises the full Connect -> Auth -> Connected -> ByteCount -> Disconnect flow
// using a helper subprocess acting as a fake OpenVPN --management-client.
func TestConnectorMockManagementLifecycle(t *testing.T) {
	c := NewConnector()
	c.findOpenVPNFn = func(string) (string, error) { return os.Args[0], nil }
	c.versionFn = func(string) openVPNVersion { return openVPNVersion{major: 2, minor: 6} }
	c.buildCmdFn = func(ctx context.Context, bin string, args []string) (*exec.Cmd, error) {
		var host, port, authPath string
		for i := 0; i < len(args); i++ {
			if args[i] == "--management" && i+3 < len(args) {
				host = args[i+1]
				port = args[i+2]
				authPath = args[i+3]
				break
			}
		}
		cmd := exec.CommandContext(ctx, bin, "-test.run=TestHelperMockOpenVPN", "--", host, port, authPath)
		cmd.Env = append(os.Environ(), "GO_WANT_MOCK_OPENVPN=1")
		return cmd, nil
	}

	connectedCh := make(chan Status, 4)
	c.SetStatusHandler(func(st Status) {
		if st.State == StateConnected {
			select {
			case connectedCh <- st:
			default:
			}
		}
	})

	ovpn := base64.StdEncoding.EncodeToString([]byte("client\ndev tun\nproto tcp\nremote 203.0.113.5 443\n"))
	srv := Server{IP: "203.0.113.5", Hostname: "mock-vpn", Country: "Japan", CountryCode: "JP", OpenVPNBase64: ovpn}

	if err := c.Connect(srv, ConnectOptions{ConnectTimeout: 5 * time.Second}); err != nil {
		t.Fatalf("Connect failed: %v", err)
	}

	select {
	case st := <-connectedCh:
		if st.LocalIP != "10.8.0.2" {
			t.Fatalf("expected LocalIP 10.8.0.2, got %q", st.LocalIP)
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for StateConnected; current status=%+v", c.Status())
	}

	if err := c.Disconnect(); err != nil {
		t.Fatalf("Disconnect failed: %v", err)
	}
	if st := c.Status(); st.State != StateDisconnected {
		t.Fatalf("expected StateDisconnected after Disconnect, got %v", st.State)
	}
}

func TestHelperMockOpenVPN(t *testing.T) {
	if os.Getenv("GO_WANT_MOCK_OPENVPN") != "1" {
		return
	}
	// Args after "--" are: host, port, authPath
	var host, port, authPath string
	for i, a := range os.Args {
		if a == "--" && i+3 < len(os.Args) {
			host = os.Args[i+1]
			port = os.Args[i+2]
			authPath = os.Args[i+3]
			break
		}
	}
	pwBytes, err := os.ReadFile(authPath)
	if err != nil {
		os.Exit(1)
	}
	expectedPW := strings.TrimSpace(string(pwBytes))

	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 3*time.Second)
	if err != nil {
		os.Exit(2)
	}
	defer conn.Close()

	_, _ = fmt.Fprint(conn, "ENTER PASSWORD:")
	r := bufio.NewReader(conn)
	gotPW, err := r.ReadString('\n')
	if err != nil || strings.TrimSpace(gotPW) != expectedPW {
		_, _ = fmt.Fprintln(conn, "ERROR: bad password")
		os.Exit(3)
	}
	_, _ = fmt.Fprintln(conn, "SUCCESS: password is correct")

	for {
		line, err := r.ReadString('\n')
		if err != nil {
			os.Exit(0)
		}
		line = strings.TrimSpace(line)
		switch line {
		case "hold release":
			if prefix := os.Getenv("GO_MOCK_SLOW_PREFIX"); prefix != "" {
				// Servers whose profile mentions prefix never answer, like a dead relay.
				if profile, _ := os.ReadFile(strings.TrimSuffix(authPath, ".auth") + ".ovpn"); strings.Contains(string(profile), prefix) {
					_, _ = fmt.Fprintln(conn, ">STATE:1700000001,WAIT,,,,,,")
					continue
				}
			}
			_, _ = fmt.Fprintln(conn, ">STATE:1700000001,CONNECTED,SUCCESS,10.8.0.2,203.0.113.5,443,,")
			_, _ = fmt.Fprintln(conn, ">BYTECOUNT:2048,1024")
			if os.Getenv("GO_MOCK_DROP") == "1" {
				// Simulate the relay going away: OpenVPN exits without being asked to.
				time.Sleep(100 * time.Millisecond)
				_, _ = fmt.Fprintln(conn, ">STATE:1700000003,EXITING,ping-restart,,,,,")
				os.Exit(0)
			}
		case "signal SIGTERM":
			_, _ = fmt.Fprintln(conn, ">STATE:1700000002,EXITING,SIGTERM,,,,,")
			os.Exit(0)
		}
	}
}

// newMockConnector returns a Connector whose OpenVPN is the helper process above. extraEnv is
// passed to the helper, and the OpenVPN arguments of the last launch are stored in *lastArgs.
func newMockConnector(t *testing.T, lastArgs *[]string, extraEnv ...string) *Connector {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	c := NewConnector()
	c.findOpenVPNFn = func(string) (string, error) { return os.Args[0], nil }
	c.versionFn = func(string) openVPNVersion { return openVPNVersion{major: 2, minor: 7, dnsUpdown: true} }
	c.buildCmdFn = func(ctx context.Context, bin string, args []string) (*exec.Cmd, error) {
		if lastArgs != nil {
			*lastArgs = args
		}
		var host, port, authPath string
		for i := 0; i+3 < len(args); i++ {
			if args[i] == "--management" {
				host, port, authPath = args[i+1], args[i+2], args[i+3]
			}
		}
		cmd := exec.CommandContext(ctx, bin, "-test.run=TestHelperMockOpenVPN", "--", host, port, authPath)
		cmd.Env = append(append(os.Environ(), "GO_WANT_MOCK_OPENVPN=1"), extraEnv...)
		return cmd, nil
	}
	return c
}

func mockServer() Server { return mockServerAt("203.0.113.5") }

func mockServerAt(ip string) Server {
	ovpn := base64.StdEncoding.EncodeToString([]byte("client\ndev tun\nproto tcp\nremote " + ip + " 443\n"))
	return Server{IP: ip, Hostname: "mock-" + ip, Country: "Japan", CountryCode: "JP", OpenVPNBase64: ovpn}
}

func waitForStatus(t *testing.T, c *Connector, what string, ok func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st := c.Status(); ok(st) {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; status=%+v", what, c.Status())
	return Status{}
}

func TestConnectorReportsDroppedTunnel(t *testing.T) {
	c := newMockConnector(t, nil, "GO_MOCK_DROP=1")
	if err := c.Connect(mockServer(), ConnectOptions{ConnectTimeout: 5 * time.Second}); err != nil {
		t.Fatal(err)
	}
	st := waitForStatus(t, c, "dropped state", func(s Status) bool { return s.State == StateError })
	if !st.Dropped {
		t.Fatalf("an established tunnel that ended on its own must be marked Dropped: %+v", st)
	}

	// A user disconnect must not look like a drop.
	c2 := newMockConnector(t, nil)
	if err := c2.Connect(mockServer(), ConnectOptions{ConnectTimeout: 5 * time.Second}); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, c2, "connected", func(s Status) bool { return s.State == StateConnected })
	_ = c2.Disconnect()
	if st := c2.Status(); st.Dropped || st.State != StateDisconnected {
		t.Fatalf("user disconnect reported as %+v", st)
	}
}

func TestConnectorPassesSecurityArgs(t *testing.T) {
	var args []string
	c := newMockConnector(t, &args)
	if err := c.Connect(mockServer(), ConnectOptions{ConnectTimeout: 5 * time.Second, DNSLeakProtection: true, BlockIPv6: true}); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, c, "connected", func(s Status) bool { return s.State == StateConnected })
	_ = c.Disconnect()

	joined := strings.Join(args, " ")
	if strings.Contains(joined, "--script-security 0") {
		t.Fatalf("--script-security 0 blocks OpenVPN's own helpers: %s", joined)
	}
	if ipv6Available() != strings.Contains(joined, "--block-ipv6") {
		t.Fatalf("IPv6 blocking args (ipv6Available=%v): %s", ipv6Available(), joined)
	}
}

func waitingOn(ip string) func(Status) bool {
	return func(s Status) bool {
		return s.State == StateConnecting && s.Server != nil && s.Server.IP == ip && s.Detail == "Waiting for server response..."
	}
}

// Clicking a server while Quick Connect is still trying another one must keep the new
// connection; the cancelled attempt used to tear it down.
func TestConnectDuringFailoverKeepsNewConnection(t *testing.T) {
	c := newMockConnector(t, nil, "GO_MOCK_SLOW_PREFIX=198.51.100.")
	opts := ConnectOptions{ConnectTimeout: 20 * time.Second}
	errc := make(chan error, 1)
	go func() {
		errc <- c.ConnectWithFailover(context.Background(), []Server{mockServerAt("198.51.100.1"), mockServerAt("198.51.100.2")}, opts)
	}()
	waitForStatus(t, c, "Quick Connect waiting on its first server", waitingOn("198.51.100.1"))

	if err := c.Connect(mockServerAt("203.0.113.7"), opts); err != nil {
		t.Fatal(err)
	}
	if err := <-errc; !errors.Is(err, ErrCancelled) {
		t.Fatalf("superseded Quick Connect returned %v, want ErrCancelled", err)
	}
	waitForStatus(t, c, "the user's connection", func(s Status) bool {
		return s.State == StateConnected && s.Server != nil && s.Server.IP == "203.0.113.7"
	})
	time.Sleep(300 * time.Millisecond) // give any stray cleanup time to run
	if st := c.Status(); st.State != StateConnected || st.Server == nil || st.Server.IP != "203.0.113.7" {
		t.Fatalf("the user's connection was torn down: %+v", st)
	}
	_ = c.Disconnect()
}

func TestCancelQuickConnectReturnsErrCancelled(t *testing.T) {
	c := newMockConnector(t, nil, "GO_MOCK_SLOW_PREFIX=198.51.100.")
	errc := make(chan error, 1)
	go func() {
		errc <- c.ConnectWithFailover(context.Background(), []Server{mockServerAt("198.51.100.1"), mockServerAt("198.51.100.2")}, ConnectOptions{ConnectTimeout: 20 * time.Second})
	}()
	waitForStatus(t, c, "Quick Connect waiting", waitingOn("198.51.100.1"))
	_ = c.Disconnect()
	if err := <-errc; !errors.Is(err, ErrCancelled) {
		t.Fatalf("Cancel returned %v, want ErrCancelled (the GUI ignores it instead of showing an error)", err)
	}
	if st := c.Status(); st.State != StateDisconnected {
		t.Fatalf("after Cancel the failover moved on to another server: %+v", st)
	}

	// Cancelling the caller's context reports the context error instead.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		errc <- c.ConnectWithFailover(ctx, []Server{mockServerAt("198.51.100.1")}, ConnectOptions{ConnectTimeout: 20 * time.Second})
	}()
	waitForStatus(t, c, "Quick Connect waiting", waitingOn("198.51.100.1"))
	cancel()
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Fatalf("context cancel returned %v, want context.Canceled", err)
	}
}
