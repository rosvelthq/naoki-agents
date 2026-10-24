package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type egressFirewall struct {
	rules      map[string][]string
	interfaces string
	deleted    []string
	batches    int
	fail       func(name string, args []string) error
}

func (f *egressFirewall) command(_ context.Context, name string, args ...string) ([]byte, error) {
	if f.fail != nil {
		if err := f.fail(name, args); err != nil {
			return nil, err
		}
	}
	if name == "ip" && slices.Equal(args, []string{"-j", "addr", "show"}) {
		return []byte(f.interfaces), nil
	}
	if name != "sudo" || len(args) < 4 || args[0] != "iptables" || args[1] != "-t" {
		return nil, fmt.Errorf("unexpected command: %s %v", name, args)
	}
	table := args[2]
	if args[3] == "-S" {
		return []byte(strings.Join(f.rules[table], "\n")), nil
	}
	if args[3] != "-D" {
		return nil, fmt.Errorf("unexpected iptables operation: %v", args)
	}
	rule := "-A " + strings.Join(args[4:], " ")
	index := slices.Index(f.rules[table], rule)
	if index < 0 {
		return nil, errors.New("Bad rule (does a matching rule exist in that chain?)")
	}
	f.rules[table] = slices.Delete(f.rules[table], index, index+1)
	f.deleted = append(f.deleted, table+" "+rule)
	return nil, nil
}

// restore applies every delete or none, like iptables-restore.
func (f *egressFirewall) restore(_ context.Context, table string, rules [][]string) error {
	f.batches++
	next := slices.Clone(f.rules[table])
	for _, args := range rules {
		if f.fail != nil {
			if err := f.fail("sudo", append([]string{"iptables-restore", "-t", table}, args...)); err != nil {
				return err
			}
		}
		index := slices.Index(next, "-A "+strings.Join(args[1:], " "))
		if index < 0 {
			return errors.New("iptables-restore: line failed")
		}
		next = slices.Delete(next, index, index+1)
	}
	f.rules[table] = next
	for _, args := range rules {
		f.deleted = append(f.deleted, table+" -A "+strings.Join(args[1:], " "))
	}
	return nil
}

func mockEgress(t *testing.T, f *egressFirewall) *bytes.Buffer {
	t.Helper()
	t.Setenv("NAOKI_METALNODE_SUBNET_PREFIX", "10.57")
	previous, previousRestore := egressCommand, egressRestore
	egressCommand, egressRestore = f.command, f.restore
	previousLog := log.Writer()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() {
		egressCommand, egressRestore = previous, previousRestore
		log.SetOutput(previousLog)
	})
	return &logs
}

func TestTeardownBridgeRemovesEverySetupRule(t *testing.T) {
	dir := t.TempDir()
	trace := filepath.Join(dir, "commands")
	t.Setenv("EGRESS_TRACE", trace)
	// Exercise real setup and teardown command construction without host changes.
	writeTestFile(t, filepath.Join(dir, "ip"), "#!/bin/sh\necho 'default via 192.0.2.1 dev eth0'\n", 0o755)
	writeTestFile(t, filepath.Join(dir, "sudo"), `#!/bin/sh
printf '%s\n' "$*" >> "$EGRESS_TRACE"
case "$*" in *' -C '*) exit 1 ;; esac
`, 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("NAOKI_METALNODE_DISABLE_POD_EGRESS", "0")
	bridge := bridgeName("destroy-me")
	subnet := "10.57.12.0/24"
	f := &egressFirewall{rules: map[string][]string{}}
	logs := mockEgress(t, f)
	lease, err := enableBridgeEgress(context.Background(), bridge, subnet)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		args := strings.Fields(line)
		if len(args) < 4 {
			continue
		}
		if args[1] == "-t" && args[3] == "-A" {
			f.rules["nat"] = append(f.rules["nat"], strings.Join(args[3:], " "))
		} else if args[1] == "-I" {
			f.rules["filter"] = append(f.rules["filter"], "-A "+args[2]+" "+strings.Join(args[4:], " "))
		}
	}
	if len(f.rules["filter"]) != 4 || len(f.rules["nat"]) != 1 {
		t.Fatalf("setup rules missing: %v", f.rules)
	}
	// Historical duplicates must all go, even if the default uplink changed.
	f.rules["filter"] = append(f.rules["filter"], f.rules["filter"][0])
	f.rules["nat"] = append(f.rules["nat"], strings.ReplaceAll(f.rules["nat"][0], "eth0", "old0"))
	teardownJobBridge(bridge, subnet, lease)
	if len(f.deleted) != 7 || len(f.rules["filter"])+len(f.rules["nat"]) != 0 {
		t.Fatalf("teardown left setup rules: %v, deleted=%v", f.rules, f.deleted)
	}
	if !strings.Contains(logs.String(), "removed=7") {
		t.Fatalf("removal count not logged: %s", logs)
	}
	out, err = os.ReadFile(trace)
	if err != nil || !strings.Contains(string(out), "ip link delete "+bridge) {
		t.Fatalf("bridge was not deleted: %s, %v", out, err)
	}
	teardownJobBridge(bridge, subnet)
	if len(f.deleted) != 7 {
		t.Fatal("repeated teardown was not idempotent")
	}
}

func TestStartupEgressCleanupPreservesLiveAdoptedAndUnrelatedRules(t *testing.T) {
	stale, live, adopted := bridgeName("stale"), bridgeName("live"), bridgeName("adopted")
	forward := func(chain, bridge string) string { return "-A " + chain + " -i " + bridge + " -o eth0 -j ACCEPT" }
	nat := func(subnet string) string { return "-A POSTROUTING -s " + subnet + " -o eth0 -j MASQUERADE" }
	keptFilter := []string{
		forward("FORWARD", live), forward("DOCKER-USER", adopted), forward("FORWARD", "br-other"),
		forward("FORWARD", "br-n+"), forward("FORWARD", stale) + " -m comment --comment custom",
		forward("INPUT", stale), strings.ReplaceAll(forward("FORWARD", stale), "ACCEPT", "DROP"),
		"-A FORWARD -i eth0 -o br-n+ -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT",
	}
	keptNAT := []string{
		nat("10.57.2.0/24"), nat("10.57.3.0/24"), nat("10.57.4.0/24"),
		nat("10.58.1.0/24"), nat("172.17.0.0/16"), nat("10.57.0.0/24"), nat("10.57.251.0/24"), nat("10.57.1.0/25"),
		strings.ReplaceAll(nat("10.57.1.0/24"), "eth0", "br-n+"), nat("10.57.1.0/24") + " -m comment --comment custom",
	}
	f := &egressFirewall{rules: map[string][]string{
		"filter": append(slices.Clone(keptFilter), forward("FORWARD", stale), forward("FORWARD", stale),
			forward("DOCKER-USER", stale), "-A FORWARD -i eth0 -o "+stale+" -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT"),
		"nat": append(slices.Clone(keptNAT), nat("10.57.1.0/24"), nat("10.57.1.0/24")),
	}, interfaces: `[{"ifname":"` + live + `","addr_info":[{"local":"10.57.2.1","prefixlen":24}]},
		{"ifname":"other0","addr_info":[{"local":"10.57.4.1","prefixlen":24}]}]`}
	logs := mockEgress(t, f)
	keepBridges := map[string]struct{}{adopted: {}}
	keepSubnets := map[string]struct{}{"10.57.3.0/24": {}}
	cleanupStaleBridgeEgress(context.Background(), keepBridges, keepSubnets)
	if !slices.Equal(f.rules["filter"], keptFilter) || !slices.Equal(f.rules["nat"], keptNAT) {
		t.Fatalf("wrong rules removed: %v", f.rules)
	}
	if len(f.deleted) != 6 || !strings.Contains(logs.String(), "removed=6 err=<nil>") {
		t.Fatalf("cleanup count: %v, %s", f.deleted, logs)
	}
	logs.Reset()
	cleanupStaleBridgeEgress(context.Background(), keepBridges, keepSubnets)
	if len(f.deleted) != 6 || !strings.Contains(logs.String(), "removed=0 err=<nil>") {
		t.Fatalf("cleanup is not idempotent: %v, %s", f.deleted, logs)
	}
}

func TestEgressCleanupDeletesInOneBatch(t *testing.T) {
	f := &egressFirewall{
		rules: map[string][]string{"filter": {
			"-A FORWARD -i br-ngone000001 -o eth0 -j ACCEPT",
			"-A FORWARD -i eth0 -o br-ngone000001 -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT",
			"-A DOCKER-USER -i br-ngone000001 -o eth0 -j ACCEPT",
		}},
		interfaces: "[]",
	}
	f.fail = func(name string, args []string) error {
		if name == "sudo" && len(args) > 3 && args[0] == "iptables" && args[3] == "-D" {
			return errors.New("single delete used despite a working batch")
		}
		return nil
	}
	mockEgress(t, f)
	cleanupStaleBridgeEgress(context.Background(), nil, nil)
	if f.batches != 1 || len(f.deleted) != 3 || len(f.rules["filter"]) != 0 {
		t.Fatalf("batches=%d deleted=%v left=%v", f.batches, f.deleted, f.rules["filter"])
	}
}

func TestTeardownOrphanBridgeRecoversItsSubnet(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "sudo"), "#!/bin/sh\nexit 0\n", 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	bridge := bridgeName("orphan")
	f := &egressFirewall{rules: map[string][]string{
		"filter": {"-A DOCKER-USER -i " + bridge + " -o eth0 -j ACCEPT"},
		"nat":    {"-A POSTROUTING -s 10.57.17.0/24 -o eth0 -j MASQUERADE"},
	}, interfaces: `[{"ifname":"` + bridge + `","addr_info":[{"local":"10.57.17.1","prefixlen":24}]}]`}
	logs := mockEgress(t, f)
	teardownJobBridge(bridge, "")
	if len(f.deleted) != 2 || !strings.Contains(logs.String(), "removed=2 err=<nil>") {
		t.Fatalf("orphan egress rules left behind: %v, %s", f.rules, logs)
	}
}

func TestEgressCleanupFailsClosedOnInterfaceListingFailure(t *testing.T) {
	for _, interfaces := range []string{"", "not json"} {
		f := &egressFirewall{rules: map[string][]string{"nat": {"-A POSTROUTING -s 10.57.1.0/24 -o eth0 -j MASQUERADE"}}, interfaces: interfaces}
		if interfaces == "" {
			f.fail = func(name string, _ []string) error {
				if name == "ip" {
					return errors.New("ip unavailable")
				}
				return nil
			}
		}
		logs := mockEgress(t, f)
		cleanupStaleBridgeEgress(context.Background(), nil, nil)
		if len(f.deleted) != 0 || !strings.Contains(logs.String(), "removed=0:") {
			t.Fatalf("cleanup continued after failed observation: %v, %s", f.deleted, logs)
		}
	}
}

func TestEgressRemovalToleratesMissingRulesAndReportsOtherFailures(t *testing.T) {
	for _, message := range []string{"Bad rule (does a matching rule exist in that chain?)", "No chain/target/match by that name", "Permission denied"} {
		t.Run(message, func(t *testing.T) {
			f := &egressFirewall{rules: map[string][]string{"nat": {"-A POSTROUTING -s 10.57.1.0/24 -o eth0 -j MASQUERADE"}}}
			f.fail = func(_ string, args []string) error {
				if slices.Contains(args, "-D") {
					return errors.New(message)
				}
				return nil
			}
			mockEgress(t, f)
			removed, err := removeBridgeEgress(context.Background(), func(_, _ string) bool { return true })
			if removed != 0 || (err != nil) != (message == "Permission denied") {
				t.Fatalf("removed=%d err=%v", removed, err)
			}
		})
	}
}

func TestJobBridgeDisablesIPv6BeforeAddressing(t *testing.T) {
	dir := t.TempDir()
	trace := filepath.Join(dir, "commands")
	t.Setenv("EGRESS_TRACE", trace)
	writeTestFile(t, filepath.Join(dir, "sudo"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$EGRESS_TRACE\"\n", 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("NAOKI_METALNODE_DISABLE_GUEST_FIREWALL", "1")
	t.Setenv("NAOKI_METALNODE_DISABLE_POD_EGRESS", "1")
	p := &project{jobID: "v6-off", subnetOctet: 9}
	if err := ensureJobBridge(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	disable := "sysctl -q -w net.ipv6.conf." + p.bridge + ".disable_ipv6=1"
	i, j := strings.Index(string(out), disable), strings.Index(string(out), "ip addr add")
	if i < 0 || j < 0 || i > j {
		t.Fatalf("bridge IPv6 not disabled before addressing:\n%s", out)
	}
}

func TestLegacyEgressCollectionHoldsResourceLease(t *testing.T) {
	rule := "-A POSTROUTING -s 10.57.1.0/24 -o eth0 -j MASQUERADE"
	f := &egressFirewall{rules: map[string][]string{"nat": {rule}}, interfaces: "[]"}
	mockEgress(t, f)
	restore := egressRestore
	attempted := false
	egressRestore = func(ctx context.Context, table string, rules [][]string) error {
		attempted = true
		peer, err := acquireBridgeEgress("br-npeer", "10.57.1.0/24")
		if err == nil {
			peer.release()
			t.Fatal("peer installed between legacy observation and deletion")
		}
		unrelated, err := acquireBridgeEgress("br-nother", "10.57.2.0/24")
		if err != nil {
			t.Fatalf("legacy GC blocked unrelated work: %v", err)
		}
		unrelated.release()
		return restore(ctx, table, rules)
	}
	cleanupStaleBridgeEgress(context.Background(), nil, nil)
	if !attempted || len(f.rules["nat"]) != 0 {
		t.Fatal("legacy collection did not complete")
	}
	peer, err := acquireBridgeEgress("br-npeer", "10.57.1.0/24")
	if err != nil {
		t.Fatalf("collection retained subnet ownership: %v", err)
	}
	peer.release()
}

func TestEgressLifetimeLeaseProtectsRulesUntilTeardown(t *testing.T) {
	lease, err := acquireBridgeEgress("br-nleased", "10.57.1.0/24")
	if err != nil {
		t.Fatal(err)
	}
	defer lease.release()
	rule := "-A POSTROUTING -s 10.57.1.0/24 -o eth0 -j MASQUERADE"
	f := &egressFirewall{rules: map[string][]string{"nat": {rule}}, interfaces: "[]"}
	mockEgress(t, f)
	cleanupStaleBridgeEgress(context.Background(), nil, nil)
	if len(f.deleted) != 0 {
		t.Fatal("GC deleted rules of a leased subnet before its bridge appeared")
	}
}
