package p2p

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	stunBindingRequest  uint16 = 0x0001
	stunBindingSuccess  uint16 = 0x0101
	attrMappedAddress   uint16 = 0x0001
	attrXORMappedAddr   uint16 = 0x0020
	attrXORMappedAddr2  uint16 = 0x8020
)

var stunMagicCookie = [4]byte{0x21, 0x12, 0xA4, 0x42}

// DefaultSTUNServers lists public RFC 5389 STUN servers requiring zero VPS setup.
var DefaultSTUNServers = []string{
	"stun.miwifi.com:3478",
	"stun.chat.bilibili.com:3478",
	"stun.qq.com:3478",
	"stun.cloudflare.com:3478",
	"stun.l.google.com:19302",
}

// IsSTUNPacket reports whether buf carries an RFC 5389 STUN header
// (top two bits 00 and magic cookie 0x2112A442).
func IsSTUNPacket(buf []byte) bool {
	return len(buf) >= 20 &&
		(buf[0]&0xc0) == 0 &&
		buf[4] == stunMagicCookie[0] &&
		buf[5] == stunMagicCookie[1] &&
		buf[6] == stunMagicCookie[2] &&
		buf[7] == stunMagicCookie[3]
}

// EncodeBindingRequest builds a 20-byte RFC 5389 Binding Request.
func EncodeBindingRequest(txID [12]byte) [20]byte {
	var out [20]byte
	binary.BigEndian.PutUint16(out[0:2], stunBindingRequest)
	binary.BigEndian.PutUint16(out[2:4], 0)
	copy(out[4:8], stunMagicCookie[:])
	copy(out[8:20], txID[:])
	return out
}

// RandomSTUNTXID generates a 12-byte STUN transaction ID.
func RandomSTUNTXID() [12]byte {
	var tx [12]byte
	_, _ = rand.Read(tx[:])
	return tx
}

// ParseBindingResponse decodes XOR-MAPPED-ADDRESS (preferred) or MAPPED-ADDRESS
// from an RFC 5389 Binding Success Response.
func ParseBindingResponse(buf []byte, expectedTX *[12]byte) (*net.UDPAddr, bool) {
	if !IsSTUNPacket(buf) {
		return nil, false
	}
	if binary.BigEndian.Uint16(buf[0:2]) != stunBindingSuccess {
		return nil, false
	}
	msgLen := int(binary.BigEndian.Uint16(buf[2:4]))
	if 20+msgLen > len(buf) {
		return nil, false
	}
	if expectedTX != nil {
		for i := range 12 {
			if buf[8+i] != expectedTX[i] {
				return nil, false
			}
		}
	}

	cookieU32 := binary.BigEndian.Uint32(stunMagicCookie[:])
	cookieU16 := binary.BigEndian.Uint16(stunMagicCookie[0:2])
	var fallback *net.UDPAddr
	end := 20 + msgLen

	for off := 20; off+4 <= end; {
		attrType := binary.BigEndian.Uint16(buf[off : off+2])
		attrLen := int(binary.BigEndian.Uint16(buf[off+2 : off+4]))
		off += 4
		if off+attrLen > end {
			break
		}
		val := buf[off : off+attrLen]
		off += (attrLen + 3) &^ 3

		switch attrType {
		case attrXORMappedAddr, attrXORMappedAddr2:
			if len(val) < 4 {
				continue
			}
			family := val[1]
			port := int(binary.BigEndian.Uint16(val[2:4]) ^ cookieU16)
			if port == 0 {
				continue
			}
			if family == 0x01 && len(val) >= 8 {
				ip := make(net.IP, 4)
				binary.BigEndian.PutUint32(ip, binary.BigEndian.Uint32(val[4:8])^cookieU32)
				return &net.UDPAddr{IP: ip, Port: port}, true
			}
			if family == 0x02 && len(val) >= 20 {
				var mask [16]byte
				copy(mask[0:4], stunMagicCookie[:])
				copy(mask[4:16], buf[8:20])
				ip := make(net.IP, 16)
				for i := range 16 {
					ip[i] = val[4+i] ^ mask[i]
				}
				return &net.UDPAddr{IP: ip, Port: port}, true
			}
		case attrMappedAddress:
			if len(val) < 4 {
				continue
			}
			family := val[1]
			port := int(binary.BigEndian.Uint16(val[2:4]))
			if port == 0 {
				continue
			}
			if family == 0x01 && len(val) >= 8 {
				ip := make(net.IP, 4)
				copy(ip, val[4:8])
				fallback = &net.UDPAddr{IP: ip, Port: port}
			} else if family == 0x02 && len(val) >= 20 {
				ip := make(net.IP, 16)
				copy(ip, val[4:20])
				fallback = &net.UDPAddr{IP: ip, Port: port}
			}
		}
	}
	if fallback != nil {
		return fallback, true
	}
	return nil, false
}

// ResolveSTUNAddrs resolves up to maxCount distinct IPv4 STUN server addresses.
func ResolveSTUNAddrs(ctx context.Context, servers []string, maxCount int) []*net.UDPAddr {
	if len(servers) == 0 {
		servers = DefaultSTUNServers
	}
	var (
		out     []*net.UDPAddr
		seenIPs = map[string]bool{}
		mu      sync.Mutex
		wg      sync.WaitGroup
	)
	resolver := net.DefaultResolver
	for _, raw := range servers {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if a, err := net.ResolveUDPAddr("udp4", s); err == nil && a.IP != nil && a.Port > 0 && isLoopbackStr(s) {
			mu.Lock()
			if len(out) < maxCount {
				out = append(out, a)
			}
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func(spec string) {
			defer wg.Done()
			host, portStr, err := net.SplitHostPort(spec)
			if err != nil {
				return
			}
			rctx, cancel := context.WithTimeout(ctx, 450*time.Millisecond)
			defer cancel()
			ips, err := resolver.LookupIP(rctx, "ip4", host)
			if err != nil || len(ips) == 0 {
				return
			}
			a, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(ips[0].String(), portStr))
			if err != nil {
				return
			}
			key := ips[0].String()
			mu.Lock()
			if len(out) < maxCount && (ips[0].IsLoopback() || !seenIPs[key]) {
				seenIPs[key] = true
				out = append(out, a)
			}
			mu.Unlock()
		}(s)
	}
	wg.Wait()
	return out
}

func isLoopbackStr(addr string) bool {
	h, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// ProbeSTUN sends RFC 5389 Binding Requests from sock and waits for up to 2 responses
// (forwarding any non-STUN packets to onOtherPacket so !CS1 punching is never disrupted).
func ProbeSTUN(
	ctx context.Context,
	sock *net.UDPConn,
	servers []string,
	onOtherPacket func([]byte, *net.UDPAddr),
) (mapped *net.UDPAddr, isSymmetric bool) {
	addrs := ResolveSTUNAddrs(ctx, servers, 4)
	if len(addrs) == 0 {
		return nil, false
	}
	pending := make(map[string][12]byte, len(addrs))
	for _, a := range addrs {
		tx := RandomSTUNTXID()
		req := EncodeBindingRequest(tx)
		if _, err := sock.WriteToUDP(req[:], a); err == nil {
			pending[a.String()] = tx
		}
	}
	if len(pending) == 0 {
		return nil, false
	}

	deadline := time.Now().Add(650 * time.Millisecond)
	seen := map[string]bool{}
	var results []*net.UDPAddr
	buf := make([]byte, 1500)

	for len(results) < 2 && time.Now().Before(deadline) && ctx.Err() == nil {
		_ = sock.SetReadDeadline(deadline)
		n, from, err := sock.ReadFromUDP(buf)
		if err != nil {
			break
		}
		if !IsSTUNPacket(buf[:n]) {
			if onOtherPacket != nil {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				onOtherPacket(cp, from)
			}
			continue
		}
		fk := from.String()
		if seen[fk] {
			continue
		}
		tx, ok := pending[fk]
		var txPtr *[12]byte
		if ok {
			txPtr = &tx
		}
		if addr, ok := ParseBindingResponse(buf[:n], txPtr); ok {
			seen[fk] = true
			results = append(results, addr)
		}
	}
	_ = sock.SetReadDeadline(time.Time{})
	if len(results) == 0 {
		return nil, false
	}
	first := results[0]
	for _, r := range results[1:] {
		if r.Port != first.Port {
			isSymmetric = true
			break
		}
	}
	return first, isSymmetric
}

// IsGloballyRoutableIPv4 returns true for public unicast IPv4 addresses
// (excluding private, loopback, link-local, RFC 6598 CGNAT, and RFC 2544 fake-IP).
func IsGloballyRoutableIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	if v4.IsPrivate() || v4.IsLoopback() || v4.IsLinkLocalUnicast() ||
		v4.IsLinkLocalMulticast() || v4.IsMulticast() || v4.IsUnspecified() {
		return false
	}
	if v4[0] == 100 && (v4[1]&0xc0) == 64 {
		return false
	}
	if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
		return false
	}
	return true
}

// TestSTUNServer is an in-process RFC 5389 responder used in unit/integration tests.
type TestSTUNServer struct {
	sock       *net.UDPConn
	portOffset int
	done       chan struct{}
}

// NewTestSTUNServer binds addr (e.g. "127.0.0.1:0") and replies XOR-MAPPED-ADDRESS
// with sender port + portOffset.
func NewTestSTUNServer(addr string, portOffset int) (*TestSTUNServer, error) {
	ua, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		return nil, err
	}
	sock, err := net.ListenUDP("udp4", ua)
	if err != nil {
		return nil, err
	}
	s := &TestSTUNServer{
		sock:       sock,
		portOffset: portOffset,
		done:       make(chan struct{}),
	}
	go s.serve()
	return s, nil
}

func (s *TestSTUNServer) Addr() string { return s.sock.LocalAddr().String() }

func (s *TestSTUNServer) Close() error {
	err := s.sock.Close()
	<-s.done
	return err
}

func (s *TestSTUNServer) serve() {
	defer close(s.done)
	buf := make([]byte, 512)
	for {
		n, from, err := s.sock.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if !IsSTUNPacket(buf[:n]) {
			continue
		}
		if binary.BigEndian.Uint16(buf[0:2]) != stunBindingRequest {
			continue
		}
		mapped := &net.UDPAddr{IP: from.IP, Port: (from.Port + s.portOffset) & 0xffff}
		resp := EncodeBindingResponse(buf[8:20], mapped)
		_, _ = s.sock.WriteToUDP(resp, from)
	}
}

// EncodeBindingResponse builds an RFC 5389 Binding Success Response with XOR-MAPPED-ADDRESS.
func EncodeBindingResponse(txID []byte, mapped *net.UDPAddr) []byte {
	cookieU32 := binary.BigEndian.Uint32(stunMagicCookie[:])
	cookieU16 := binary.BigEndian.Uint16(stunMagicCookie[0:2])
	var attr []byte
	if v4 := mapped.IP.To4(); v4 != nil {
		attr = make([]byte, 12)
		binary.BigEndian.PutUint16(attr[0:2], attrXORMappedAddr)
		binary.BigEndian.PutUint16(attr[2:4], 8)
		attr[5] = 0x01
		binary.BigEndian.PutUint16(attr[6:8], uint16(mapped.Port)^cookieU16)
		binary.BigEndian.PutUint32(attr[8:12], binary.BigEndian.Uint32(v4)^cookieU32)
	} else if v6 := mapped.IP.To16(); v6 != nil {
		attr = make([]byte, 24)
		binary.BigEndian.PutUint16(attr[0:2], attrXORMappedAddr)
		binary.BigEndian.PutUint16(attr[2:4], 20)
		attr[5] = 0x02
		binary.BigEndian.PutUint16(attr[6:8], uint16(mapped.Port)^cookieU16)
		var mask [16]byte
		copy(mask[0:4], stunMagicCookie[:])
		copy(mask[4:16], txID[:12])
		for i := range 16 {
			attr[8+i] = v6[i] ^ mask[i]
		}
	}
	out := make([]byte, 20+len(attr))
	binary.BigEndian.PutUint16(out[0:2], stunBindingSuccess)
	binary.BigEndian.PutUint16(out[2:4], uint16(len(attr)))
	copy(out[4:8], stunMagicCookie[:])
	copy(out[8:20], txID[:12])
	copy(out[20:], attr)
	return out
}
