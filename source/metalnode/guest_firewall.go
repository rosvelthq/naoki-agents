package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
)

// Guests reach the internet and nothing else on the host. From a project
// bridge the host answers DNS and flows it started itself; SSH, ICMP and every
// other host port (including other bridges' gateways) are dropped, and nothing
// is forwarded to another project's bridge or to the tailnet.
const (
	guestInputChain   = "NAOKI-GUEST-IN"
	guestForwardChain = "NAOKI-GUEST-FWD"
	guestBridges      = "br-n+"
	tailnetInterface  = "tailscale0"
)

var guestFirewallMu sync.Mutex
var guestFirewallRestore = restoreIPTables
var tryGuestFirewallLock = lockHostNetwork

func guestFirewallDisabled() bool {
	return os.Getenv("NAOKI_METALNODE_DISABLE_GUEST_FIREWALL") == "1"
}

// guestFirewallChains returns each chain's rules in order, without the
// `-A <chain>` prefix.
func guestFirewallChains() map[string][][]string {
	guestInputChain, guestForwardChain, guestBridges := instanceFirewallNames()
	rules := map[string][][]string{
		guestInputChain: {
			{"-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT"},
			{"-p", "udp", "--dport", "53", "-j", "ACCEPT"},
			{"-p", "tcp", "--dport", "53", "-j", "ACCEPT"},
			{"-j", "DROP"},
		},
		guestForwardChain: {
			// Same-bridge frames only reach iptables when br_netfilter is
			// loaded; they stay inside the project.
			{"-m", "physdev", "--physdev-is-bridged", "-j", "RETURN"},
			{"-o", guestBridges, "-j", "DROP"},
			{"-o", tailnetInterface, "-j", "DROP"},
		},
	}
	if instance != "" {
		// Keep the default instance's guests out of reach explicitly instead
		// of relying on the host's FORWARD policy. The default instance cannot
		// name every peer, so a named instance guards that direction itself.
		rules[guestForwardChain] = append(rules[guestForwardChain], []string{"-o", "br-n+", "-j", "DROP"})
	}
	return rules
}

// guestFirewallJumps names the built-in chains that must send bridge traffic
// to ours first. Docker's FORWARD jumps run before anything appended to
// FORWARD, so DOCKER-USER gets the jump too when it exists.
func guestFirewallJumps(dockerUser bool) [][2]string {
	guestInputChain, guestForwardChain, _ := instanceFirewallNames()
	jumps := [][2]string{{"INPUT", guestInputChain}, {"FORWARD", guestForwardChain}}
	if dockerUser {
		jumps = append(jumps, [2]string{"DOCKER-USER", guestForwardChain})
	}
	return jumps
}

// ensureGuestFirewall makes the guest chains match guestFirewallChains and
// puts their jumps at the head of the built-in chains. reset rebuilds the
// chains (startup); otherwise a chain that already exists is trusted and only
// the jumps are checked (cheap enough for every new bridge).
func ensureGuestFirewall(ctx context.Context, reset bool) error {
	if guestFirewallDisabled() {
		return nil
	}
	guestFirewallMu.Lock()
	defer guestFirewallMu.Unlock()
	input, _, _ := instanceFirewallNames()
	locks, err := lockGuestFirewall(ctx, "guest-firewall:"+input)
	if err != nil {
		return err
	}
	defer releaseNetworkLocks(locks)
	// The installer owns publication of complete policies. Packet readers see
	// either the old rules or this entire filter transaction, including jumps.
	var transaction [][]string
	for chain, rules := range guestFirewallChains() {
		exists := iptablesChainExists(ctx, chain)
		if exists && !reset {
			continue
		}
		if exists {
			transaction = append(transaction, []string{"-F", chain})
		} else {
			transaction = append(transaction, []string{":" + chain, "-", "[0:0]"})
		}
		for _, rule := range rules {
			transaction = append(transaction, append([]string{"-A", chain}, rule...))
		}
	}
	_, _, bridges := instanceFirewallNames()
	for _, j := range guestFirewallJumps(iptablesChainExists(ctx, "DOCKER-USER")) {
		rule := []string{"-i", bridges, "-j", j[1]}
		if runCmd(ctx, "sudo", append([]string{"iptables", "-C", j[0]}, rule...)...) == nil {
			continue
		}
		transaction = append(transaction, append([]string{"-I", j[0], "1"}, rule...))
	}
	if len(transaction) > 0 {
		if err := guestFirewallRestore(ctx, "filter", transaction); err != nil {
			return fmt.Errorf("guest firewall: %w", err)
		}
	}
	return nil
}

// Installers wait for the preceding transaction instead of failing VM boot.
// Bridge/subnet lifetime leases still use nonblocking exclusive acquisition.
func lockGuestFirewall(ctx context.Context, key string) ([]*os.File, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("wait for guest firewall installer: %w", err)
		}
		locks, err := tryGuestFirewallLock(key)
		if err == nil {
			return locks, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.EINTR) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("wait for guest firewall installer: %w", ctx.Err())
		case <-poll.C:
		}
	}
}
