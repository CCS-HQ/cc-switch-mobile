package p2p

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	// WirePrefix starts with '!' (0x21), whose QUIC Fixed Bit (0x40) is 0.
	// This guarantees quic-go routes control datagrams to ReadNonQUICPacket.
	WirePrefix = "!CS1 "

	ALPN              = "ccswitch-p2p/1"
	EKMLabel          = "ccswitch-p2p-auth-v1"
	EKMContext        = "ccswitch-v1"
	QUICErrAuthFailed = 0x50
	MaxDatagramBytes  = 1100
)

var (
	ErrHostOffline  = errors.New("p2p host is offline or unreachable via DHT")
	ErrPunchBlocked = errors.New("p2p UDP hole-punching timed out")
	ErrAuthFailed   = errors.New("p2p mutual EKM authentication failed")
)

// Packet is the JSON payload framed immediately after WirePrefix (`probe`/`ack`/`select`).
type Packet struct {
	Type string `json:"t"`
	TX   string `json:"tx,omitempty"`
	MAC  string `json:"mac,omitempty"`
}

func EncodePacket(pkt Packet) ([]byte, error) {
	body, err := json.Marshal(pkt)
	if err != nil {
		return nil, err
	}
	if len(WirePrefix)+len(body) > MaxDatagramBytes {
		return nil, fmt.Errorf("p2p packet exceeds %d bytes", MaxDatagramBytes)
	}
	out := make([]byte, len(WirePrefix)+len(body))
	copy(out, WirePrefix)
	copy(out[len(WirePrefix):], body)
	return out, nil
}

func DecodePacket(data []byte) (Packet, bool) {
	if len(data) <= len(WirePrefix) || string(data[:len(WirePrefix)]) != WirePrefix {
		return Packet{}, false
	}
	var pkt Packet
	if err := json.Unmarshal(data[len(WirePrefix):], &pkt); err != nil || pkt.Type == "" {
		return Packet{}, false
	}
	return pkt, true
}

func RandomHex8() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// DeriveSlotID derives the 32-hex blinded slot ID from raw key bytes.
func DeriveSlotID(key []byte) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("ccswitch-p2p-slot-v1"))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

// ComputePunchMAC computes the 32-hex truncated HMAC for probe/ack/select packets.
func ComputePunchMAC(key []byte, kind, slot, tx string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(kind))
	m.Write([]byte("|"))
	m.Write([]byte(slot))
	m.Write([]byte("|"))
	m.Write([]byte(tx))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

// VerifyPunchMAC verifies a punch packet MAC in constant time.
func VerifyPunchMAC(key []byte, kind, slot, tx, gotHex string) bool {
	expected := ComputePunchMAC(key, kind, slot, tx)
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(gotHex)))
}

// ComputeEKMProof computes the 32-byte mutual authentication proof bound to TLS 1.3 EKM.
func ComputeEKMProof(key []byte, role string, ekm []byte) [32]byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(role))
	m.Write([]byte("|"))
	m.Write(ekm)
	var out [32]byte
	copy(out[:], m.Sum(nil))
	return out
}
