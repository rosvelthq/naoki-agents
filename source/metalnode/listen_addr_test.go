package main

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"
)

// A node started with no configuration must not be reachable from other hosts:
// its API runs commands and checks no credentials by default.
func TestListenAddrDefaultsToLoopback(t *testing.T) {
	t.Setenv("NAOKI_METALNODE_ADDR", "")
	t.Setenv("NAOKI_NODE_API_AUTH", "")
	if got := listenAddrFromEnv(); !isLoopbackAddr(got) {
		t.Fatalf("default address = %q, want loopback", got)
	}
	// With credentials required, remote callers keep working without an address.
	t.Setenv("NAOKI_NODE_API_AUTH", "required")
	if got := listenAddrFromEnv(); got != ":8090" {
		t.Fatalf("default address with auth required = %q, want :8090", got)
	}
}

func TestListenAddrWarnsWhenExposedWithoutAuth(t *testing.T) {
	for _, tc := range []struct {
		addr, auth string
		warns      bool
	}{
		{":8090", "", true},
		{"0.0.0.0:8090", "off", true},
		{"192.0.2.10:8090", "optional", true},
		{"192.0.2.10:8090", "required", false},
		{"192.0.2.10:8090", "requierd", false},
		{"127.0.0.1:8090", "", false},
		{"[::1]:8090", "", false},
		{"localhost:8090", "", false},
	} {
		t.Run(tc.addr+" "+tc.auth, func(t *testing.T) {
			var out bytes.Buffer
			log.SetOutput(&out)
			defer log.SetOutput(os.Stderr)
			t.Setenv("NAOKI_METALNODE_ADDR", tc.addr)
			t.Setenv("NAOKI_NODE_API_AUTH", tc.auth)
			if got := listenAddrFromEnv(); got != tc.addr {
				t.Fatalf("address = %q, want %q", got, tc.addr)
			}
			if warned := strings.Contains(out.String(), "WARNING"); warned != tc.warns {
				t.Fatalf("warned = %v, want %v: %s", warned, tc.warns, out.String())
			}
		})
	}
}
