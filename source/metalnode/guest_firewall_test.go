package main

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"syscall"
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

func TestGuestFirewallInstallersSerialize(t *testing.T) {
	ownersSandbox(t)
	t.Setenv("NAOKI_METALNODE_DISABLE_GUEST_FIREWALL", "0")
	input, _, _ := instanceFirewallNames()
	key := "guest-firewall:" + input
	// This independently opened flock represents another node's installer;
	// it deliberately bypasses this process's guestFirewallMu.
	first, err := lockGuestFirewall(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseNetworkLocks(first)
	oldTry, oldRestore := tryGuestFirewallLock, guestFirewallRestore
	t.Cleanup(func() { tryGuestFirewallLock, guestFirewallRestore = oldTry, oldRestore })
	contended := make(chan struct{})
	var once sync.Once
	tryGuestFirewallLock = func(keys ...string) ([]*os.File, error) {
		locks, err := lockHostNetwork(keys...)
		if errors.Is(err, syscall.EWOULDBLOCK) {
			once.Do(func() { close(contended) })
		}
		return locks, err
	}
	restored := make(chan struct{}, 1)
	guestFirewallRestore = func(context.Context, string, [][]string) error { restored <- struct{}{}; return nil }
	done := make(chan error, 1)
	go func() { done <- ensureGuestFirewall(context.Background(), true) }()
	select {
	case <-contended:
	case err := <-done:
		t.Fatalf("installer returned before contention: %v", err)
	}
	select {
	case <-restored:
		t.Fatal("overlapping installer transactions")
	default:
	}
	releaseNetworkLocks(first)
	if err := ownersResult(t, done); err != nil {
		t.Fatalf("second installer failed rather than waiting: %v", err)
	}
	select {
	case <-restored:
	default:
		t.Fatal("second installer did not publish its transaction")
	}
}

func TestGuestFirewallInstallerWaitHonorsCancellation(t *testing.T) {
	key := "guest-firewall:cancellation-test"
	first, err := lockHostNetwork(key)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseNetworkLocks(first)
	oldTry := tryGuestFirewallLock
	t.Cleanup(func() { tryGuestFirewallLock = oldTry })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tryGuestFirewallLock = func(keys ...string) ([]*os.File, error) {
		locks, err := lockHostNetwork(keys...)
		if errors.Is(err, syscall.EWOULDBLOCK) {
			cancel()
		}
		return locks, err
	}
	if locks, err := lockGuestFirewall(ctx, key); !errors.Is(err, context.Canceled) || len(locks) != 0 {
		releaseNetworkLocks(locks)
		t.Fatalf("canceled installer: locks=%v err=%v", locks, err)
	}
	// Lifetime leases remain fail-fast while the installer owner is alive.
	if locks, err := lockHostNetwork(key); !errors.Is(err, syscall.EWOULDBLOCK) || len(locks) != 0 {
		releaseNetworkLocks(locks)
		t.Fatalf("lifetime lease unexpectedly waited/acquired: locks=%v err=%v", locks, err)
	}
}
