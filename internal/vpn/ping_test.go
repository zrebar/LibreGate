package vpn

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// serverReset builds a P_CONTROL_HARD_RESET_SERVER_V2 that acknowledges
// clientSession, the way OpenVPN and SoftEther answer a client's reset.
func serverReset(clientSession []byte) []byte {
	p := []byte{opControlHardResetServerV2 << 3}
	p = append(p, bytes.Repeat([]byte{0xAB}, 8)...) // server session ID
	p = append(p, 1, 0, 0, 0, 0)                    // one ack: packet ID 0
	p = append(p, clientSession...)
	p = append(p, 0, 0, 0, 0) // packet ID
	return p
}

// fakeUDPRelay answers OpenVPN client resets. dropFirst packets are ignored;
// reply builds the answer from the client's packet (nil reply = never answer).
func fakeUDPRelay(t *testing.T, dropFirst int32, reply func(pkt []byte) []byte) Server {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	var seen atomic.Int32
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if seen.Add(1) <= dropFirst || reply == nil {
				continue
			}
			if out := reply(buf[:n]); out != nil {
				_, _ = pc.WriteTo(out, addr)
			}
		}
	}()
	return Server{IP: "127.0.0.1", Protocol: "UDP", Port: pc.LocalAddr().(*net.UDPAddr).Port}
}

// fakeTCPRelay accepts connections and hands each to handle.
func fakeTCPRelay(t *testing.T, handle func(net.Conn)) Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				handle(c)
			}()
		}
	}()
	return Server{IP: "127.0.0.1", Protocol: "TCP", Port: ln.Addr().(*net.TCPAddr).Port}
}

func answerOpenVPNOverTCP(c net.Conn) {
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		return
	}
	pkt := make([]byte, binary.BigEndian.Uint16(hdr[:]))
	if _, err := io.ReadFull(c, pkt); err != nil || len(pkt) < 9 {
		return
	}
	out := serverReset(pkt[1:9])
	framed := binary.BigEndian.AppendUint16(nil, uint16(len(out)))
	_, _ = c.Write(append(framed, out...))
	_, _ = io.Copy(io.Discard, c)
}

func TestHardResetPacketMatchesOpenVPN(t *testing.T) {
	sid := [8]byte{1, 2, 3, 4, 5, 6, 7, 8}
	want := []byte{0x38, 1, 2, 3, 4, 5, 6, 7, 8, 0, 0, 0, 0, 0}
	if got := hardResetPacket(sid); !bytes.Equal(got, want) {
		t.Fatalf("hardResetPacket = % x, want % x", got, want)
	}
}

func TestParseHandshakeReply(t *testing.T) {
	client := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	ack := []byte{opAckV1 << 3}
	ack = append(ack, bytes.Repeat([]byte{9}, 8)...)
	ack = append(ack, 1, 0, 0, 0, 0)
	ack = append(ack, client...)

	tests := []struct {
		name      string
		pkt       []byte
		ok, acked bool
	}{
		{"server reset", serverReset(client), true, true},
		{"bare ack", ack, true, true},
		{"reset without ack", append([]byte{opControlHardResetServerV2 << 3}, make([]byte, 13)...), true, false},
		{"ack acknowledging nothing", append([]byte{opAckV1 << 3}, make([]byte, 13)...), false, false},
		{"client reset echoed back", hardResetPacket([8]byte(client)), false, false},
		{"truncated ack list", serverReset(client)[:15], false, false},
		{"http response", []byte("HTTP/1.1 400 Bad Request\r\n\r\n"), false, false},
		{"empty", nil, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sess, acked, ok := parseHandshakeReply(tc.pkt)
			if ok != tc.ok || acked != tc.acked {
				t.Fatalf("got ok=%v acked=%v, want ok=%v acked=%v", ok, acked, tc.ok, tc.acked)
			}
			if acked && !bytes.Equal(sess[:], client) {
				t.Fatalf("acked session % x, want % x", sess, client)
			}
		})
	}
}

func TestProbeUDPRelay(t *testing.T) {
	answer := func(pkt []byte) []byte {
		if len(pkt) < 9 || pkt[0] != 0x38 {
			return nil
		}
		return serverReset(pkt[1:9])
	}
	t.Run("answers", func(t *testing.T) {
		srv := fakeUDPRelay(t, 0, answer)
		if ms := ProbeServerLatency(context.Background(), srv, time.Second); ms < 1 {
			t.Fatalf("got %d, want a measured latency", ms)
		}
	})
	t.Run("first packet lost", func(t *testing.T) {
		srv := fakeUDPRelay(t, 1, answer)
		start := time.Now()
		ms := ProbeServerLatency(context.Background(), srv, 1500*time.Millisecond)
		if ms < 1 {
			t.Fatalf("got %d, want the resend to be answered", ms)
		}
		// Timed against the resent packet, not the lost one.
		if took := time.Since(start); time.Duration(ms)*time.Millisecond > took/2 {
			t.Fatalf("latency %d ms includes the wait for the resend (probe took %v)", ms, took)
		}
	})
	t.Run("answers someone else's session", func(t *testing.T) {
		srv := fakeUDPRelay(t, 0, func([]byte) []byte { return serverReset([]byte("other-id")) })
		if ms := ProbeServerLatency(context.Background(), srv, 500*time.Millisecond); ms != PingNoReply {
			t.Fatalf("got %d, want PingNoReply", ms)
		}
	})
	t.Run("silent", func(t *testing.T) {
		srv := fakeUDPRelay(t, 0, nil)
		start := time.Now()
		if ms := ProbeServerLatency(context.Background(), srv, 500*time.Millisecond); ms != PingNoReply {
			t.Fatalf("got %d, want PingNoReply", ms)
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Fatalf("probe ignored its timeout: took %v", took)
		}
	})
	t.Run("closed port", func(t *testing.T) {
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		srv := Server{IP: "127.0.0.1", Protocol: "UDP", Port: pc.LocalAddr().(*net.UDPAddr).Port}
		_ = pc.Close()
		start := time.Now()
		if ms := ProbeServerLatency(context.Background(), srv, 2*time.Second); ms != PingNoReply {
			t.Fatalf("got %d, want PingNoReply", ms)
		}
		// The ICMP "port unreachable" ends the probe without waiting it out,
		// except on Windows, where Go turns that error off for UDP sockets
		// (SIO_UDP_CONNRESET) and the probe runs until its timeout.
		if took := time.Since(start); runtime.GOOS != "windows" && took > time.Second {
			t.Fatalf("closed port took %v", took)
		}
	})
	t.Run("tls-auth profile is not probed", func(t *testing.T) {
		srv := fakeUDPRelay(t, 0, nil)
		srv.OpenVPNBase64 = base64.StdEncoding.EncodeToString([]byte("client\n<tls-auth>\nkey\n</tls-auth>\n"))
		if ms := ProbeServerLatency(context.Background(), srv, time.Second); ms != 0 {
			t.Fatalf("got %d, want 0 (can't probe)", ms)
		}
	})
}

func TestProbeTCPRelay(t *testing.T) {
	t.Run("openvpn answers", func(t *testing.T) {
		srv := fakeTCPRelay(t, answerOpenVPNOverTCP)
		if ms := ProbeServerLatency(context.Background(), srv, time.Second); ms < 1 {
			t.Fatalf("got %d, want a measured latency", ms)
		}
	})
	t.Run("port open but not openvpn", func(t *testing.T) {
		srv := fakeTCPRelay(t, func(c net.Conn) {
			_, _ = c.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		})
		if ms := ProbeServerLatency(context.Background(), srv, time.Second); ms != PingNoReply {
			t.Fatalf("got %d, want PingNoReply", ms)
		}
	})
	t.Run("port open but silent", func(t *testing.T) {
		srv := fakeTCPRelay(t, func(c net.Conn) { _, _ = io.Copy(io.Discard, c) })
		if ms := ProbeServerLatency(context.Background(), srv, 300*time.Millisecond); ms != PingNoReply {
			t.Fatalf("got %d, want PingNoReply", ms)
		}
	})
	t.Run("closed port", func(t *testing.T) {
		srv := fakeTCPRelay(t, func(net.Conn) {})
		ln, _ := net.Listen("tcp", "127.0.0.1:0")
		srv.Port = ln.Addr().(*net.TCPAddr).Port
		_ = ln.Close()
		if ms := ProbeServerLatency(context.Background(), srv, time.Second); ms != PingNoReply {
			t.Fatalf("got %d, want PingNoReply", ms)
		}
	})
	t.Run("tls-crypt profile checks the TCP handshake only", func(t *testing.T) {
		srv := fakeTCPRelay(t, func(c net.Conn) { _, _ = io.Copy(io.Discard, c) })
		srv.OpenVPNBase64 = base64.StdEncoding.EncodeToString([]byte("client\ntls-crypt ta.key\n"))
		if ms := ProbeServerLatency(context.Background(), srv, time.Second); ms < 1 {
			t.Fatalf("got %d, want the TCP handshake time", ms)
		}
	})
}

func TestProbeLatenciesStopsReportingAfterCancel(t *testing.T) {
	silent := fakeUDPRelay(t, 0, nil)
	servers := make([]Server, 8)
	for i := range servers {
		servers[i] = silent
		servers[i].Hostname = strconv.Itoa(i)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	var reported atomic.Int32
	start := time.Now()
	ProbeLatencies(ctx, servers, 4, func(string, int) { reported.Add(1) })
	if n := reported.Load(); n != 0 {
		t.Fatalf("%d results reported after cancel", n)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("ProbeLatencies kept running %v after cancel", took)
	}
}
