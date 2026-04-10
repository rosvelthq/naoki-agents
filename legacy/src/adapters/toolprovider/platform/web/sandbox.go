package web

import (
	"net"
	"net/url"
	"strings"
)

// isPrivateIP returns true if the given IP is in a private or loopback range.
func isPrivateIP(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		return ip4[0] == 127 ||
			ip4[0] == 10 ||
			(ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31) ||
			(ip4[0] == 192 && ip4[1] == 168)
	}
	if len(ip) == net.IPv6len {
		return ip[0] == 0 && ip[1] == 0 && ip[2] == 0 && ip[3] == 0 &&
			ip[4] == 0 && ip[5] == 0 && ip[6] == 0 && ip[7] == 0 &&
			ip[8] == 0 && ip[9] == 0 && ip[10] == 0 && (ip[11] == 0 || ip[11] == 1) && ip[12] == 0 && ip[13] == 0 && ip[14] == 0 && ip[15] == 1 ||
			(ip[0]&0xfe == 0xfc) // fc00::/7
	}
	return false
}

// hostIsInternal returns true if the host part of rawURL is localhost or
// resolves to a private IP. If resolution fails, we treat as internal (fail closed).
func hostIsInternal(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	host := u.Hostname()
	if host == "" {
		return true
	}
	host = strings.Trim(host, "[]")
	if strings.ToLower(host) == "localhost" {
		return true
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return true
	}
	for _, ip := range ips {
		if isPrivateIP(ip) {
			return true
		}
	}
	return false
}
