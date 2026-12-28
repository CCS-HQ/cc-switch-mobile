package p2p

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

// DefaultBootstrapNodes lists public BitTorrent Mainline DHT bootstrap routers.
var DefaultBootstrapNodes = []string{
	"router.bittorrent.com:6881",
	"router.utorrent.com:6881",
	"dht.transmissionbt.com:6881",
	"dht.libtorrent.org:25401",
}

const (
	dhtKClosest           = 8
	dhtAlpha              = 4
	dhtMaxTableNodes      = 256
	dhtMaxLocalItems      = 256
	dhtMaxPeersPerHash    = 32
	dhtMaxRecordCands     = 8
	dhtRPCTimeout         = 650 * time.Millisecond
	dhtTokenBucketSecs    = 300
	dhtRecordPastSkewSecs = 120
	dhtRecordFutSkewSecs  = 60
)

// EndpointRecord is the AES-256-GCM encrypted payload stored inside BEP-44 `v`.
type EndpointRecord struct {
	EP    string   `json:"ep"`
	Role  string   `json:"role"`
	Cands []string `json:"cands"`
	NAT   string   `json:"nat"`
	TS    int64    `json:"ts"`
}

// SlotCrypto holds derived BEP-44 Ed25519 keys, AEAD key, and BEP-05 infohashes
// matching Desktop `src-tauri/src/lan_companion/dht.rs` byte-for-byte.
type SlotCrypto struct {
	hostPriv       ed25519.PrivateKey
	HostPub        ed25519.PublicKey
	HostTarget     [20]byte
	clientPriv     ed25519.PrivateKey
	ClientPub      ed25519.PublicKey
	ClientTarget   [20]byte
	aeadKey        [32]byte
	HostInfoHash   [20]byte
	ClientInfoHash [20]byte
}

func hmacSHA25632(key, msg []byte) [32]byte {
	m := hmac.New(sha256.New, key)
	m.Write(msg)
	var out [32]byte
	copy(out[:], m.Sum(nil))
	return out
}

func sha120(data []byte) [20]byte {
	return sha1.Sum(data)
}

// NewSlotCrypto derives all Mainline DHT keys and targets from the shared secret K.
func NewSlotCrypto(sharedKey []byte) SlotCrypto {
	hostSeed := hmacSHA25632(sharedKey, []byte("ccswitch-dht-ed25519-host-v1"))
	hostPriv := ed25519.NewKeyFromSeed(hostSeed[:])
	hostPub := hostPriv.Public().(ed25519.PublicKey)

	clientSeed := hmacSHA25632(sharedKey, []byte("ccswitch-dht-ed25519-client-v1"))
	clientPriv := ed25519.NewKeyFromSeed(clientSeed[:])
	clientPub := clientPriv.Public().(ed25519.PublicKey)

	hostIHSeed := hmacSHA25632(sharedKey, []byte("ccswitch-dht-bep5-host-v1"))
	clientIHSeed := hmacSHA25632(sharedKey, []byte("ccswitch-dht-bep5-client-v1"))

	return SlotCrypto{
		hostPriv:       hostPriv,
		HostPub:        hostPub,
		HostTarget:     sha120(hostPub),
		clientPriv:     clientPriv,
		ClientPub:      clientPub,
		ClientTarget:   sha120(clientPub),
		aeadKey:        hmacSHA25632(sharedKey, []byte("ccswitch-dht-aead-v1")),
		HostInfoHash:   sha120(hostIHSeed[:]),
		ClientInfoHash: sha120(clientIHSeed[:]),
	}
}

func (c SlotCrypto) targetForRole(role string) [20]byte {
	if role == "host" {
		return c.HostTarget
	}
	return c.ClientTarget
}

func (c SlotCrypto) pubForRole(role string) ed25519.PublicKey {
	if role == "host" {
		return c.HostPub
	}
	return c.ClientPub
}

func (c SlotCrypto) infoHashForRole(role string) [20]byte {
	if role == "host" {
		return c.HostInfoHash
	}
	return c.ClientInfoHash
}

// BEP44SignPayload builds the canonical BEP-44 signing buffer (no salt):
// `3:seqi<seq>e1:v<len>:<v_bytes>`.
func BEP44SignPayload(seq int64, vBytes []byte) []byte {
	prefix := fmt.Sprintf("3:seqi%de1:v%d:", seq, len(vBytes))
	out := make([]byte, len(prefix)+len(vBytes))
	copy(out, prefix)
	copy(out[len(prefix):], vBytes)
	return out
}

// BEP44VerifySig verifies an Ed25519 signature over a BEP-44 mutable item.
func BEP44VerifySig(pubKey []byte, seq int64, vBytes, sig []byte) bool {
	if len(pubKey) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pubKey), BEP44SignPayload(seq, vBytes), sig)
}

func (c SlotCrypto) signForRole(role string, seq int64, vBytes []byte) []byte {
	priv := c.clientPriv
	if role == "host" {
		priv = c.hostPriv
	}
	return ed25519.Sign(priv, BEP44SignPayload(seq, vBytes))
}

func (c SlotCrypto) SealRecord(role string, rec EndpointRecord) ([]byte, error) {
	if len(rec.Cands) > dhtMaxRecordCands {
		rec.Cands = rec.Cands[:dhtMaxRecordCands]
	}
	pt, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(c.aeadKey[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	sealed := gcm.Seal(nonce[:], nonce[:], pt, []byte(role))
	if len(sealed) > 1000 {
		return nil, fmt.Errorf("BEP-44 record exceeds 1000 bytes (%d)", len(sealed))
	}
	return sealed, nil
}

func (c SlotCrypto) OpenRecord(expectedRole string, vBytes []byte, nowSec int64) (EndpointRecord, bool) {
	if len(vBytes) < 12+16 {
		return EndpointRecord{}, false
	}
	block, err := aes.NewCipher(c.aeadKey[:])
	if err != nil {
		return EndpointRecord{}, false
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return EndpointRecord{}, false
	}
	pt, err := gcm.Open(nil, vBytes[:12], vBytes[12:], []byte(expectedRole))
	if err != nil {
		return EndpointRecord{}, false
	}
	var rec EndpointRecord
	if err := json.Unmarshal(pt, &rec); err != nil {
		return EndpointRecord{}, false
	}
	if rec.Role != expectedRole {
		return EndpointRecord{}, false
	}
	if rec.TS < nowSec-dhtRecordPastSkewSecs || rec.TS > nowSec+dhtRecordFutSkewSecs {
		return EndpointRecord{}, false
	}
	return rec, true
}

// ---------------------------------------------------------------------------
// DHTNode (dedicated S_dht UDP socket + minimal KRPC responder)
// ---------------------------------------------------------------------------

type dhtNodeEntry struct {
	id       [20]byte
	addr     *net.UDPAddr
	lastSeen time.Time
}

type dhtStoredItem struct {
	key       [32]byte
	seq       int64
	sig       [64]byte
	v         []byte
	updatedAt time.Time
}

type dhtPeerEntry struct {
	addr      *net.UDPAddr
	updatedAt time.Time
}

type dhtTargetNode struct {
	addr  *net.UDPAddr
	token []byte
}

// DHTNode runs BitTorrent Mainline DHT KRPC on its own UDP socket S_dht,
// completely separated from S_p2p so Bencode 'd' (0x64) never collides with QUIC.
type DHTNode struct {
	nodeID        [20]byte
	tokenSecret   [32]byte
	allowLoopback bool
	bootstrap     []string
	sock          *net.UDPConn

	mu        sync.Mutex
	pending   map[string]chan BDict
	table     []dhtNodeEntry
	items     map[[20]byte]dhtStoredItem
	peers     map[[20]byte][]dhtPeerEntry
	closed    bool
	closeDone chan struct{}
}

// StartDHTNode binds a dedicated S_dht UDP socket and launches the KRPC reader/responder.
func StartDHTNode(bootstrapNodes []string) (*DHTNode, error) {
	if len(bootstrapNodes) == 0 {
		bootstrapNodes = DefaultBootstrapNodes
	}
	allowLoopback := false
	for _, raw := range bootstrapNodes {
		if isLoopbackStr(strings.TrimSpace(raw)) || strings.HasPrefix(strings.TrimSpace(raw), "localhost:") {
			allowLoopback = true
			break
		}
	}
	bindIP := net.IPv4zero
	if allowLoopback {
		bindIP = net.IPv4(127, 0, 0, 1)
	}
	sock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: bindIP, Port: 0})
	if err != nil {
		return nil, err
	}
	n := &DHTNode{
		allowLoopback: allowLoopback,
		bootstrap:     bootstrapNodes,
		sock:          sock,
		pending:       make(map[string]chan BDict),
		items:         make(map[[20]byte]dhtStoredItem),
		peers:         make(map[[20]byte][]dhtPeerEntry),
		closeDone:     make(chan struct{}),
	}
	_, _ = rand.Read(n.nodeID[:])
	_, _ = rand.Read(n.tokenSecret[:])
	go n.readLoop()
	return n, nil
}

func (n *DHTNode) Addr() string { return n.sock.LocalAddr().String() }

func (n *DHTNode) Close() error {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return nil
	}
	n.closed = true
	n.mu.Unlock()
	err := n.sock.Close()
	<-n.closeDone
	return err
}

func (n *DHTNode) readLoop() {
	defer close(n.closeDone)
	buf := make([]byte, maxBencodeBytes+64)
	for {
		rn, from, err := n.sock.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if rn > maxBencodeBytes {
			continue
		}
		val, ok := BencodeDecode(buf[:rn])
		if !ok {
			continue
		}
		dict, ok := val.(BDict)
		if !ok {
			continue
		}
		y, ok := dict.Bytes("y")
		if !ok {
			continue
		}
		switch string(y) {
		case "r", "e":
			if tx, ok := dict.Bytes("t"); ok {
				n.mu.Lock()
				ch := n.pending[string(tx)]
				delete(n.pending, string(tx))
				n.mu.Unlock()
				if ch != nil {
					select {
					case ch <- dict:
					default:
					}
				}
			}
		case "q":
			n.handleQuery(from, dict)
		}
	}
}

func (n *DHTNode) makeToken(addr *net.UDPAddr, bucket int64) []byte {
	m := hmac.New(sha256.New, n.tokenSecret[:])
	m.Write([]byte(addr.String()))
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(bucket))
	m.Write(b[:])
	return m.Sum(nil)[:8]
}

func (n *DHTNode) verifyToken(addr *net.UDPAddr, tok []byte) bool {
	bucket := time.Now().Unix() / dhtTokenBucketSecs
	if bytes.Equal(tok, n.makeToken(addr, bucket)) {
		return true
	}
	return bucket > 0 && bytes.Equal(tok, n.makeToken(addr, bucket-1))
}

func (n *DHTNode) insertNode(id [20]byte, addr *net.UDPAddr) {
	if id == n.nodeID || addr == nil || addr.IP == nil || addr.Port <= 0 {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for i := range n.table {
		if n.table[i].id == id || sameUDPAddr(n.table[i].addr, addr) {
			n.table[i].id = id
			n.table[i].addr = cloneUDPAddr(addr)
			n.table[i].lastSeen = time.Now()
			return
		}
	}
	if len(n.table) >= dhtMaxTableNodes {
		sort.Slice(n.table, func(i, j int) bool { return n.table[i].lastSeen.Before(n.table[j].lastSeen) })
		n.table = n.table[1:]
	}
	n.table = append(n.table, dhtNodeEntry{id: id, addr: cloneUDPAddr(addr), lastSeen: time.Now()})
}

func xorLess(a, b, target [20]byte) bool {
	for i := range 20 {
		da := a[i] ^ target[i]
		db := b[i] ^ target[i]
		if da != db {
			return da < db
		}
	}
	return false
}

func (n *DHTNode) compactClosest(target [20]byte) []byte {
	n.mu.Lock()
	entries := make([]dhtNodeEntry, len(n.table))
	copy(entries, n.table)
	n.mu.Unlock()
	sort.Slice(entries, func(i, j int) bool { return xorLess(entries[i].id, entries[j].id, target) })
	var out []byte
	for i := 0; i < len(entries) && i < dhtKClosest; i++ {
		v4 := entries[i].addr.IP.To4()
		if v4 == nil {
			continue
		}
		out = append(out, entries[i].id[:]...)
		out = append(out, v4...)
		var pb [2]byte
		binary.BigEndian.PutUint16(pb[:], uint16(entries[i].addr.Port))
		out = append(out, pb[:]...)
	}
	return out
}

func (n *DHTNode) handleQuery(from *net.UDPAddr, msg BDict) {
	tx, ok := msg.Bytes("t")
	if !ok {
		return
	}
	q, ok := msg.Bytes("q")
	if !ok {
		return
	}
	a, ok := msg.Dict("a")
	if !ok {
		return
	}
	if idB, ok := a.Bytes("id"); ok && len(idB) == 20 {
		var id [20]byte
		copy(id[:], idB)
		n.insertNode(id, from)
	}
	tok := n.makeToken(from, time.Now().Unix()/dhtTokenBucketSecs)
	var r BDict
	switch string(q) {
	case "ping":
		r = BDict{"id": BBytes(n.nodeID[:])}
	case "find_node":
		tb, ok := a.Bytes("target")
		if !ok || len(tb) != 20 {
			return
		}
		var target [20]byte
		copy(target[:], tb)
		r = BDict{"id": BBytes(n.nodeID[:]), "nodes": BBytes(n.compactClosest(target))}
	case "get_peers":
		ihB, ok := a.Bytes("info_hash")
		if !ok || len(ihB) != 20 {
			return
		}
		var ih [20]byte
		copy(ih[:], ihB)
		r = BDict{
			"id":    BBytes(n.nodeID[:]),
			"token": BBytes(tok),
			"nodes": BBytes(n.compactClosest(ih)),
		}
		n.mu.Lock()
		var vals BList
		var alive []dhtPeerEntry
		for _, p := range n.peers[ih] {
			if time.Since(p.updatedAt) < 30*time.Minute {
				alive = append(alive, p)
				if v4 := p.addr.IP.To4(); v4 != nil {
					var pb [6]byte
					copy(pb[0:4], v4)
					binary.BigEndian.PutUint16(pb[4:6], uint16(p.addr.Port))
					vals = append(vals, BBytes(pb[:]))
				}
			}
		}
		n.peers[ih] = alive
		n.mu.Unlock()
		if len(vals) > 0 {
			r["values"] = vals
		}
	case "announce_peer":
		ihB, ok1 := a.Bytes("info_hash")
		token, ok2 := a.Bytes("token")
		portRaw, ok3 := a.Int("port")
		if !ok1 || !ok2 || !ok3 || len(ihB) != 20 || !n.verifyToken(from, token) {
			return
		}
		implied, _ := a.Int("implied_port")
		port := int(portRaw)
		if implied != 0 {
			port = from.Port
		} else if port < 1 || port > 65535 {
			return
		}
		var ih [20]byte
		copy(ih[:], ihB)
		pa := &net.UDPAddr{IP: cloneIP(from.IP), Port: port}
		n.mu.Lock()
		if len(n.peers) >= dhtMaxLocalItems {
			for k := range n.peers {
				delete(n.peers, k)
				break
			}
		}
		list := n.peers[ih]
		updated := false
		for i := range list {
			if sameUDPAddr(list[i].addr, pa) {
				list[i].updatedAt = time.Now()
				updated = true
				break
			}
		}
		if !updated {
			if len(list) >= dhtMaxPeersPerHash {
				list = list[1:]
			}
			list = append(list, dhtPeerEntry{addr: pa, updatedAt: time.Now()})
		}
		n.peers[ih] = list
		n.mu.Unlock()
		r = BDict{"id": BBytes(n.nodeID[:])}
	case "get":
		tb, ok := a.Bytes("target")
		if !ok || len(tb) != 20 {
			return
		}
		var target [20]byte
		copy(target[:], tb)
		r = BDict{
			"id":    BBytes(n.nodeID[:]),
			"nodes": BBytes(n.compactClosest(target)),
			"token": BBytes(tok),
		}
		n.mu.Lock()
		it, exists := n.items[target]
		if exists && time.Since(it.updatedAt) < 2*time.Hour {
			r["k"] = BBytes(it.key[:])
			r["seq"] = BInt(it.seq)
			r["sig"] = BBytes(it.sig[:])
			vc := make([]byte, len(it.v))
			copy(vc, it.v)
			r["v"] = BBytes(vc)
		} else if exists {
			delete(n.items, target)
		}
		n.mu.Unlock()
	case "put":
		kB, ok1 := a.Bytes("k")
		seq, ok2 := a.Int("seq")
		sigB, ok3 := a.Bytes("sig")
		vB, ok4 := a.Bytes("v")
		token, ok5 := a.Bytes("token")
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
			return
		}
		if len(kB) != 32 || len(sigB) != 64 || len(vB) > 1000 ||
			!n.verifyToken(from, token) || !BEP44VerifySig(kB, seq, vB, sigB) {
			return
		}
		target := sha120(kB)
		n.mu.Lock()
		if prev, exists := n.items[target]; exists && seq < prev.seq {
			n.mu.Unlock()
			return
		}
		if len(n.items) >= dhtMaxLocalItems {
			for k := range n.items {
				delete(n.items, k)
				break
			}
		}
		var it dhtStoredItem
		copy(it.key[:], kB)
		it.seq = seq
		copy(it.sig[:], sigB)
		it.v = append([]byte(nil), vB...)
		it.updatedAt = time.Now()
		n.items[target] = it
		n.mu.Unlock()
		r = BDict{"id": BBytes(n.nodeID[:])}
	default:
		return
	}
	resp := BencodeEncode(BDict{"t": BBytes(tx), "y": BBytes("r"), "r": r})
	_, _ = n.sock.WriteToUDP(resp, from)
}

func (n *DHTNode) resolveBootstrap(ctx context.Context) []*net.UDPAddr {
	var out []*net.UDPAddr
	for _, raw := range n.bootstrap {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if a, err := net.ResolveUDPAddr("udp4", s); err == nil && a.IP != nil && a.Port > 0 && isLoopbackStr(s) {
			out = append(out, a)
			continue
		}
		host, portStr, err := net.SplitHostPort(s)
		if err != nil {
			continue
		}
		rctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		ips, err := net.DefaultResolver.LookupIP(rctx, "ip4", host)
		cancel()
		if err != nil || len(ips) == 0 {
			continue
		}
		if a, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(ips[0].String(), portStr)); err == nil {
			out = append(out, a)
		}
	}
	return out
}

func (n *DHTNode) seedCandidates(ctx context.Context, target [20]byte) []*net.UDPAddr {
	n.mu.Lock()
	var alive []dhtNodeEntry
	for _, e := range n.table {
		if time.Since(e.lastSeen) < 10*time.Minute {
			alive = append(alive, e)
		}
	}
	n.table = alive
	sort.Slice(alive, func(i, j int) bool { return xorLess(alive[i].id, alive[j].id, target) })
	var out []*net.UDPAddr
	for i := 0; i < len(alive) && i < dhtKClosest; i++ {
		out = append(out, alive[i].addr)
	}
	n.mu.Unlock()
	if len(out) < dhtKClosest {
		for _, b := range n.resolveBootstrap(ctx) {
			found := false
			for _, prev := range out {
				if sameUDPAddr(prev, b) {
					found = true
					break
				}
			}
			if !found {
				out = append(out, b)
			}
		}
	}
	return out
}

func (n *DHTNode) rpcQuery(ctx context.Context, addr *net.UDPAddr, method string, args BDict) (BDict, bool) {
	var tx [2]byte
	_, _ = rand.Read(tx[:])
	txKey := string(tx[:])
	ch := make(chan BDict, 1)
	n.mu.Lock()
	n.pending[txKey] = ch
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		delete(n.pending, txKey)
		n.mu.Unlock()
	}()
	wire := BencodeEncode(BDict{
		"t": BBytes(tx[:]),
		"y": BBytes("q"),
		"q": BBytes(method),
		"a": args,
	})
	if _, err := n.sock.WriteToUDP(wire, addr); err != nil {
		return nil, false
	}
	timer := time.NewTimer(dhtRPCTimeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, false
	case <-timer.C:
		return nil, false
	case resp := <-ch:
		r, ok := resp.Dict("r")
		if !ok {
			return nil, false
		}
		if idB, ok := r.Bytes("id"); ok && len(idB) == 20 {
			var id [20]byte
			copy(id[:], idB)
			n.insertNode(id, addr)
		}
		return r, true
	}
}

func (n *DHTNode) decodeCompactNodes(raw []byte) []dhtNodeEntry {
	if len(raw) == 0 || len(raw)%26 != 0 {
		return nil
	}
	var out []dhtNodeEntry
	for off := 0; off < len(raw); off += 26 {
		var id [20]byte
		copy(id[:], raw[off:off+20])
		ip := net.IPv4(raw[off+20], raw[off+21], raw[off+22], raw[off+23])
		port := int(binary.BigEndian.Uint16(raw[off+24 : off+26]))
		if port == 0 {
			continue
		}
		ok := IsGloballyRoutableIPv4(ip)
		if n.allowLoopback && ip.IsLoopback() {
			ok = true
		}
		if ok {
			out = append(out, dhtNodeEntry{id: id, addr: &net.UDPAddr{IP: ip, Port: port}, lastSeen: time.Now()})
		}
	}
	return out
}

func (n *DHTNode) iterativeBEP44Get(ctx context.Context, target [20]byte) ([]dhtTargetNode, *bep44Item) {
	frontier := n.seedCandidates(ctx, target)
	queried := map[string]bool{}
	var tokenNodes []dhtTargetNode
	var best *bep44Item

	for range 3 {
		if ctx.Err() != nil {
			break
		}
		var batch []*net.UDPAddr
		for _, a := range frontier {
			k := a.String()
			if !queried[k] {
				queried[k] = true
				batch = append(batch, a)
				if len(batch) >= dhtAlpha {
					break
				}
			}
		}
		if len(batch) == 0 {
			break
		}
		type res struct {
			addr *net.UDPAddr
			r    BDict
			ok   bool
		}
		ch := make(chan res, len(batch))
		for _, addr := range batch {
			go func(a *net.UDPAddr) {
				args := BDict{"id": BBytes(n.nodeID[:]), "target": BBytes(target[:])}
				r, ok := n.rpcQuery(ctx, a, "get", args)
				ch <- res{addr: a, r: r, ok: ok}
			}(addr)
		}
		var next []dhtNodeEntry
		for range batch {
			got := <-ch
			if !got.ok {
				continue
			}
			if tok, ok := got.r.Bytes("token"); ok && len(tok) > 0 {
				tokenNodes = append(tokenNodes, dhtTargetNode{addr: got.addr, token: tok})
			}
			seq, ok1 := got.r.Int("seq")
			vB, ok2 := got.r.Bytes("v")
			kB, ok3 := got.r.Bytes("k")
			sigB, ok4 := got.r.Bytes("sig")
			if ok1 && ok2 && ok3 && ok4 {
				if best == nil || seq > best.seq {
					best = &bep44Item{seq: seq, k: kB, sig: sigB, v: vB}
				}
			}
			if nb, ok := got.r.Bytes("nodes"); ok {
				next = append(next, n.decodeCompactNodes(nb)...)
			}
		}
		sort.Slice(next, func(i, j int) bool { return xorLess(next[i].id, next[j].id, target) })
		for _, e := range next {
			n.insertNode(e.id, e.addr)
			if !queried[e.addr.String()] {
				frontier = append(frontier, e.addr)
			}
		}
	}
	if len(tokenNodes) > dhtKClosest {
		tokenNodes = tokenNodes[:dhtKClosest]
	}
	return tokenNodes, best
}

type bep44Item struct {
	seq int64
	k   []byte
	sig []byte
	v   []byte
}

func (n *DHTNode) iterativeBEP5GetPeers(ctx context.Context, infoHash [20]byte) ([]dhtTargetNode, []*net.UDPAddr) {
	frontier := n.seedCandidates(ctx, infoHash)
	queried := map[string]bool{}
	var tokenNodes []dhtTargetNode
	var peers []*net.UDPAddr

	for range 3 {
		if ctx.Err() != nil {
			break
		}
		var batch []*net.UDPAddr
		for _, a := range frontier {
			k := a.String()
			if !queried[k] {
				queried[k] = true
				batch = append(batch, a)
				if len(batch) >= dhtAlpha {
					break
				}
			}
		}
		if len(batch) == 0 {
			break
		}
		type res struct {
			addr *net.UDPAddr
			r    BDict
			ok   bool
		}
		ch := make(chan res, len(batch))
		for _, addr := range batch {
			go func(a *net.UDPAddr) {
				args := BDict{"id": BBytes(n.nodeID[:]), "info_hash": BBytes(infoHash[:])}
				r, ok := n.rpcQuery(ctx, a, "get_peers", args)
				ch <- res{addr: a, r: r, ok: ok}
			}(addr)
		}
		var next []dhtNodeEntry
		for range batch {
			got := <-ch
			if !got.ok {
				continue
			}
			if tok, ok := got.r.Bytes("token"); ok && len(tok) > 0 {
				tokenNodes = append(tokenNodes, dhtTargetNode{addr: got.addr, token: tok})
			}
			if vals, ok := got.r.List("values"); ok {
				for _, item := range vals {
					b, ok := item.(BBytes)
					if !ok || len(b) != 6 {
						continue
					}
					ip := net.IPv4(b[0], b[1], b[2], b[3])
					port := int(binary.BigEndian.Uint16(b[4:6]))
					if port > 0 && !ip.IsUnspecified() {
						pa := &net.UDPAddr{IP: ip, Port: port}
						dup := false
						for _, p := range peers {
							if sameUDPAddr(p, pa) {
								dup = true
								break
							}
						}
						if !dup {
							peers = append(peers, pa)
						}
					}
				}
			}
			if nb, ok := got.r.Bytes("nodes"); ok {
				next = append(next, n.decodeCompactNodes(nb)...)
			}
		}
		sort.Slice(next, func(i, j int) bool { return xorLess(next[i].id, next[j].id, infoHash) })
		for _, e := range next {
			n.insertNode(e.id, e.addr)
			if !queried[e.addr.String()] {
				frontier = append(frontier, e.addr)
			}
		}
	}
	if len(tokenNodes) > dhtKClosest {
		tokenNodes = tokenNodes[:dhtKClosest]
	}
	return tokenNodes, peers
}

// PublishEndpoint publishes an encrypted BEP-44 EndpointRecord and optionally
// announces extV4Port via BEP-05 `announce_peer`.
func (n *DHTNode) PublishEndpoint(
	ctx context.Context,
	crypto SlotCrypto,
	role string,
	rec EndpointRecord,
	extV4Port int,
	seq int64,
) (int, error) {
	vBytes, err := crypto.SealRecord(role, rec)
	if err != nil {
		return 0, err
	}
	pub := crypto.pubForRole(role)
	sig := crypto.signForRole(role, seq, vBytes)
	target := crypto.targetForRole(role)

	pctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	tokenNodes, _ := n.iterativeBEP44Get(pctx, target)
	putCh := make(chan bool, len(tokenNodes))
	for _, tn := range tokenNodes {
		go func(dst dhtTargetNode) {
			args := BDict{
				"id":    BBytes(n.nodeID[:]),
				"k":     BBytes(pub),
				"seq":   BInt(seq),
				"sig":   BBytes(sig),
				"token": BBytes(dst.token),
				"v":     BBytes(vBytes),
			}
			_, ok := n.rpcQuery(pctx, dst.addr, "put", args)
			putCh <- ok
		}(tn)
	}
	putOK := 0
	for range tokenNodes {
		if <-putCh {
			putOK++
		}
	}

	if extV4Port > 0 {
		ih := crypto.infoHashForRole(role)
		bep5Nodes, _ := n.iterativeBEP5GetPeers(pctx, ih)
		annCh := make(chan bool, len(bep5Nodes))
		for _, tn := range bep5Nodes {
			go func(dst dhtTargetNode) {
				args := BDict{
					"id":           BBytes(n.nodeID[:]),
					"implied_port": BInt(0),
					"info_hash":    BBytes(ih[:]),
					"port":         BInt(int64(extV4Port)),
					"token":        BBytes(dst.token),
				}
				_, ok := n.rpcQuery(pctx, dst.addr, "announce_peer", args)
				annCh <- ok
			}(tn)
		}
		for range bep5Nodes {
			if <-annCh {
				putOK++
			}
		}
	}
	return putOK, nil
}

// FindPeerCandidates queries BEP-44 (`peerRole` target) and BEP-05 (`peerRole` infohash)
// and returns verified, decrypted candidate UDP addresses.
func (n *DHTNode) FindPeerCandidates(ctx context.Context, crypto SlotCrypto, peerRole string, hasV6 bool) []*net.UDPAddr {
	target := crypto.targetForRole(peerRole)
	expectedPub := crypto.pubForRole(peerRole)
	ih := crypto.infoHashForRole(peerRole)
	nowSec := time.Now().Unix()

	qctx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()

	var out []*net.UDPAddr
	add := func(a *net.UDPAddr) {
		if a == nil || a.IP == nil || a.Port <= 0 || a.IP.IsUnspecified() {
			return
		}
		if a.IP.To4() == nil && !hasV6 {
			return
		}
		for _, prev := range out {
			if sameUDPAddr(prev, a) {
				return
			}
		}
		out = append(out, a)
	}

	_, item := n.iterativeBEP44Get(qctx, target)
	if item != nil && bytes.Equal(item.k, expectedPub) && BEP44VerifySig(expectedPub, item.seq, item.v, item.sig) {
		if rec, ok := crypto.OpenRecord(peerRole, item.v, nowSec); ok {
			for _, raw := range rec.Cands {
				if a, err := net.ResolveUDPAddr("udp", strings.TrimSpace(raw)); err == nil {
					add(a)
				}
			}
		}
	}

	if len(out) == 0 {
		_, peers := n.iterativeBEP5GetPeers(qctx, ih)
		for _, p := range peers {
			add(p)
		}
	}
	return out
}

func cloneIP(ip net.IP) net.IP {
	if ip == nil {
		return nil
	}
	cp := make(net.IP, len(ip))
	copy(cp, ip)
	return cp
}
