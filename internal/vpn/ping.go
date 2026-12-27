package vpn

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PingNoReply is stored in Server.LocalPingMs when a probe got no answer
// from the relay's OpenVPN service.
const PingNoReply = -1

// probeTimeout bounds each probe. SoftEther relays answer over TCP about two
// round trips after the connection opens, so 3 s still covers relays that are
// 700 ms away.
const probeTimeout = 3 * time.Second

// OpenVPN packet opcodes, stored in the top five bits of a packet's first byte.
const (
	opAckV1                    = 5
	opControlHardResetClientV2 = 7
	opControlHardResetServerV2 = 8
)

// ProbeServerLatency measures the latency from this machine to a server's
// OpenVPN service over the server's own protocol and port. It sends the first
// packet of a real OpenVPN handshake and only counts the server as reachable
// if it answers that packet, so an open port with something else behind it,
// or a dead relay, reads as no reply.
//
// It returns the round-trip time in milliseconds, PingNoReply if the server
// did not answer, or 0 if the server can't be probed this way: a UDP profile
// protected with tls-auth or tls-crypt silently drops unauthenticated packets.
func ProbeServerLatency(ctx context.Context, srv Server, timeout time.Duration) int {
	if srv.IP == "" || ctx.Err() != nil {
		return 0
	}
	if timeout <= 0 {
		timeout = probeTimeout
	}
	port := srv.Port
	if port <= 0 {
		port = 443
	}
	addr := net.JoinHostPort(srv.IP, strconv.Itoa(port))
	wrapped := profileWrapsControlChannel(srv.OpenVPNBase64)

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var rtt time.Duration
	var err error
	if strings.EqualFold(srv.Protocol, "UDP") {
		if wrapped {
			return 0
		}
		rtt, err = probeUDP(ctx, addr)
	} else {
		rtt, err = probeTCP(ctx, addr, !wrapped)
	}
	if err != nil {
		return PingNoReply
	}
	ms := int(rtt.Milliseconds())
	if ms < 1 {
		ms = 1
	}
	return ms
}

var errNoReply = errors.New("no OpenVPN reply")

// probeUDP sends an OpenVPN hard-reset packet and times the server's answer.
// It resends twice so that one lost packet doesn't mark a relay as dead; each
// attempt uses its own session ID, so a late answer is timed against the
// packet it actually answers.
func probeUDP(ctx context.Context, addr string) (time.Duration, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp", addr)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	deadline, _ := ctx.Deadline()
	const attempts = 3
	interval := time.Until(deadline) / attempts

	sent := make(map[[8]byte]time.Time, attempts)
	var firstSent time.Time
	send := func() error {
		sid, err := newSessionID()
		if err != nil {
			return err
		}
		now := time.Now()
		if firstSent.IsZero() {
			firstSent = now
		}
		sent[sid] = now
		_, err = conn.Write(hardResetPacket(sid))
		return err
	}

	if err := send(); err != nil {
		return 0, err
	}
	nextSend := time.Now().Add(interval)
	buf := make([]byte, 2048)
	for {
		readUntil := deadline
		if len(sent) < attempts && nextSend.Before(readUntil) {
			readUntil = nextSend
		}
		_ = conn.SetReadDeadline(readUntil)
		n, err := conn.Read(buf)
		if err != nil {
			if ctx.Err() != nil {
				return 0, errNoReply
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() && len(sent) < attempts {
				if err := send(); err != nil {
					return 0, err
				}
				nextSend = time.Now().Add(interval)
				continue
			}
			// Typically "connection refused" from an ICMP port-unreachable.
			// Go disables that error on Windows, so a closed port times out there.
			return 0, err
		}
		received := time.Now()
		ackedSession, acked, ok := parseHandshakeReply(buf[:n])
		if !ok {
			continue
		}
		if !acked {
			// The reply doesn't say which packet it answers: time it from the
			// first one sent, which can only overstate the latency.
			return received.Sub(firstSent), nil
		}
		if at, ours := sent[ackedSession]; ours {
			return received.Sub(at), nil
		}
	}
}

// probeTCP times the TCP handshake, which is one round trip, then checks that
// an OpenVPN server answers a hard-reset packet on that connection. When the
// profile wraps the control channel (tls-auth, tls-crypt) the server can't
// answer an unauthenticated packet, so only the TCP handshake is checked.
func probeTCP(ctx context.Context, addr string, checkOpenVPN bool) (time.Duration, error) {
	var d net.Dialer
	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return 0, err
	}
	rtt := time.Since(start)
	defer conn.Close()
	if !checkOpenVPN {
		return rtt, nil
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	sid, err := newSessionID()
	if err != nil {
		return 0, err
	}
	pkt := hardResetPacket(sid)
	framed := make([]byte, 2+len(pkt))
	binary.BigEndian.PutUint16(framed, uint16(len(pkt)))
	copy(framed[2:], pkt)
	if _, err := conn.Write(framed); err != nil {
		return 0, err
	}

	// Over TCP every packet is prefixed with its 16-bit length.
	r := bufio.NewReader(conn)
	for range 4 {
		var hdr [2]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return 0, err
		}
		size := int(binary.BigEndian.Uint16(hdr[:]))
		if size == 0 || size > 2048 {
			return 0, errNoReply
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(r, body); err != nil {
			return 0, err
		}
		ackedSession, acked, ok := parseHandshakeReply(body)
		if ok && (!acked || ackedSession == sid) {
			return rtt, nil
		}
	}
	return 0, errNoReply
}

// hardResetPacket builds the client's first OpenVPN packet
// (P_CONTROL_HARD_RESET_CLIENT_V2, key ID 0, no acknowledgements, packet ID 0),
// the same packet OpenVPN sends when a profile has no tls-auth or tls-crypt.
func hardResetPacket(sessionID [8]byte) []byte {
	p := make([]byte, 0, 14)
	p = append(p, opControlHardResetClientV2<<3)
	p = append(p, sessionID[:]...)
	p = append(p, 0)          // acknowledgement count
	p = append(p, 0, 0, 0, 0) // message packet ID
	return p
}

// parseHandshakeReply checks that pkt is an OpenVPN server's answer to a
// hard reset: either its own hard reset or a bare acknowledgement. If the
// packet acknowledges something, acked is true and ackedSession is the client
// session it acknowledges.
func parseHandshakeReply(pkt []byte) (ackedSession [8]byte, acked, ok bool) {
	if len(pkt) < 1+8+1 {
		return ackedSession, false, false
	}
	op := pkt[0] >> 3
	if op != opControlHardResetServerV2 && op != opAckV1 {
		return ackedSession, false, false
	}
	n := int(pkt[9])
	if n == 0 {
		// A bare ACK with nothing acknowledged is meaningless.
		return ackedSession, false, op == opControlHardResetServerV2
	}
	idsEnd := 10 + 4*n
	if len(pkt) < idsEnd+8 {
		return ackedSession, false, false
	}
	copy(ackedSession[:], pkt[idsEnd:idsEnd+8])
	return ackedSession, true, true
}

func newSessionID() ([8]byte, error) {
	var sid [8]byte
	_, err := rand.Read(sid[:])
	return sid, err
}

// profileWrapsControlChannel reports whether a base64 OpenVPN profile uses
// tls-auth or tls-crypt, which make the server drop the probe packet.
func profileWrapsControlChannel(b64 string) bool {
	if b64 == "" {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return false
	}
	for _, line := range bytes.Split(raw, []byte("\n")) {
		l := strings.ToLower(strings.TrimSpace(string(line)))
		l = strings.TrimPrefix(l, "--")
		l = strings.TrimPrefix(l, "<")
		if strings.HasPrefix(l, "tls-auth") || strings.HasPrefix(l, "tls-crypt") {
			return true
		}
	}
	return false
}

// ProbeLatencies concurrently probes a slice of servers with ProbeServerLatency.
// onResult is called for each server as soon as its probe finishes, with the
// value ProbeServerLatency returned; it is not called once ctx is cancelled.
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
				ms := ProbeServerLatency(ctx, srv, probeTimeout)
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
