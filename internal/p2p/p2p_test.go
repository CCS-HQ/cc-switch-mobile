package p2p

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
)

func TestWirePrefixClearsQUICFixedBit(t *testing.T) {
	if WirePrefix != "!CS1 " {
		t.Fatalf("unexpected prefix: %q", WirePrefix)
	}
	if WirePrefix[0]&0x40 != 0 {
		t.Fatalf("first byte 0x%02x must clear QUIC fixed bit 0x40", WirePrefix[0])
	}
}

func TestDeterministicCryptoVectors(t *testing.T) {
	key := make([]byte, 32)
	ekm := make([]byte, 32)
	for i := range 32 {
		key[i] = 0x42
		ekm[i] = 0x11
	}
	tx := "0102030405060708"

	slot := DeriveSlotID(key)
	mac := ComputePunchMAC(key, "probe", slot, tx)
	cp := ComputeEKMProof(key, "client", ekm)
	hp := ComputeEKMProof(key, "host", ekm)

	if !VerifyPunchMAC(key, "probe", slot, tx, mac) {
		t.Fatal("expected probe MAC to verify")
	}
	if VerifyPunchMAC(key, "ack", slot, tx, mac) {
		t.Fatal("expected ack MAC mismatch")
	}

	const (
		wantSlot   = "6b4bee8cef769a7d299989d42dc782d8"
		wantMAC    = "d97388eeae4adef8c7699c0f23cc6211"
		wantClient = "bcfac6892e3a905337523bea3936c1a839cdce5ddfbff763ad473df19222dbc1"
		wantHost   = "57f24f5e3284413cb7a956b82366b1a23520a2be3be73f1506085a28c1c2b87f"
	)
	if slot != wantSlot {
		t.Fatalf("slot mismatch: got %s want %s", slot, wantSlot)
	}
	if mac != wantMAC {
		t.Fatalf("mac mismatch: got %s want %s", mac, wantMAC)
	}
	if got := hex.EncodeToString(cp[:]); got != wantClient {
		t.Fatalf("client proof mismatch: got %s want %s", got, wantClient)
	}
	if got := hex.EncodeToString(hp[:]); got != wantHost {
		t.Fatalf("host proof mismatch: got %s want %s", got, wantHost)
	}
}

func TestBEP44OfficialVectorAndCrossLanguageCrypto(t *testing.T) {
	// Official BEP-44 Test Vector 1.
	v := []byte("Hello World!")
	payload := BEP44SignPayload(1, v)
	if string(payload) != "3:seqi1e1:v12:Hello World!" {
		t.Fatalf("unexpected BEP-44 payload: %q", string(payload))
	}
	pub, _ := hex.DecodeString("77ff84905a91936367c01360803104f92432fcd904a43511876df5cdf3e7e548")
	sig, _ := hex.DecodeString("305ac8aeb6c9c151fa120f120ea2cfb923564e11552d06a5d856091e5e853cff1260d3f39e4999684aa92eb73ffd136e6f4f3ecbfda0ce53a1608ecd7ae21f01")
	target := sha120(pub)
	if got := hex.EncodeToString(target[:]); got != "4a533d47ec9c7d95b1ad75f576cffc641853b750" {
		t.Fatalf("BEP-44 target mismatch: %s", got)
	}
	if !BEP44VerifySig(pub, 1, v, sig) {
		t.Fatal("BEP-44 official vector signature failed")
	}
	if BEP44VerifySig(pub, 2, v, sig) {
		t.Fatal("BEP-44 signature must reject wrong seq")
	}

	// Cross-language pinned vector for K = [0x42; 32] (identical in Rust dht.rs).
	key := make([]byte, 32)
	for i := range 32 {
		key[i] = 0x42
	}
	c := NewSlotCrypto(key)
	if got := hex.EncodeToString(c.HostPub); got != "1e10de16cb68caed5d78d76605ea428fbbaf4f4ef4b0603407bac8ef792989dc" {
		t.Fatalf("host_pub mismatch: %s", got)
	}
	if got := hex.EncodeToString(c.HostTarget[:]); got != "7dd34d9d4d01a9885722771e3b7e01b5cfd6eb61" {
		t.Fatalf("host_target mismatch: %s", got)
	}
	if got := hex.EncodeToString(c.ClientPub); got != "c097b89e97e72f3c8a5c2ec03b1037461179258ba037180eb0145c629573eb55" {
		t.Fatalf("client_pub mismatch: %s", got)
	}
	if got := hex.EncodeToString(c.ClientTarget[:]); got != "6fc63aa3255fb785c0c2037729562132d8798dfa" {
		t.Fatalf("client_target mismatch: %s", got)
	}
	if got := hex.EncodeToString(c.HostInfoHash[:]); got != "9d090e8a9d89578713ff3f6f969bedd735069523" {
		t.Fatalf("host_infohash mismatch: %s", got)
	}
	if got := hex.EncodeToString(c.ClientInfoHash[:]); got != "b98a72f340f78399816be4b755ca834b9ebf1794" {
		t.Fatalf("client_infohash mismatch: %s", got)
	}
	hostSig := c.signForRole("host", 1700000000, v)
	if got := hex.EncodeToString(hostSig); got != "f0ea23334fd5f74c45b5e09ae046ce07ad5e70edb8483c030d2d87a8cad100f15747da40fc93e08bf1eeb5df8db43bb495be098b53aea1704c7c8adbdd76b509" {
		t.Fatalf("host_sig mismatch: %s", got)
	}
}

func TestSTUNCodecAndProbe(t *testing.T) {
	s1, err := NewTestSTUNServer("127.0.0.1:0", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s1.Close()
	s2, err := NewTestSTUNServer("127.0.0.1:0", 12)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	sock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	mapped, isSym := ProbeSTUN(context.Background(), sock, []string{s1.Addr(), s2.Addr()}, nil)
	if mapped == nil || !isSym {
		t.Fatalf("expected symmetric detection, got mapped=%v sym=%v", mapped, isSym)
	}
}

func TestEndToEndZeroVPSDHTPunchQUICAndSSE(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	stunSrv, err := NewTestSTUNServer("127.0.0.1:0", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stunSrv.Close()

	bootDHT, err := StartDHTNode([]string{"127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	defer bootDHT.Close()
	bootAddr := bootDHT.Addr()

	// 1. DHT-only discovery (no HintCands at all).
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	slot := DeriveSlotID(key)

	hostErr := make(chan error, 1)
	go func() {
		hostErr <- runZeroVPSHost(ctx, bootAddr, slot, key, key, nil)
	}()

	link, err := Dial(ctx, DialConfig{
		Key:            key,
		STUNServers:    []string{stunSrv.Addr()},
		BootstrapNodes: []string{bootAddr},
	})
	if err != nil {
		t.Fatalf("DHT-only Dial failed: %v", err)
	}
	defer link.Close()

	rt := link.HTTPTransport()
	defer rt.CloseIdleConnections()
	hc := &http.Client{Transport: rt, Timeout: 5 * time.Second}

	resp, err := hc.Get("http://ccswitch.p2p/api/v1/ping")
	if err != nil {
		t.Fatalf("HTTP GET over QUIC failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "ok-p2p") {
		t.Fatalf("unexpected ping response: %d %q", resp.StatusCode, string(body))
	}

	sresp, err := hc.Get("http://ccswitch.p2p/api/v1/events")
	if err != nil {
		t.Fatalf("SSE GET over QUIC failed: %v", err)
	}
	sc := bufio.NewScanner(sresp.Body)
	foundData := false
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "data:") {
			foundData = true
			break
		}
	}
	_ = sresp.Body.Close()
	if !foundData {
		t.Fatal("expected SSE data line over QUIC")
	}

	// 2. Direct HintCands (dc=) punch + wrong-key EKM rejection.
	wrongKey := make([]byte, 32)
	_, _ = rand.Read(wrongKey)
	hintCh := make(chan string, 1)
	go func() {
		_ = runZeroVPSHost(ctx, bootAddr, DeriveSlotID(wrongKey), wrongKey, key, hintCh)
	}()
	directAddr := <-hintCh
	_, err = Dial(ctx, DialConfig{
		Key:            wrongKey,
		HintCands:      []string{directAddr},
		STUNServers:    []string{stunSrv.Addr()},
		BootstrapNodes: []string{bootAddr},
	})
	if !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed for wrong key, got %v", err)
	}
}

func runZeroVPSHost(ctx context.Context, bootAddr, slot string, punchKey, ekmKey []byte, readyAddr chan<- string) error {
	sock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		return err
	}
	if readyAddr != nil {
		readyAddr <- sock.LocalAddr().String()
	}

	dhtNode, err := StartDHTNode([]string{bootAddr})
	if err != nil {
		_ = sock.Close()
		return err
	}
	defer dhtNode.Close()

	crypto := NewSlotCrypto(punchKey)
	rec := EndpointRecord{
		EP:    RandomHex8(),
		Role:  "host",
		Cands: []string{sock.LocalAddr().String()},
		NAT:   "cone",
		TS:    time.Now().Unix(),
	}
	_, _ = dhtNode.PublishEndpoint(ctx, crypto, "host", rec, sock.LocalAddr().(*net.UDPAddr).Port, time.Now().Unix())

	buf := make([]byte, 1500)
	for {
		_ = sock.SetReadDeadline(time.Now().Add(6 * time.Second))
		n, from, err := sock.ReadFromUDP(buf)
		if err != nil {
			_ = sock.Close()
			return err
		}
		if n >= 1200 && buf[0]&0xc0 == 0xc0 {
			break
		}
		pkt, ok := DecodePacket(buf[:n])
		if !ok {
			continue
		}
		if pkt.Type == "probe" && VerifyPunchMAC(punchKey, "probe", slot, pkt.TX, pkt.MAC) {
			tx := RandomHex8()
			ack, _ := EncodePacket(Packet{Type: "ack", TX: tx, MAC: ComputePunchMAC(punchKey, "ack", slot, tx)})
			_, _ = sock.WriteToUDP(ack, from)
		}
		if pkt.Type == "select" && VerifyPunchMAC(punchKey, "select", slot, pkt.TX, pkt.MAC) {
			break
		}
	}
	_ = sock.SetReadDeadline(time.Time{})

	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: priv}},
		NextProtos:   []string{ALPN},
		MinVersion:   tls.VersionTLS13,
	}
	tr := &quic.Transport{Conn: sock}
	defer tr.Close()
	defer sock.Close()
	ln, err := tr.Listen(tlsCfg, &quic.Config{})
	if err != nil {
		return err
	}
	defer ln.Close()
	conn, err := ln.Accept(ctx)
	if err != nil {
		return err
	}

	tlsState := conn.ConnectionState().TLS
	ekm, err := tlsState.ExportKeyingMaterial(EKMLabel, []byte(EKMContext), 32)
	if err != nil {
		return err
	}
	s0, err := conn.AcceptStream(ctx)
	if err != nil {
		return err
	}
	var gotClient [32]byte
	if _, err := io.ReadFull(s0, gotClient[:]); err != nil {
		return err
	}
	wantClient := ComputeEKMProof(ekmKey, "client", ekm)
	if !hmac.Equal(gotClient[:], wantClient[:]) {
		_ = conn.CloseWithError(QUICErrAuthFailed, "auth_failed")
		return ErrAuthFailed
	}
	hostProof := ComputeEKMProof(ekmKey, "host", ekm)
	_, _ = s0.Write(hostProof[:])
	_ = s0.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/ping", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok-p2p"}`))
	})
	mux.HandleFunc("/api/v1/events", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: update\ndata: {\"kind\":\"usage_updated\"}\n\n"))
	})
	hs := &http.Server{Handler: mux}
	return hs.Serve(&quicListener{conn: conn, local: sock.LocalAddr(), remote: conn.RemoteAddr()})
}

type quicListener struct {
	conn   *quic.Conn
	local  net.Addr
	remote net.Addr
}

func (l *quicListener) Accept() (net.Conn, error) {
	s, err := l.conn.AcceptStream(context.Background())
	if err != nil {
		return nil, err
	}
	return &quicStreamConn{Stream: s, local: l.local, remote: l.remote}, nil
}
func (l *quicListener) Close() error   { return l.conn.CloseWithError(0, "done") }
func (l *quicListener) Addr() net.Addr { return l.local }
