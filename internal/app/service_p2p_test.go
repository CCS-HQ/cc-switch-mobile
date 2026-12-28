package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"ccswitch-mobile/internal/discovery"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/p2p"
)

func TestRemotePairingURIAndP2PReconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Start in-process STUN responder and Mainline DHT bootstrap node (zero VPS!).
	stunSrv, err := p2p.NewTestSTUNServer("127.0.0.1:0", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stunSrv.Close()

	bootDHT, err := p2p.StartDHTNode([]string{"127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	defer bootDHT.Close()
	bootAddr := bootDHT.Addr()

	// Prepare ephemeral invite key & permanent device P2P key.
	inviteKey := make([]byte, 16)
	_, _ = rand.Read(inviteKey)
	permKey := make([]byte, 32)
	_, _ = rand.Read(permKey)
	permKeyHex := hex.EncodeToString(permKey)
	const (
		devID = "dev-remote-1"
		pin   = "654321"
		tok   = "bearer-tok-remote"
	)

	// Zero-VPS URI with NO rdv= and NO hosts= — only pk= and pin=.
	uri := "ccswitch-mobile://pair?id=" + devID +
		"&name=HomePC&pin=" + pin +
		"&pk=" + base64.RawURLEncoding.EncodeToString(inviteKey)
	parsed, err := discovery.ParsePairingURI(uri)
	if err != nil {
		t.Fatalf("ParsePairingURI failed: %v", err)
	}
	if len(parsed.Hosts) != 0 || len(parsed.P2PInviteKey) != 16 {
		t.Fatalf("unexpected parsed invite: %+v", parsed)
	}

	// Host mux handles /api/v1/pair (on invite slot) and /api/v1/info (on permanent slot).
	pairMux := http.NewServeMux()
	pairMux.HandleFunc("/api/v1/pair", func(w http.ResponseWriter, r *http.Request) {
		var req model.PairRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.PIN != pin {
			http.Error(w, "wrong pin", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(model.PairResponse{
			Token:      tok,
			DeviceID:   devID,
			DeviceName: "HomePC",
			Platform:   "windows",
			AppVersion: "4.0.63",
			P2PKey:     permKeyHex,
		})
	})

	infoMux := http.NewServeMux()
	infoMux.HandleFunc("/api/v1/info", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+tok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(model.InfoResponse{
			DeviceID:      devID,
			DeviceName:    "HomePC",
			Platform:      "windows",
			AppVersion:    "4.0.63",
			ServerTime:    time.Now().UnixMilli(),
			QuotaDisplay:  "left",
			ShowQuotaPace: true,
		})
	})
	infoMux.HandleFunc("/api/v1/events", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(": ping\n\n"))
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		<-ctx.Done()
	})

	// Launch temporary invite host slot and permanent device host slot via DHT.
	go serveP2PHostDHT(ctx, bootAddr, inviteKey, pairMux)
	go serveP2PHostDHT(ctx, bootAddr, permKey, infoMux)

	// In-memory secret store to confirm p2pKey is persisted outside state.json.
	var secMu sync.Mutex
	secrets := map[string]string{}
	svc := NewService(Options{
		DataDir: t.TempDir(),
		SecretGet: func(k string) (string, error) {
			secMu.Lock()
			defer secMu.Unlock()
			return secrets[k], nil
		},
		SecretSet: func(k, v string) error {
			secMu.Lock()
			defer secMu.Unlock()
			secrets[k] = v
			return nil
		},
		SecretDelete: func(k string) error {
			secMu.Lock()
			defer secMu.Unlock()
			delete(secrets, k)
			return nil
		},
		P2PSTUNServers:    []string{stunSrv.Addr()},
		P2PBootstrapNodes: []string{bootAddr},
	})
	defer svc.Close()

	_, paired, err := svc.HandlePairingURI(ctx, uri)
	if err != nil || !paired {
		t.Fatalf("HandlePairingURI failed: paired=%v err=%v", paired, err)
	}

	secMu.Lock()
	gotP2P := secrets["p2p:"+devID]
	secMu.Unlock()
	if gotP2P != permKeyHex {
		t.Fatalf("expected persisted p2p key %q, got %q", permKeyHex, gotP2P)
	}

	if got := svc.Connection(); got.Status != "online" || got.Transport != "p2p" {
		t.Fatalf("expected online via p2p, got %+v", got)
	}
}

func serveP2PHostDHT(ctx context.Context, bootAddr string, key []byte, handler http.Handler) {
	slot := p2p.DeriveSlotID(key)
	sock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		return
	}
	defer sock.Close()

	dhtNode, err := p2p.StartDHTNode([]string{bootAddr})
	if err != nil {
		return
	}
	defer dhtNode.Close()

	crypto := p2p.NewSlotCrypto(key)
	rec := p2p.EndpointRecord{
		EP:    p2p.RandomHex8(),
		Role:  "host",
		Cands: []string{sock.LocalAddr().String()},
		NAT:   "cone",
		TS:    time.Now().Unix(),
	}
	_, _ = dhtNode.PublishEndpoint(ctx, crypto, "host", rec, sock.LocalAddr().(*net.UDPAddr).Port, time.Now().Unix())

	buf := make([]byte, 1500)
	for {
		_ = sock.SetReadDeadline(time.Now().Add(8 * time.Second))
		n, from, err := sock.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if n >= 1200 && buf[0]&0xc0 == 0xc0 {
			break
		}
		pkt, ok := p2p.DecodePacket(buf[:n])
		if !ok {
			continue
		}
		if pkt.Type == "probe" && p2p.VerifyPunchMAC(key, "probe", slot, pkt.TX, pkt.MAC) {
			tx := p2p.RandomHex8()
			ack, _ := p2p.EncodePacket(p2p.Packet{Type: "ack", TX: tx, MAC: p2p.ComputePunchMAC(key, "ack", slot, tx)})
			_, _ = sock.WriteToUDP(ack, from)
		}
		if pkt.Type == "select" && p2p.VerifyPunchMAC(key, "select", slot, pkt.TX, pkt.MAC) {
			break
		}
	}
	_ = sock.SetReadDeadline(time.Time{})

	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: priv}},
		NextProtos:   []string{p2p.ALPN},
		MinVersion:   tls.VersionTLS13,
	}
	tr := &quic.Transport{Conn: sock}
	defer tr.Close()
	ln, err := tr.Listen(tlsCfg, &quic.Config{})
	if err != nil {
		return
	}
	defer ln.Close()
	conn, err := ln.Accept(ctx)
	if err != nil {
		return
	}
	tlsState := conn.ConnectionState().TLS
	ekm, err := tlsState.ExportKeyingMaterial(p2p.EKMLabel, []byte(p2p.EKMContext), 32)
	if err != nil {
		return
	}
	s0, err := conn.AcceptStream(ctx)
	if err != nil {
		return
	}
	var gotClient [32]byte
	if _, err := io.ReadFull(s0, gotClient[:]); err != nil {
		return
	}
	wantClient := p2p.ComputeEKMProof(key, "client", ekm)
	if !hmac.Equal(gotClient[:], wantClient[:]) {
		_ = conn.CloseWithError(p2p.QUICErrAuthFailed, "auth_failed")
		return
	}
	hp := p2p.ComputeEKMProof(key, "host", ekm)
	_, _ = s0.Write(hp[:])
	_ = s0.Close()

	hs := &http.Server{Handler: handler}
	_ = hs.Serve(&testQUICListener{conn: conn, local: sock.LocalAddr(), remote: conn.RemoteAddr()})
}

type testQUICListener struct {
	conn   *quic.Conn
	local  net.Addr
	remote net.Addr
}

func (l *testQUICListener) Accept() (net.Conn, error) {
	s, err := l.conn.AcceptStream(context.Background())
	if err != nil {
		return nil, err
	}
	return &testQUICStreamConn{Stream: s, local: l.local, remote: l.remote}, nil
}
func (l *testQUICListener) Close() error   { return l.conn.CloseWithError(0, "done") }
func (l *testQUICListener) Addr() net.Addr { return l.local }

type testQUICStreamConn struct {
	*quic.Stream
	local  net.Addr
	remote net.Addr
}

func (c *testQUICStreamConn) Close() error {
	c.Stream.CancelRead(0)
	return c.Stream.Close()
}
func (c *testQUICStreamConn) LocalAddr() net.Addr  { return c.local }
func (c *testQUICStreamConn) RemoteAddr() net.Addr { return c.remote }
