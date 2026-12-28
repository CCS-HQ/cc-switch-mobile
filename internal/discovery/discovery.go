package discovery

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ccswitch-mobile/internal/model"
)

const (
	DiscoverMagic = "CCSWITCH_DISCOVER_V1"
	ReplyMagic    = "CCSWITCH_HERE_V1"
	DefaultPort   = 15722
)

type discoveryReply struct {
	Magic       string `json:"magic"`
	DeviceID    string `json:"deviceId"`
	DeviceName  string `json:"deviceName"`
	Platform    string `json:"platform"`
	AppVersion  string `json:"appVersion"`
	HTTPPort    int    `json:"httpPort"`
	PairingOpen bool   `json:"pairingOpen"`
}

// ParsePairingURI parses a `ccswitch-mobile://pair?...` DeepLink/QR payload,
// or accepts a plain `ip:port` / `http://ip:port` address.
func ParsePairingURI(raw string) (model.PairingInvite, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return model.PairingInvite{}, errors.New("empty pairing link")
	}

	if strings.HasPrefix(strings.ToLower(s), "ccswitch-mobile://") {
		u, err := url.Parse(s)
		if err != nil {
			return model.PairingInvite{}, fmt.Errorf("invalid pairing URI: %w", err)
		}
		if !((u.Host == "pair" && (u.Path == "" || u.Path == "/")) || (u.Host == "" && u.Path == "/pair")) {
			return model.PairingInvite{}, fmt.Errorf("unsupported pairing link host %q", u.Host)
		}
		q := u.Query()
		hostsRaw := strings.Split(q.Get("hosts"), ",")
		var hosts []string
		for _, h := range hostsRaw {
			h = strings.TrimSpace(h)
			if h != "" {
				host, err := normalizeHost(h)
				if err != nil {
					return model.PairingInvite{}, err
				}
				hosts = append(hosts, host)
			}
		}
		pin := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, q.Get("pin"))
		var directCands []string
		for _, dc := range strings.Split(q.Get("dc"), ",") {
			dc = strings.TrimSpace(dc)
			if dc == "" {
				continue
			}
			host, portStr, err := net.SplitHostPort(dc)
			if err != nil {
				continue
			}
			if net.ParseIP(host) == nil {
				continue
			}
			p, err := strconv.Atoi(portStr)
			if err != nil || p < 1 || p > 65535 {
				continue
			}
			directCands = append(directCands, net.JoinHostPort(host, portStr))
		}
		var inviteKey []byte
		if pk := strings.TrimSpace(q.Get("pk")); pk != "" {
			if raw, err := base64.RawURLEncoding.DecodeString(pk); err == nil && (len(raw) == 16 || len(raw) == 32) {
				inviteKey = raw
			} else if raw, err := hex.DecodeString(pk); err == nil && (len(raw) == 16 || len(raw) == 32) {
				inviteKey = raw
			} else {
				return model.PairingInvite{}, errors.New("invalid pairing P2P invite key")
			}
		}
		var tsHost string
		if ts := strings.TrimSpace(q.Get("ts")); ts != "" {
			h, err := normalizeHost(ts)
			if err != nil {
				return model.PairingInvite{}, err
			}
			tsHost = h
		}
		hasP2P := len(inviteKey) > 0
		if len(hosts) == 0 && !hasP2P && tsHost == "" {
			return model.PairingInvite{}, errors.New("pairing URI has no host addresses")
		}
		return model.PairingInvite{
			DeviceID:      strings.TrimSpace(q.Get("id")),
			DeviceName:    strings.TrimSpace(q.Get("name")),
			Hosts:         hosts,
			PIN:           pin,
			DirectCands:   directCands,
			P2PInviteKey:  inviteKey,
			TailscaleHost: tsHost,
		}, nil
	}

	// Plain URL or ip:port fallback for manual entry.
	host, err := normalizeHost(s)
	if err != nil {
		return model.PairingInvite{}, err
	}
	return model.PairingInvite{Hosts: []string{host}}, nil
}

func normalizeHost(h string) (string, error) {
	invalid := errors.New("invalid host address")
	if net.ParseIP(h) != nil {
		return net.JoinHostPort(h, strconv.Itoa(DefaultPort)), nil
	}
	if !strings.Contains(h, "://") {
		h = "http://" + h
	}
	u, err := url.Parse(h)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") {
		return "", invalid
	}
	port := u.Port()
	if port == "" {
		port = strconv.Itoa(DefaultPort)
	} else if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", invalid
	}
	addr := net.JoinHostPort(u.Hostname(), port)
	if u.Scheme == "https" {
		return "https://" + addr, nil
	}
	return addr, nil
}

// ScanLAN broadcasts CCSWITCH_DISCOVER_V1 over UDP and sweeps local private /24
// subnets over HTTP /api/v1/ping (as a fallback when UDP broadcast or net.Interfaces fails).
func ScanLAN(ctx context.Context, ports []int) ([]model.DiscoveredHost, error) {
	return ScanLANStream(ctx, ports, nil, nil)
}

// ScanLANStream discovers cc-switch desktops using dual-track paced UDP and
// concurrent HTTP /api/v1/ping sweeps, invoking onFound immediately whenever a
// host is discovered or upgraded from loopback to a LAN address.
func ScanLANStream(
	ctx context.Context,
	ports []int,
	hintHosts []string,
	onFound func(model.DiscoveredHost),
) ([]model.DiscoveredHost, error) {
	if len(ports) == 0 {
		ports = []int{DefaultPort}
	}

	plan := buildScanPlan(ports, hintHosts)
	tracker := newHostTracker(onFound)

	// Overall deadline allows a full /24 HTTP sweep even when a router silently drops SYNs.
	scanCtx, cancel := context.WithTimeout(ctx, 3000*time.Millisecond)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		udpCtx, udpCancel := context.WithTimeout(scanCtx, 1600*time.Millisecond)
		defer udpCancel()
		scanUDPTargets(udpCtx, plan.udpHigh, plan.udpSweep, tracker)
	}()
	go func() {
		defer wg.Done()
		scanHTTPTargets(scanCtx, plan.httpTargets, tracker)
	}()
	wg.Wait()

	return tracker.list(), nil
}

// ScanAddr sends a direct UDP discovery probe to a specific address (used by tests).
func ScanAddr(ctx context.Context, addr *net.UDPAddr) ([]model.DiscoveredHost, error) {
	tracker := newHostTracker(nil)
	udpCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	scanUDPTargets(udpCtx, []*net.UDPAddr{addr}, nil, tracker)
	return tracker.list(), nil
}

type hostTracker struct {
	mu      sync.Mutex
	found   map[string]model.DiscoveredHost
	onFound func(model.DiscoveredHost)
}

func newHostTracker(onFound func(model.DiscoveredHost)) *hostTracker {
	return &hostTracker{
		found:   make(map[string]model.DiscoveredHost),
		onFound: onFound,
	}
}

func (t *hostTracker) record(h model.DiscoveredHost) {
	if h.DeviceID == "" {
		return
	}
	var emit bool
	t.mu.Lock()
	prev, exists := t.found[h.DeviceID]
	if !exists || (!strings.HasPrefix(h.Host, "127.") && strings.HasPrefix(prev.Host, "127.")) {
		t.found[h.DeviceID] = h
		emit = t.onFound != nil
	}
	t.mu.Unlock()
	if emit {
		t.onFound(h)
	}
}

func (t *hostTracker) list() []model.DiscoveredHost {
	t.mu.Lock()
	out := make([]model.DiscoveredHost, 0, len(t.found))
	for _, h := range t.found {
		out = append(out, h)
	}
	t.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].DeviceName != out[j].DeviceName {
			return out[i].DeviceName < out[j].DeviceName
		}
		return out[i].Host < out[j].Host
	})
	return out
}

func scanUDPTargets(ctx context.Context, high, sweep []*net.UDPAddr, tracker *hostTracker) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return
	}
	defer conn.Close()

	sentAt := time.Now()
	payload := []byte(DiscoverMagic)

	sendPaced := func(list []*net.UDPAddr) {
		const batchSize = 32
		for i, t := range list {
			if ctx.Err() != nil {
				return
			}
			_, _ = conn.WriteToUDP(payload, t)
			if (i+1)%batchSize == 0 && i+1 < len(list) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(4 * time.Millisecond):
				}
			}
		}
	}

	go func() {
		sendPaced(high)
		sendPaced(sweep)
		select {
		case <-ctx.Done():
			return
		case <-time.After(220 * time.Millisecond):
			sendPaced(high)
		}
	}()

	buf := make([]byte, 1024)
	for {
		deadline, ok := ctx.Deadline()
		if !ok {
			deadline = time.Now().Add(time.Second)
		}
		_ = conn.SetReadDeadline(deadline)
		n, peer, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				break
			}
			if ctx.Err() != nil {
				break
			}
			continue
		}
		var reply discoveryReply
		if err := json.Unmarshal(buf[:n], &reply); err != nil {
			continue
		}
		if reply.Magic != ReplyMagic || reply.DeviceID == "" {
			continue
		}
		port := reply.HTTPPort
		if port <= 0 {
			port = peer.Port
		}
		hostStr := net.JoinHostPort(peer.IP.String(), strconv.Itoa(port))
		latency := time.Since(sentAt).Milliseconds()
		if latency < 1 {
			latency = 1
		}
		tracker.record(model.DiscoveredHost{
			DeviceID:    reply.DeviceID,
			DeviceName:  reply.DeviceName,
			Platform:    reply.Platform,
			AppVersion:  reply.AppVersion,
			Host:        hostStr,
			HTTPPort:    port,
			PairingOpen: reply.PairingOpen,
			LatencyMs:   latency,
		})
	}
}

type httpTarget struct {
	scheme string
	host   string
	port   int
}

func (t httpTarget) addr() string {
	return net.JoinHostPort(t.host, strconv.Itoa(t.port))
}

func scanHTTPTargets(ctx context.Context, targets []httpTarget, tracker *hostTracker) {
	if len(targets) == 0 || ctx.Err() != nil {
		return
	}
	tr := &http.Transport{
		Proxy:               nil, // never route LAN discovery through system/VPN proxy
		DialContext:         (&net.Dialer{Timeout: 350 * time.Millisecond}).DialContext,
		DisableKeepAlives:   true,
		MaxIdleConnsPerHost: 1,
	}
	defer tr.CloseIdleConnections()

	httpClient := &http.Client{
		Transport: tr,
		Timeout:   650 * time.Millisecond,
	}

	const maxWorkers = 48
	workers := maxWorkers
	if len(targets) < workers {
		workers = len(targets)
	}
	jobs := make(chan httpTarget, len(targets))
	for _, tgt := range targets {
		jobs <- tgt
	}
	close(jobs)

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for tgt := range jobs {
				if ctx.Err() != nil {
					return
				}
				probeHTTPPing(ctx, httpClient, tgt, tracker)
			}
		}()
	}
	wg.Wait()
}

func probeHTTPPing(ctx context.Context, httpClient *http.Client, tgt httpTarget, tracker *hostTracker) {
	scheme := tgt.scheme
	if scheme == "" {
		scheme = "http"
	}
	addr := tgt.addr()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+"://"+addr+"/api/v1/ping", nil)
	if err != nil {
		return
	}
	started := time.Now()
	resp, err := httpClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return
	}
	var ping model.PingResponse
	if err := json.Unmarshal(body, &ping); err != nil || ping.DeviceID == "" {
		return
	}
	port := ping.HTTPPort
	if port <= 0 {
		port = tgt.port
	}
	hostStr := net.JoinHostPort(tgt.host, strconv.Itoa(port))
	if scheme == "https" {
		hostStr = "https://" + hostStr
	}
	latency := time.Since(started).Milliseconds()
	if latency < 1 {
		latency = 1
	}
	tracker.record(model.DiscoveredHost{
		DeviceID:    ping.DeviceID,
		DeviceName:  ping.DeviceName,
		Platform:    ping.Platform,
		AppVersion:  ping.AppVersion,
		Host:        hostStr,
		HTTPPort:    port,
		PairingOpen: ping.PairingOpen,
		LatencyMs:   latency,
	})
}

type scanPlan struct {
	udpHigh     []*net.UDPAddr
	udpSweep    []*net.UDPAddr
	httpTargets []httpTarget
}

func parseHintTarget(raw string, defaultPort int) (httpTarget, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return httpTarget{}, false
	}
	scheme := "http"
	if strings.HasPrefix(strings.ToLower(s), "https://") {
		scheme = "https"
	} else if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return httpTarget{}, false
	}
	port := defaultPort
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return httpTarget{}, false
		}
		port = n
	}
	return httpTarget{scheme: scheme, host: u.Hostname(), port: port}, true
}

func detectLocalPrivateIPv4s() []net.IP {
	seen := map[string]bool{}
	var out []net.IP
	add := func(ip net.IP) {
		v4 := ip.To4()
		if v4 == nil || !v4.IsPrivate() {
			return
		}
		key := v4.String()
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, append(net.IP(nil), v4...))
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
				if ipNet, ok := a.(*net.IPNet); ok {
					add(ipNet.IP)
				}
			}
		}
	}

	// Fallback for Android 11+ (API 30+), where net.Interfaces() fails with SELinux
	// netlinkrib permission denied. UDP dial does not transmit packets.
	probeTargets := []string{
		"192.0.2.1:9",
		"192.168.1.1:9",
		"192.168.0.1:9",
		"192.168.31.1:9",
		"192.168.50.1:9",
		"192.168.2.1:9",
		"192.168.3.1:9",
		"192.168.10.1:9",
		"192.168.100.1:9",
		"10.0.0.1:9",
		"172.16.0.1:9",
	}
	for _, target := range probeTargets {
		conn, err := net.Dial("udp4", target)
		if err != nil {
			continue
		}
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			add(addr.IP)
		}
		_ = conn.Close()
	}

	return out
}

func buildScanPlan(ports []int, hintHosts []string) scanPlan {
	var plan scanPlan
	seenUDP := map[string]bool{}
	seenHTTP := map[string]bool{}
	seenSubnets := map[string]bool{}
	ownIPs := map[string]bool{}

	addUDP := func(list *[]*net.UDPAddr, ip net.IP, port int) {
		v4 := ip.To4()
		if v4 == nil {
			return
		}
		key := fmt.Sprintf("%s:%d", v4.String(), port)
		if seenUDP[key] {
			return
		}
		seenUDP[key] = true
		*list = append(*list, &net.UDPAddr{IP: append(net.IP(nil), v4...), Port: port})
	}
	addHTTP := func(tgt httpTarget) {
		key := tgt.scheme + "://" + tgt.addr()
		if seenHTTP[key] {
			return
		}
		seenHTTP[key] = true
		plan.httpTargets = append(plan.httpTargets, tgt)
	}

	// Queue known hint hosts first for fastest reconnection / discovery.
	defaultPort := ports[0]
	var hintSubnets []net.IP
	for _, raw := range hintHosts {
		tgt, ok := parseHintTarget(raw, defaultPort)
		if !ok {
			continue
		}
		addHTTP(tgt)
		if ip := net.ParseIP(tgt.host); ip != nil {
			if v4 := ip.To4(); v4 != nil {
				addUDP(&plan.udpHigh, v4, tgt.port)
				if v4.IsPrivate() {
					hintSubnets = append(hintSubnets, v4)
				}
			}
		}
	}

	for _, port := range ports {
		addUDP(&plan.udpHigh, net.IPv4(127, 0, 0, 1), port)
		addUDP(&plan.udpHigh, net.IPv4bcast, port)
		addHTTP(httpTarget{scheme: "http", host: "127.0.0.1", port: port})
	}

	localIPs := detectLocalPrivateIPv4s()
	for _, v4 := range localIPs {
		ownIPs[v4.String()] = true
	}

	// Collect /24 subnets from actual interface masks (when readable) plus detected private IPs & hints.
	addSubnet24 := func(v4 net.IP, bcast net.IP) {
		key := fmt.Sprintf("%d.%d.%d", v4[0], v4[1], v4[2])
		if seenSubnets[key] {
			return
		}
		seenSubnets[key] = true
		if bcast == nil {
			bcast = net.IPv4(v4[0], v4[1], v4[2], 255)
		}
		for _, port := range ports {
			addUDP(&plan.udpHigh, bcast, port)
			for last := 1; last <= 254; last++ {
				ip := net.IPv4(v4[0], v4[1], v4[2], byte(last))
				if ownIPs[ip.String()] {
					continue
				}
				addUDP(&plan.udpSweep, ip, port)
				addHTTP(httpTarget{scheme: "http", host: ip.String(), port: port})
			}
		}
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
				if v4 == nil || !v4.IsPrivate() {
					continue
				}
				ones, bits := ipNet.Mask.Size()
				if bits != 32 {
					continue
				}
				bcast := make(net.IP, 4)
				for i := 0; i < 4; i++ {
					bcast[i] = v4[i] | ^ipNet.Mask[i]
				}
				for _, port := range ports {
					addUDP(&plan.udpHigh, bcast, port)
				}
				if ones >= 24 && ones < 32 {
					addSubnet24(v4, bcast)
				}
			}
		}
	}

	for _, v4 := range localIPs {
		addSubnet24(v4, nil)
	}
	for _, v4 := range hintSubnets {
		addSubnet24(v4, nil)
	}

	return plan
}
