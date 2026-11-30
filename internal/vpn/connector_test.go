package vpn

import (
	"testing"
	"time"
)

func TestConnectorStateAndByteCountParsing(t *testing.T) {
	c := NewConnector()
	sess := &activeSession{done: make(chan struct{})}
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
