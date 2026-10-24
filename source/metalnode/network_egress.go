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
var egressRestore = func(ctx context.Context, table string, rules [][]string) error {
	var in strings.Builder
	fmt.Fprintf(&in, "*%s\n", table)
	for _, rule := range rules {
		in.WriteString(strings.Join(rule, " ") + "\n")
	}
	in.WriteString("COMMIT\n")
	name, args := rootNetworkCommand(networkEUID(), "sudo", []string{"iptables-restore", "--noflush"})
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

func missingEgressRule(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "Bad rule (does a matching rule exist in that chain?)") ||
		strings.Contains(err.Error(), "No chain/target/match by that name"))
}

func removeBridgeEgress(ctx context.Context, remove func(bridge, subnet string) bool) (int, error) {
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
			bridge, subnet, ok := bridgeEgressRule(table, args)
			if !ok || !remove(bridge, subnet) {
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

// Called once after adoption and orphan bridge GC. Both live interfaces and
// adopted/live runtime metadata protect subnets: NAT rules have no bridge name.
func cleanupStaleBridgeEgress(ctx context.Context, keepBridges, keepSubnets map[string]struct{}) {
	interfaces, err := egressInterfaces(ctx)
	if err != nil {
		log.Printf("egress cleanup: removed=0: %v", err)
		return
	}
	removed, err := removeBridgeEgress(ctx, func(bridge, subnet string) bool {
		if bridge != "" {
			_, kept := keepBridges[bridge]
			return !kept && !slices.ContainsFunc(interfaces, func(i egressInterface) bool { return i.Name == bridge })
		}
		if _, kept := keepSubnets[subnet]; kept {
			return false
		}
		_, candidate, parseErr := net.ParseCIDR(subnet)
		if parseErr != nil {
			return false
		}
		for _, iface := range interfaces {
			for _, addr := range iface.Addresses {
				ip, network, err := net.ParseCIDR(fmt.Sprintf("%s/%d", addr.Local, addr.PrefixLen))
				if err != nil {
					return false
				}
				if network.Contains(candidate.IP) || candidate.Contains(ip) {
					return false
				}
			}
		}
		return true
	})
	log.Printf("egress cleanup: removed=%d err=%v", removed, err)
}
