package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os/exec"
	"slices"
	"strings"
)

// Keep complete listings: boundedCombinedOutput retains only a diagnostic tail.
var egressCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	name, args = rootNetworkCommand(networkEUID(), name, args)
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s %v: %w: %s", name, args, err, out)
	}
	return out, nil
}

// One iptables-restore call deletes a table's stale rules atomically; the
// production node carries thousands of them, at ~10 ms per single delete.
var egressRestore = restoreIPTables

func restoreIPTables(ctx context.Context, table string, rules [][]string) error {
	var in strings.Builder
	fmt.Fprintf(&in, "*%s\n", table)
	for _, rule := range rules {
		in.WriteString(strings.Join(rule, " ") + "\n")
	}
	in.WriteString("COMMIT\n")
	name, args := rootNetworkCommand(networkEUID(), "sudo", []string{"iptables-restore", "--wait", "10", "--noflush"})
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("iptables-restore %s: %w: %s", table, err, out)
	}
	return nil
}

type egressInterface struct {
	Name      string `json:"ifname"`
	Addresses []struct {
		Local     string `json:"local"`
		PrefixLen int    `json:"prefixlen"`
	} `json:"addr_info"`
}

func egressInterfaces(ctx context.Context) ([]egressInterface, error) {
	out, err := egressCommand(ctx, "ip", "-j", "addr", "show")
	if err != nil {
		return nil, err
	}
	var interfaces []egressInterface
	if err := json.Unmarshal(out, &interfaces); err != nil {
		return nil, fmt.Errorf("list egress interfaces: %w", err)
	}
	return interfaces, nil
}

func allocatedSubnet(subnet string) bool {
	for octet := 1; octet <= 250; octet++ {
		if subnet == fmt.Sprintf("%s%d.0/24", subnetPrefix(), octet) {
			return true
		}
	}
	return false
}

func concreteNodeBridge(bridge string) bool {
	return isNodeBridge(bridge) && !strings.ContainsAny(bridge, "+!\"'\\")
}

// Match only the rule forms enableBridgeEgress installs. In particular, never
// delete wildcard bridge rules, other targets, comments, or extra restrictions.
func bridgeEgressRule(table string, args []string) (bridge, subnet string, ok bool) {
	if len(args) < 2 || args[0] != "-A" || slices.ContainsFunc(args, func(arg string) bool {
		return strings.HasPrefix(arg, "br-") && strings.HasSuffix(arg, "+")
	}) {
		return "", "", false
	}
	if table == "nat" {
		if len(args) == 8 && args[1] == "POSTROUTING" && args[2] == "-s" &&
			args[4] == "-o" && args[6] == "-j" && args[7] == "MASQUERADE" && allocatedSubnet(args[3]) {
			return "", args[3], true
		}
		return "", "", false
	}
	if args[1] != "FORWARD" && args[1] != "DOCKER-USER" {
		return "", "", false
	}
	if len(args) == 8 && args[2] == "-i" && args[4] == "-o" &&
		args[6] == "-j" && args[7] == "ACCEPT" && concreteNodeBridge(args[3]) && !strings.Contains(args[5], "+") {
		return args[3], "", true
	}
	if len(args) == 12 && args[2] == "-i" && args[4] == "-o" &&
		args[6] == "-m" && args[7] == "conntrack" && args[8] == "--ctstate" &&
		(args[9] == "RELATED,ESTABLISHED" || args[9] == "ESTABLISHED,RELATED") &&
		args[10] == "-j" && args[11] == "ACCEPT" && concreteNodeBridge(args[5]) && !strings.Contains(args[3], "+") {
		return args[5], "", true
	}
	return "", "", false
}

// Tagged rules retain the generation in the exact deletion expression. A new
// owner's otherwise identical rule cannot satisfy that expression.
func egressRuleIdentity(table string, args []string) (bridge, subnet, generation string, ok bool) {
	for i := 2; i+3 < len(args); i++ {
		if args[i] != "-m" || args[i+1] != "comment" || args[i+2] != "--comment" {
			continue
		}
		tag := strings.Trim(args[i+3], "\"")
		parts := strings.Split(tag, ":")
		if len(parts) != 4 || parts[0] != "naoki-egress" || !concreteNodeBridge(parts[1]) || !allocatedSubnet(parts[2]) || parts[3] == "" {
			return "", "", "", false
		}
		bare := append(slices.Clone(args[:i]), args[i+4:]...)
		b, n, valid := bridgeEgressRule(table, bare)
		if !valid || b != "" && b != parts[1] || n != "" && n != parts[2] {
			return "", "", "", false
		}
		args[i+3] = tag
		return parts[1], parts[2], parts[3], true
	}
	bridge, subnet, ok = bridgeEgressRule(table, args)
	return bridge, subnet, "", ok
}

func missingEgressRule(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "Bad rule (does a matching rule exist in that chain?)") ||
		strings.Contains(err.Error(), "No chain/target/match by that name"))
}

func removeBridgeEgress(ctx context.Context, remove func(bridge, subnet string) bool, generations ...string) (int, error) {
	removed := 0
	var failures []error
	for _, table := range []string{"filter", "nat"} {
		out, err := egressCommand(ctx, "sudo", "iptables", "-t", table, "-S")
		if err != nil {
			failures = append(failures, err)
			continue
		}
		var stale [][]string
		for _, line := range strings.Split(string(out), "\n") {
			args := strings.Fields(line)
			bridge, subnet, generation, ok := egressRuleIdentity(table, args)
			if !ok || len(generations) > 0 && generation != "" && generation != generations[0] || !remove(bridge, subnet) {
				continue
			}
			args[0] = "-D"
			stale = append(stale, args)
		}
		if len(stale) == 0 {
			continue
		}
		if err := egressRestore(ctx, table, stale); err == nil {
			removed += len(stale)
			continue
		} else {
			log.Printf("egress cleanup: batch delete in %s failed, deleting one by one: %v", table, err)
		}
		for _, args := range stale {
			_, err := egressCommand(ctx, "sudo", append([]string{"iptables", "-t", table}, args...)...)
			if err == nil {
				removed++
			} else if !missingEgressRule(err) {
				failures = append(failures, err)
			}
		}
	}
	return removed, errors.Join(failures...)
}

// Legacy rules have no generation. Observe them again while holding the same
// resource leases as setup/teardown; an initial listing is only a candidate set.
func cleanupStaleBridgeEgress(ctx context.Context, keepBridges, keepSubnets map[string]struct{}) {
	// Fail closed before looking at rules when host discovery is unavailable.
	if _, err := egressInterfaces(ctx); err != nil {
		log.Printf("egress cleanup: removed=0: %v", err)
		return
	}
	type resource struct{ bridge, subnet string }
	candidates := map[resource]struct{}{}
	for _, table := range []string{"filter", "nat"} {
		out, err := egressCommand(ctx, "sudo", "iptables", "-t", table, "-S")
		if err != nil {
			log.Printf("egress cleanup: %v", err)
			continue
		}
		for _, line := range strings.Split(string(out), "\n") {
			b, n, _, ok := egressRuleIdentity(table, strings.Fields(line))
			if ok {
				candidates[resource{b, n}] = struct{}{}
			}
		}
	}
	removed := 0
	var failures []error
	for candidate := range candidates {
		var keys []string
		if candidate.bridge != "" {
			keys = append(keys, "bridge:"+candidate.bridge)
		}
		if candidate.subnet != "" {
			keys = append(keys, "subnet:"+candidate.subnet)
		}
		locks, err := lockHostNetwork(keys...)
		if err != nil {
			continue
		} // a live setup/readoption/teardown owns it
		interfaces, err := egressInterfaces(ctx)
		if err == nil && staleEgressResource(candidate.bridge, candidate.subnet, interfaces, keepBridges, keepSubnets) {
			var count int
			count, err = removeBridgeEgress(ctx, func(b, n string) bool { return b == candidate.bridge && n == candidate.subnet })
			removed += count
		}
		releaseNetworkLocks(locks)
		if err != nil {
			failures = append(failures, err)
		}
	}
	log.Printf("egress cleanup: removed=%d err=%v", removed, errors.Join(failures...))
}

func staleEgressResource(bridge, subnet string, interfaces []egressInterface, keepBridges, keepSubnets map[string]struct{}) bool {
	if bridge != "" {
		if _, kept := keepBridges[bridge]; kept {
			return false
		}
		if slices.ContainsFunc(interfaces, func(i egressInterface) bool { return i.Name == bridge }) {
			return false
		}
	}
	if subnet == "" {
		return true
	}
	if _, kept := keepSubnets[subnet]; kept {
		return false
	}
	_, candidate, err := net.ParseCIDR(subnet)
	if err != nil {
		return false
	}
	for _, iface := range interfaces {
		for _, addr := range iface.Addresses {
			ip, network, err := net.ParseCIDR(fmt.Sprintf("%s/%d", addr.Local, addr.PrefixLen))
			if err != nil || network.Contains(candidate.IP) || candidate.Contains(ip) {
				return false
			}
		}
	}
	return true
}
