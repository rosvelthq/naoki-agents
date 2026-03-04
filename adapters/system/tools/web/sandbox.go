package web

import (
	"net"
	"net/url"
	"strings"
)

// isPrivateIP returns true if the given IP is in a private or loopback range.
func isPrivateIP(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		// 127.0.0.0/8, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16
		return ip4[0] == 127 ||
			ip4[0] == 10 ||
			(ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31) ||
			(ip4[0] == 192 && ip4[1] == 168)
	}
	// IPv6: ::1, fc00::/7 (ULA)
	if len(ip) == net.IPv6len {
		return ip[0] == 0 && ip[1] == 0 && ip[2] == 0 && ip[3] == 0 &&
			ip[4] == 0 && ip[5] == 0 && ip[6] == 0 && ip[7] == 0 &&
			ip[8] == 0 && ip[9] == 0 && ip[10] == 0 && (ip[11] == 0 || ip[11] == 1) && ip[12] == 0 && ip[13] == 0 && ip[14] == 0 && ip[15] == 1 ||
			(ip[0]&0xfe == 0xfc) // fc00::/7
	}
	return false
}

// hostIsInternal returns true if the host part of rawURL is localhost or resolves to a private IP.
// rawURL must be valid. If resolution fails, we treat as internal to be safe.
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
		return true // fail closed
	}
	for _, ip := range ips {
		if isPrivateIP(ip) {
			return true
		}
	}
	return false
}
