package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestGuestInputChainAllowsOnlyDNSAndRepliesThenDrops(t *testing.T) {
	rules := guestFirewallChains()[guestInputChain]
	if len(rules) == 0 || !reflect.DeepEqual(rules[len(rules)-1], []string{"-j", "DROP"}) {
		t.Fatalf("input chain must end in DROP: %v", rules)
	}
	for _, rule := range rules[:len(rules)-1] {
		joined := strings.Join(rule, " ")
		if !strings.HasSuffix(joined, "-j ACCEPT") {
			t.Fatalf("only ACCEPT rules may precede the DROP: %q", joined)
		}
		if !strings.Contains(joined, "--dport 53") && !strings.Contains(joined, "RELATED,ESTABLISHED") {
			t.Fatalf("guests may reach the host only for DNS or replies: %q", joined)
		}
	}
}

func TestGuestForwardChainDropsOtherBridgesAndTailnet(t *testing.T) {
	want := [][]string{
		{"-m", "physdev", "--physdev-is-bridged", "-j", "RETURN"},
		{"-o", guestBridges, "-j", "DROP"},
		{"-o", tailnetInterface, "-j", "DROP"},
	}
	if got := guestFirewallChains()[guestForwardChain]; !reflect.DeepEqual(got, want) {
		t.Fatalf("forward chain = %v, want %v", got, want)
	}
}

func TestGuestFirewallJumpsCoverDockerUserWhenPresent(t *testing.T) {
	base := [][2]string{{"INPUT", guestInputChain}, {"FORWARD", guestForwardChain}}
	if got := guestFirewallJumps(false); !reflect.DeepEqual(got, base) {
		t.Fatalf("without Docker: %v", got)
	}
	withDocker := append(base, [2]string{"DOCKER-USER", guestForwardChain})
	if got := guestFirewallJumps(true); !reflect.DeepEqual(got, withDocker) {
		t.Fatalf("with Docker: %v", got)
	}
}
