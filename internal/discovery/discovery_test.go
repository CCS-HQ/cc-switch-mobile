package discovery

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"ccswitch-mobile/internal/model"
)

func TestParsePairingURI(t *testing.T) {
	raw := "ccswitch-mobile://pair?id=dev-1&name=Jason%20PC&hosts=192.168.1.42:15722,10.0.0.5:15722&pin=482915"
	inv, err := ParsePairingURI(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if inv.DeviceID != "dev-1" || inv.DeviceName != "Jason PC" || inv.PIN != "482915" {
		t.Fatalf("unexpected invite: %+v", inv)
	}
	if len(inv.Hosts) != 2 || inv.Hosts[0] != "192.168.1.42:15722" {
		t.Fatalf("unexpected hosts: %+v", inv.Hosts)
	}

	// Plain IP without port defaults to 15722.
	plain, err := ParsePairingURI("192.168.1.88")
	if err != nil {
		t.Fatalf("unexpected error for plain ip: %v", err)
	}
	if len(plain.Hosts) != 1 || plain.Hosts[0] != "192.168.1.88:15722" {
		t.Fatalf("unexpected plain invite: %+v", plain)
	}

	if _, err := ParsePairingURI("ccswitch-mobile://pair?id=x"); err == nil {
		t.Fatal("expected error for URI without hosts")
	}

	// Zero-VPS P2P-only URI (pk= without rdv= or hosts=).
	pkURI := "ccswitch-mobile://pair?id=dev-dht&name=Home&pin=654321&pk=AAAAAAAAAAAAAAAAAAAAAA"
	dhtInv, err := ParsePairingURI(pkURI)
	if err != nil {
		t.Fatalf("expected pk-only URI to succeed: %v", err)
	}
	if len(dhtInv.P2PInviteKey) != 16 || len(dhtInv.DirectCands) != 0 {
		t.Fatalf("unexpected pk-only invite: %+v", dhtInv)
	}

	// P2P URI with direct public/IPv6 hint candidates (dc=).
	dcURI := pkURI + "&dc=203.0.113.5:41820,[240e:1234::1]:51235,bad-entry"
	dcInv, err := ParsePairingURI(dcURI)
	if err != nil {
		t.Fatalf("expected pk+dc URI to succeed: %v", err)
	}
	if len(dcInv.DirectCands) != 2 || dcInv.DirectCands[0] != "203.0.113.5:41820" || dcInv.DirectCands[1] != "[240e:1234::1]:51235" {
		t.Fatalf("unexpected direct cands: %+v", dcInv.DirectCands)
	}
}

func TestScanAddrLoopbackRoundTrip(t *testing.T) {
	srv, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	go func() {
		buf := make([]byte, 256)
		n, peer, err := srv.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if string(buf[:n]) != DiscoverMagic {
			return
		}
		resp, _ := json.Marshal(discoveryReply{
			Magic:       ReplyMagic,
			DeviceID:    "dev-loopback",
			DeviceName:  "Loopback-PC",
			Platform:    "windows",
			AppVersion:  "4.0.63",
			HTTPPort:    15722,
			PairingOpen: true,
		})
		_, _ = srv.WriteToUDP(resp, peer)
	}()

	got, err := ScanAddr(context.Background(), srv.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 host, got %d (%+v)", len(got), got)
	}
	want := model.DiscoveredHost{
		DeviceID:   "dev-loopback",
		DeviceName: "Loopback-PC",
		HTTPPort:   15722,
	}
	if got[0].DeviceID != want.DeviceID || got[0].DeviceName != want.DeviceName || !got[0].PairingOpen {
		t.Fatalf("unexpected host: %+v", got[0])
	}
}

func TestDetectLocalPrivateIPv4s(t *testing.T) {
	ips := detectLocalPrivateIPv4s()
	seen := map[string]bool{}
	for _, ip := range ips {
		v4 := ip.To4()
		if v4 == nil || !v4.IsPrivate() {
			t.Fatalf("expected private IPv4, got %v", ip)
		}
		k := v4.String()
		if seen[k] {
			t.Fatalf("duplicate IP returned: %s", k)
		}
		seen[k] = true
	}
}

func TestHTTPPingFallbackDiscovery(t *testing.T) {
	var serverPort int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/ping" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(model.PingResponse{
			DeviceID:    "dev-http-only",
			DeviceName:  "HTTP-Only-PC",
			Platform:    "windows",
			AppVersion:  "4.0.63",
			HTTPPort:    serverPort,
			PairingOpen: true,
		})
	}))
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	serverPort, err = strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	var streamed []model.DiscoveredHost
	tracker := newHostTracker(func(h model.DiscoveredHost) {
		streamed = append(streamed, h)
	})
	scanHTTPTargets(context.Background(), []httpTarget{{scheme: "http", host: host, port: serverPort}}, tracker)
	got := tracker.list()
	if len(got) != 1 || len(streamed) != 1 {
		t.Fatalf("expected 1 host (got=%d, streamed=%d)", len(got), len(streamed))
	}
	if got[0].DeviceID != "dev-http-only" || got[0].DeviceName != "HTTP-Only-PC" || !got[0].PairingOpen {
		t.Fatalf("unexpected discovered host: %+v", got[0])
	}
	if got[0].Host != addr {
		t.Fatalf("expected host %s, got %s", addr, got[0].Host)
	}
}
