package vpn

import (
	"bufio"
	"context"
	"encoding/base64"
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

func TestSanitizeOpenVPNConfig(t *testing.T) {
	raw := `client
dev tun
proto tcp
remote 1.2.3.4 443
script-security 2
up /bin/sh -c "id"
down /tmp/evil.sh
plugin /tmp/evil.so
management 0.0.0.0 7505
<ca>
-----BEGIN CERTIFICATE-----
script-security 2
-----END CERTIFICATE-----
</ca>
`
	sanitized, stripped := SanitizeOpenVPNConfig([]byte(raw))
	out := string(sanitized)

	if len(stripped) != 5 {
		t.Fatalf("expected 5 stripped directives, got %d: %v", len(stripped), stripped)
	}
	if strings.Contains(out, "up /bin/sh") || strings.Contains(out, "plugin /tmp") || strings.Contains(out, "management 0.0.0.0") {
		t.Fatalf("dangerous directive remained in sanitized config:\n%s", out)
	}
	if !strings.Contains(out, "remote 1.2.3.4 443") {
		t.Fatalf("expected safe directives to be preserved:\n%s", out)
	}
	if !strings.Contains(out, "<ca>\n-----BEGIN CERTIFICATE-----\nscript-security 2\n-----END CERTIFICATE-----\n</ca>") {
		t.Fatalf("expected inline certificate block to be preserved verbatim:\n%s", out)
	}
}

func TestProbeServerLatency(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to open listener: %v", err)
	}
	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	srv := Server{IP: "127.0.0.1", Port: port, Protocol: "TCP"}
	ms := ProbeServerLatency(context.Background(), srv, time.Second)
	if ms < 1 {
		t.Fatalf("expected positive latency ms, got %d", ms)
	}
}

func TestCustomProfileImportAndPersistence(t *testing.T) {
	raw := "client\ndev tun\nproto udp\nremote 198.51.100.10 1194\n"
	srv, err := ImportConfigBytes("my-office.ovpn", []byte(raw))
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
	c.checkCipherFn = func(string) bool { return false }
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
			_, _ = fmt.Fprintln(conn, ">STATE:1700000001,CONNECTED,SUCCESS,10.8.0.2,203.0.113.5,443,,")
			_, _ = fmt.Fprintln(conn, ">BYTECOUNT:2048,1024")
		case "signal SIGTERM":
			_, _ = fmt.Fprintln(conn, ">STATE:1700000002,EXITING,SIGTERM,,,,,")
			os.Exit(0)
		}
	}
}
