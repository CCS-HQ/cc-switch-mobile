package p2p

import (
	"bytes"
	"sort"
	"strconv"
	"strings"
)

const (
	maxBencodeBytes = 2048
	maxBencodeDepth = 16
)

// BVal represents a Bencode value (int64, []byte, []BVal, or map[string]BVal).
type BVal interface {
	isBVal()
}

type BInt int64
type BBytes []byte
type BList []BVal
type BDict map[string]BVal

func (BInt) isBVal()   {}
func (BBytes) isBVal() {}
func (BList) isBVal()  {}
func (BDict) isBVal()  {}

func (d BDict) Int(k string) (int64, bool) {
	v, ok := d[k].(BInt)
	return int64(v), ok
}

func (d BDict) Bytes(k string) ([]byte, bool) {
	v, ok := d[k].(BBytes)
	return []byte(v), ok
}

func (d BDict) Dict(k string) (BDict, bool) {
	v, ok := d[k].(BDict)
	return v, ok
}

func (d BDict) List(k string) (BList, bool) {
	v, ok := d[k].(BList)
	return v, ok
}

// BencodeEncode encodes v using strictly sorted raw-byte dictionary keys.
func BencodeEncode(v BVal) []byte {
	var buf bytes.Buffer
	encodeBVal(&buf, v)
	return buf.Bytes()
}

func encodeBVal(buf *bytes.Buffer, v BVal) {
	switch x := v.(type) {
	case BInt:
		buf.WriteByte('i')
		buf.WriteString(strconv.FormatInt(int64(x), 10))
		buf.WriteByte('e')
	case BBytes:
		buf.WriteString(strconv.Itoa(len(x)))
		buf.WriteByte(':')
		buf.Write(x)
	case BList:
		buf.WriteByte('l')
		for _, item := range x {
			encodeBVal(buf, item)
		}
		buf.WriteByte('e')
	case BDict:
		buf.WriteByte('d')
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			buf.WriteString(strconv.Itoa(len(k)))
			buf.WriteByte(':')
			buf.WriteString(k)
			encodeBVal(buf, x[k])
		}
		buf.WriteByte('e')
	}
}

// BencodeDecode decodes a bounded Bencode buffer safely with no panics.
func BencodeDecode(input []byte) (BVal, bool) {
	if len(input) == 0 || len(input) > maxBencodeBytes {
		return nil, false
	}
	v, pos, ok := decodeBValAt(input, 0, 0)
	if !ok || pos != len(input) {
		return nil, false
	}
	return v, true
}

func decodeBValAt(input []byte, pos, depth int) (BVal, int, bool) {
	if depth > maxBencodeDepth || pos >= len(input) {
		return nil, 0, false
	}
	switch b := input[pos]; {
	case b == 'i':
		rel := bytes.IndexByte(input[pos+1:], 'e')
		if rel <= 0 {
			return nil, 0, false
		}
		end := pos + 1 + rel
		raw := string(input[pos+1 : end])
		if raw == "-0" || (len(raw) > 1 && raw[0] == '0') || strings.HasPrefix(raw, "-0") {
			return nil, 0, false
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, 0, false
		}
		return BInt(n), end + 1, true
	case b == 'l':
		cur := pos + 1
		var list BList
		for cur < len(input) && input[cur] != 'e' {
			item, next, ok := decodeBValAt(input, cur, depth+1)
			if !ok {
				return nil, 0, false
			}
			list = append(list, item)
			cur = next
		}
		if cur >= len(input) {
			return nil, 0, false
		}
		return list, cur + 1, true
	case b == 'd':
		cur := pos + 1
		dict := make(BDict)
		for cur < len(input) && input[cur] != 'e' {
			kb, nextK, ok := decodeBBytesAt(input, cur)
			if !ok {
				return nil, 0, false
			}
			v, nextV, ok := decodeBValAt(input, nextK, depth+1)
			if !ok {
				return nil, 0, false
			}
			dict[string(kb)] = v
			cur = nextV
		}
		if cur >= len(input) {
			return nil, 0, false
		}
		return dict, cur + 1, true
	case b >= '0' && b <= '9':
		raw, next, ok := decodeBBytesAt(input, pos)
		if !ok {
			return nil, 0, false
		}
		return BBytes(raw), next, true
	default:
		return nil, 0, false
	}
}

func decodeBBytesAt(input []byte, pos int) ([]byte, int, bool) {
	rel := bytes.IndexByte(input[pos:], ':')
	if rel <= 0 {
		return nil, 0, false
	}
	colon := pos + rel
	lenStr := string(input[pos:colon])
	if len(lenStr) > 1 && lenStr[0] == '0' {
		return nil, 0, false
	}
	n, err := strconv.Atoi(lenStr)
	if err != nil || n < 0 {
		return nil, 0, false
	}
	start := colon + 1
	end := start + n
	if end < start || end > len(input) {
		return nil, 0, false
	}
	cp := make([]byte, n)
	copy(cp, input[start:end])
	return cp, end, true
}
