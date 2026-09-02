package environments

import (
	"encoding/hex"
	"strings"
)

// Crockford Base32 (lowercase) of a 128-bit UUID: 26 chars, no hyphens.
// DNS labels stay one token under *.environments.{domain}.
const crockfordAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// RouteHostLabel is the public DNS label for an endpoint id (UUID in DB).
func RouteHostLabel(routeID string) string {
	id := strings.TrimSpace(routeID)
	b, ok := uuid16(id)
	if !ok {
		return id
	}
	return encodeCrockford128(b)
}

func uuid16(id string) ([16]byte, bool) {
	var out [16]byte
	s := strings.ReplaceAll(id, "-", "")
	if len(s) != 32 {
		return out, false
	}
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) != 16 {
		return out, false
	}
	copy(out[:], raw)
	return out, true
}

func formatUUID16(b [16]byte) string {
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func encodeCrockford128(src [16]byte) string {
	var buf uint64
	var bits uint
	out := make([]byte, 0, 26)
	for _, c := range src {
		buf = (buf << 8) | uint64(c)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out = append(out, crockfordAlphabet[(buf>>bits)&31])
		}
	}
	if bits > 0 {
		out = append(out, crockfordAlphabet[(buf<<(5-bits))&31])
	}
	return string(out)
}

func decodeCrockford128(label string) ([16]byte, bool) {
	var out [16]byte
	s := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(label), "-", ""))
	if len(s) != 26 {
		return out, false
	}
	var buf uint64
	var bits uint
	dst := make([]byte, 0, 16)
	for i := 0; i < len(s); i++ {
		v, ok := crockfordDigit(s[i])
		if !ok {
			return out, false
		}
		buf = (buf << 5) | uint64(v)
		bits += 5
		for bits >= 8 {
			bits -= 8
			dst = append(dst, byte(buf>>bits))
			buf &= (1 << bits) - 1
		}
	}
	if len(dst) < 16 {
		return out, false
	}
	copy(out[:], dst[:16])
	return out, true
}

func crockfordDigit(c byte) (byte, bool) {
	switch c {
	case 'o':
		c = '0'
	case 'i', 'l':
		c = '1'
	}
	idx := strings.IndexByte(crockfordAlphabet, c)
	if idx < 0 {
		return 0, false
	}
	return byte(idx), true
}

// parseRouteHostLabel maps a public host label back to the endpoint UUID.
func parseRouteHostLabel(label string) (string, bool) {
	label = strings.TrimSpace(label)
	if environmentHostUUID.MatchString(label) {
		return strings.ToLower(label), true
	}
	b, ok := decodeCrockford128(label)
	if !ok {
		return "", false
	}
	return formatUUID16(b), true
}
