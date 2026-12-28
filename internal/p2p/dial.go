package p2p

import (
	"context"
	"crypto/hmac"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
)

// DialConfig configures a zero-VPS STUN + Mainline DHT + `!CS1` UDP hole-punching
// and same-socket QUIC dial.
type DialConfig struct {
	Key            []byte
	SlotID         string   // optional; derived from Key when empty
	HintCands      []string // optional direct public/IPv6 candidates from QR dc= or cached RemoteCands
	STUNServers    []string // nil uses DefaultSTUNServers
	BootstrapNodes []string // nil uses DefaultBootstrapNodes
}

// Link owns a punched UDP socket, its quic.Transport, and the mutually
// authenticated QUIC connection.
type Link struct {
	sock   *net.UDPConn
	tr     *quic.Transport
	conn   *quic.Conn
	peer   *net.UDPAddr
	cancel context.CancelFunc
	once   sync.Once
}

// PeerAddr returns the remote UDP address selected by hole-punching.
func (l *Link) PeerAddr() string {
	if l == nil || l.peer == nil {
		return ""
	}
	return l.peer.String()
}

// Close tears down the QUIC connection, transport, and underlying UDP socket.
func (l *Link) Close() error {
	if l == nil {
		return nil
	}
	var err error
	l.once.Do(func() {
		l.cancel()
		_ = l.conn.CloseWithError(0, "closed")
		_ = l.tr.Close()
		err = l.sock.Close()
	})
	return err
}

// HTTPTransport returns an http.Transport whose connections are bidirectional
// QUIC streams multiplexed over this Link (supporting HTTP/1.1 + SSE).
func (l *Link) HTTPTransport() *http.Transport {
	return &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			stream, err := l.conn.OpenStreamSync(ctx)
			if err != nil {
				return nil, err
			}
			return &quicStreamConn{
				Stream: stream,
				local:  l.sock.LocalAddr(),
				remote: l.peer,
			}, nil
		},
		MaxIdleConns:        8,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     60 * time.Second,
		DisableKeepAlives:   false,
	}
}

type quicStreamConn struct {
	*quic.Stream
	local  net.Addr
	remote net.Addr
}

func (c *quicStreamConn) Close() error {
	c.Stream.CancelRead(0)
	return c.Stream.Close()
}

func (c *quicStreamConn) LocalAddr() net.Addr  { return c.local }
func (c *quicStreamConn) RemoteAddr() net.Addr { return c.remote }

func isLoopbackBootstrap(nodes []string) bool {
	for _, raw := range nodes {
		s := strings.TrimSpace(raw)
		if isLoopbackStr(s) || strings.HasPrefix(s, "localhost:") {
			return true
		}
	}
	return false
}

// Dial performs zero-VPS STUN discovery + Mainline DHT rendezvous + `!CS1` UDP
// hole-punching, hands the winning UDP socket to quic-go, and executes Stream 0
// TLS 1.3 EKM mutual authentication.
func Dial(ctx context.Context, cfg DialConfig) (*Link, error) {
	if len(cfg.Key) == 0 {
		return nil, ErrAuthFailed
	}
	slot := cfg.SlotID
	if slot == "" {
		slot = DeriveSlotID(cfg.Key)
	}
	stunServers := cfg.STUNServers
	if len(stunServers) == 0 {
		stunServers = DefaultSTUNServers
	}
	bootstrap := cfg.BootstrapNodes
	if len(bootstrap) == 0 {
		bootstrap = DefaultBootstrapNodes
	}
	loopbackMode := isLoopbackBootstrap(bootstrap)

	sock, peer, err := zeroVPSPunch(ctx, slot, cfg.Key, cfg.HintCands, stunServers, bootstrap, loopbackMode)
	if err != nil {
		return nil, err
	}

	link, err := upgradeQUIC(ctx, sock, peer, cfg.Key, slot)
	if err != nil {
		_ = sock.Close()
		return nil, err
	}
	return link, nil
}

func gatherLocalCandidates(v4Local *net.UDPAddr, v6Sock *net.UDPConn, stunAddr *net.UDPAddr, loopbackMode bool) []string {
	var cands []string
	seen := map[string]bool{}
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		cands = append(cands, s)
	}
	addIPPort := func(ip net.IP, port int) {
		if ip == nil || port <= 0 {
			return
		}
		add(net.JoinHostPort(ip.String(), fmt.Sprintf("%d", port)))
	}

	if stunAddr != nil {
		addIPPort(stunAddr.IP, stunAddr.Port)
	}
	if loopbackMode && v4Local != nil {
		addIPPort(v4Local.IP, v4Local.Port)
		return cands
	}

	if v6Sock != nil {
		if la, ok := v6Sock.LocalAddr().(*net.UDPAddr); ok {
			if ip6 := detectGlobalIPv6(); ip6 != nil {
				addIPPort(ip6, la.Port)
			}
		}
	}

	v4Port := 0
	if v4Local != nil {
		v4Port = v4Local.Port
	}
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ipNet, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				v4 := ipNet.IP.To4()
				if v4 != nil && v4.IsPrivate() && !(v4[0] == 198 && (v4[1] == 18 || v4[1] == 19)) {
					addIPPort(v4, v4Port)
				}
			}
		}
	}
	// Android 11+ fallback when net.Interfaces() is blocked by SELinux.
	for _, target := range []string{"192.168.1.1:9", "192.168.0.1:9", "10.0.0.1:9", "172.16.0.1:9"} {
		if c, err := net.Dial("udp4", target); err == nil {
			if la, ok := c.LocalAddr().(*net.UDPAddr); ok {
				if v4 := la.IP.To4(); v4 != nil && v4.IsPrivate() {
					addIPPort(v4, v4Port)
				}
			}
			_ = c.Close()
		}
	}
	if len(cands) > dhtMaxRecordCands {
		cands = cands[:dhtMaxRecordCands]
	}
	return cands
}

func detectGlobalIPv6() net.IP {
	c, err := net.Dial("udp6", "[2400:3200::1]:53")
	if err != nil {
		return nil
	}
	defer c.Close()
	la, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok || la.IP == nil || la.IP.To4() != nil {
		return nil
	}
	if la.IP.IsGlobalUnicast() && !la.IP.IsPrivate() && !la.IP.IsLinkLocalUnicast() {
		return la.IP
	}
	return nil
}

func parsePeerCands(extra []string, hasV6 bool) []*net.UDPAddr {
	var out []*net.UDPAddr
	for _, raw := range extra {
		a, err := net.ResolveUDPAddr("udp", strings.TrimSpace(raw))
		if err != nil || a.IP == nil || a.Port <= 0 || a.IP.IsUnspecified() {
			continue
		}
		if a.IP.To4() == nil && !hasV6 {
			continue
		}
		if !slices.ContainsFunc(out, func(prev *net.UDPAddr) bool { return sameUDPAddr(prev, a) }) {
			out = append(out, a)
		}
	}
	return out
}

func sameUDPAddr(a, b *net.UDPAddr) bool {
	return a != nil && b != nil && a.Port == b.Port && a.IP.Equal(b.IP)
}

func cloneUDPAddr(a *net.UDPAddr) *net.UDPAddr {
	if a == nil {
		return nil
	}
	return &net.UDPAddr{
		IP:   cloneIP(a.IP),
		Port: a.Port,
		Zone: a.Zone,
	}
}

func zeroVPSPunch(
	ctx context.Context,
	slot string,
	key []byte,
	hintCands []string,
	stunServers []string,
	bootstrap []string,
	loopbackMode bool,
) (*net.UDPConn, *net.UDPAddr, error) {
	bindIP := net.IPv4zero
	if loopbackMode {
		bindIP = net.IPv4(127, 0, 0, 1)
	}
	sock4, err := net.ListenUDP("udp4", &net.UDPAddr{IP: bindIP, Port: 0})
	if err != nil {
		return nil, nil, err
	}
	var sock6 *net.UDPConn
	if !loopbackMode && detectGlobalIPv6() != nil {
		if s6, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6unspecified, Port: 0}); err == nil {
			sock6 = s6
		}
	}
	closeAll := func() {
		_ = sock4.Close()
		if sock6 != nil {
			_ = sock6.Close()
		}
	}

	v4Local := sock4.LocalAddr().(*net.UDPAddr)
	deadline := time.Now().Add(6500 * time.Millisecond)

	var (
		mu       sync.Mutex
		targets  = parsePeerCands(hintCands, sock6 != nil)
		sawHost  = len(targets) > 0
		chosen   *net.UDPAddr
		chosenOn *net.UDPConn
		done     = make(chan struct{})
		stop     atomic.Bool
		wg       sync.WaitGroup
	)
	addTarget := func(a *net.UDPAddr) {
		if a == nil || a.IP == nil || a.Port <= 0 || a.IP.IsUnspecified() {
			return
		}
		if a.IP.To4() == nil && sock6 == nil {
			return
		}
		mu.Lock()
		sawHost = true
		if !slices.ContainsFunc(targets, func(b *net.UDPAddr) bool { return sameUDPAddr(a, b) }) {
			targets = append(targets, cloneUDPAddr(a))
		}
		mu.Unlock()
	}
	sendPunch := func(kind string, to *net.UDPAddr) {
		tx := RandomHex8()
		raw, err := EncodePacket(Packet{
			Type: kind,
			TX:   tx,
			MAC:  ComputePunchMAC(key, kind, slot, tx),
		})
		if err != nil {
			return
		}
		via := sock4
		if to.IP.To4() == nil {
			if sock6 == nil {
				return
			}
			via = sock6
		}
		_, _ = via.WriteToUDP(raw, to)
	}
	pick := func(c *net.UDPConn, from *net.UDPAddr) {
		mu.Lock()
		if chosen == nil {
			chosen = cloneUDPAddr(from)
			chosenOn = c
			close(done)
		}
		mu.Unlock()
	}
	handlePunchPacket := func(c *net.UDPConn, data []byte, from *net.UDPAddr, triggered map[string]bool) bool {
		pkt, ok := DecodePacket(data)
		if !ok {
			return false
		}
		switch pkt.Type {
		case "probe":
			if !VerifyPunchMAC(key, "probe", slot, pkt.TX, pkt.MAC) {
				return false
			}
			sendPunch("ack", from)
			fk := from.String()
			if !triggered[fk] {
				triggered[fk] = true
				sendPunch("probe", from)
				addTarget(from)
			}
		case "ack":
			if VerifyPunchMAC(key, "ack", slot, pkt.TX, pkt.MAC) {
				pick(c, from)
				return true
			}
		case "select":
			if VerifyPunchMAC(key, "select", slot, pkt.TX, pkt.MAC) {
				pick(c, from)
				return true
			}
		}
		return false
	}

	// Start immediate probing if direct hint candidates (QR dc= or cached RemoteCands) exist.
	stunDone := make(chan struct{})
	var (
		stunMapped *net.UDPAddr
		isSym      bool
	)

	// Run short STUN probe on sock4 before launching listener goroutines (forwarding
	// any early incoming !CS1 packets directly into handlePunchPacket).
	earlyTriggered := map[string]bool{}
	stunMapped, isSym = ProbeSTUN(ctx, sock4, stunServers, func(data []byte, from *net.UDPAddr) {
		handlePunchPacket(sock4, data, from, earlyTriggered)
	})
	close(stunDone)
	<-stunDone

	listen := func(c *net.UDPConn) {
		defer wg.Done()
		lbuf := make([]byte, 1500)
		triggered := map[string]bool{}
		for !stop.Load() {
			_ = c.SetReadDeadline(deadline)
			n, from, err := c.ReadFromUDP(lbuf)
			if err != nil || stop.Load() {
				return
			}
			if IsSTUNPacket(lbuf[:n]) {
				continue
			}
			if handlePunchPacket(c, lbuf[:n], from, triggered) {
				return
			}
		}
	}

	wg.Add(1)
	go listen(sock4)
	if sock6 != nil {
		wg.Add(1)
		go listen(sock6)
	}

	// Separate S_dht socket for Mainline DHT (BEP-05 + encrypted BEP-44).
	dhtCtx, dhtCancel := context.WithCancel(ctx)
	var dhtNode *DHTNode
	if dn, err := StartDHTNode(bootstrap); err == nil {
		dhtNode = dn
		crypto := NewSlotCrypto(key)
		ep := RandomHex8()
		cands := gatherLocalCandidates(v4Local, sock6, stunMapped, loopbackMode)
		natLabel := "cone"
		if isSym {
			natLabel = "sym"
		}
		extPort := 0
		if stunMapped != nil {
			extPort = stunMapped.Port
		}
		go func() {
			rec := EndpointRecord{
				EP:    ep,
				Role:  "client",
				Cands: cands,
				NAT:   natLabel,
				TS:    time.Now().Unix(),
			}
			_, _ = dn.PublishEndpoint(dhtCtx, crypto, "client", rec, extPort, time.Now().Unix())
		}()
		go func() {
			ticker := time.NewTicker(900 * time.Millisecond)
			defer ticker.Stop()
			for {
				found := dn.FindPeerCandidates(dhtCtx, crypto, "host", sock6 != nil)
				for _, a := range found {
					addTarget(a)
				}
				select {
				case <-dhtCtx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}

	stopAll := func() {
		dhtCancel()
		if dhtNode != nil {
			_ = dhtNode.Close()
		}
		stop.Store(true)
		_ = sock4.SetReadDeadline(time.Now())
		if sock6 != nil {
			_ = sock6.SetReadDeadline(time.Now())
		}
		wg.Wait()
	}

	// If early !CS1 ack already won during STUN probe, finish immediately.
	select {
	case <-done:
		stopAll()
		for range 3 {
			sendPunch("select", chosen)
		}
		if sock6 != nil {
			if chosenOn == sock4 {
				_ = sock6.Close()
			} else {
				_ = sock4.Close()
			}
		}
		_ = chosenOn.SetReadDeadline(time.Time{})
		return chosenOn, chosen, nil
	default:
	}

	probeTick := time.NewTicker(20 * time.Millisecond)
	defer probeTick.Stop()

	for {
		mu.Lock()
		snap := make([]*net.UDPAddr, len(targets))
		copy(snap, targets)
		mu.Unlock()
		for _, tgt := range snap {
			sendPunch("probe", tgt)
		}

		select {
		case <-ctx.Done():
			stopAll()
			closeAll()
			return nil, nil, ctx.Err()
		case <-done:
			stopAll()
			for range 3 {
				sendPunch("select", chosen)
			}
			if sock6 != nil {
				if chosenOn == sock4 {
					_ = sock6.Close()
				} else {
					_ = sock4.Close()
				}
			}
			_ = chosenOn.SetReadDeadline(time.Time{})
			return chosenOn, chosen, nil
		case <-probeTick.C:
		}
		if time.Now().After(deadline) {
			stopAll()
			closeAll()
			mu.Lock()
			hadHost := sawHost
			mu.Unlock()
			if !hadHost {
				return nil, nil, ErrHostOffline
			}
			return nil, nil, ErrPunchBlocked
		}
	}
}

func upgradeQUIC(ctx context.Context, sock *net.UDPConn, peer *net.UDPAddr, key []byte, slot string) (*Link, error) {
	tr := &quic.Transport{Conn: sock}
	nonQUICCtx, cancel := context.WithCancel(context.Background())
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := tr.ReadNonQUICPacket(nonQUICCtx, buf)
			if err != nil {
				return
			}
			pkt, ok := DecodePacket(buf[:n])
			if !ok || pkt.Type != "probe" {
				continue
			}
			if !VerifyPunchMAC(key, "probe", slot, pkt.TX, pkt.MAC) {
				continue
			}
			tx := RandomHex8()
			if raw, err := EncodePacket(Packet{
				Type: "ack",
				TX:   tx,
				MAC:  ComputePunchMAC(key, "ack", slot, tx),
			}); err == nil {
				_, _ = tr.WriteTo(raw, from)
			}
		}
	}()

	dialCtx, dialCancel := context.WithTimeout(ctx, 10*time.Second)
	defer dialCancel()
	tlsCfg := &tls.Config{
		InsecureSkipVerify: true, // Authenticated via TLS 1.3 EKM HMAC on Stream 0.
		MinVersion:         tls.VersionTLS13,
		NextProtos:         []string{ALPN},
	}
	quicCfg := &quic.Config{
		KeepAlivePeriod: 15 * time.Second,
		MaxIdleTimeout:  45 * time.Second,
	}
	conn, err := tr.Dial(dialCtx, peer, tlsCfg, quicCfg)
	if err != nil {
		cancel()
		_ = tr.Close()
		return nil, err
	}

	if err := clientEKMAuth(dialCtx, conn, key); err != nil {
		cancel()
		_ = conn.CloseWithError(QUICErrAuthFailed, "auth_failed")
		_ = tr.Close()
		return nil, err
	}

	return &Link{
		sock:   sock,
		tr:     tr,
		conn:   conn,
		peer:   peer,
		cancel: cancel,
	}, nil
}

func clientEKMAuth(ctx context.Context, conn *quic.Conn, key []byte) error {
	tlsState := conn.ConnectionState().TLS
	ekm, err := tlsState.ExportKeyingMaterial(EKMLabel, []byte(EKMContext), 32)
	if err != nil {
		return err
	}
	stream, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(10 * time.Second))

	clientProof := ComputeEKMProof(key, "client", ekm)
	if _, err := stream.Write(clientProof[:]); err != nil {
		return err
	}
	wantHost := ComputeEKMProof(key, "host", ekm)
	var gotHost [32]byte
	if _, err := io.ReadFull(stream, gotHost[:]); err != nil {
		var appErr *quic.ApplicationError
		if errors.As(err, &appErr) && appErr.ErrorCode == QUICErrAuthFailed {
			return ErrAuthFailed
		}
		return fmt.Errorf("%w: %v", ErrAuthFailed, err)
	}
	if !hmac.Equal(gotHost[:], wantHost[:]) {
		return ErrAuthFailed
	}
	return nil
}
