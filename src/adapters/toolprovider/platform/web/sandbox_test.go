package web

import (
	"net"
	"testing"
)

func TestIsPrivateIP_Loopback(t *testing.T) {
	if !isPrivateIP(net.ParseIP("127.0.0.1")) {
		t.Error("127.0.0.1 should be private")
	}
}

func TestIsPrivateIP_PrivateRanges(t *testing.T) {
	for _, ip := range []string{"10.0.0.1", "172.16.0.1", "192.168.1.1"} {
		if !isPrivateIP(net.ParseIP(ip)) {
			t.Errorf("%s should be private", ip)
		}
	}
}

func TestIsPrivateIP_Public(t *testing.T) {
	if isPrivateIP(net.ParseIP("8.8.8.8")) {
		t.Error("8.8.8.8 should not be private")
	}
}

func TestHostIsInternal_Localhost(t *testing.T) {
	if !hostIsInternal("http://localhost:8080/path") {
		t.Error("localhost should be internal")
	}
}

func TestHostIsInternal_EmptyHost(t *testing.T) {
	if !hostIsInternal("not-a-url") {
		t.Error("empty host should be treated as internal")
	}
}
