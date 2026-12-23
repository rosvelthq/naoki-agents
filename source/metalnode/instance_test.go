package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func useInstance(t *testing.T, value string) {
	t.Helper()
	old := instance
	instance = value
	t.Cleanup(func() { instance = old })
}

func TestParseInstance(t *testing.T) {
	for _, value := range []string{"", "g", "h", "m", "o", "z"} {
		if got, err := parseInstance(value); err != nil || got != value {
			t.Errorf("parseInstance(%q) = %q, %v", value, got, err)
		}
	}
	for _, value := range []string{"n", "a", "f", "0", "G", "gg", " g", "g ", " ", "é", "g\n"} {
		if _, err := parseInstance(value); err == nil || !strings.Contains(err.Error(), "NAOKI_METALNODE_INSTANCE") {
			t.Errorf("parseInstance(%q) error = %v", value, err)
		}
	}
}

func TestDefaultInstanceNamesUnchanged(t *testing.T) {
	useInstance(t, "")
	if got := bridgeName("job-1"); got != "br-n026ab639c2" {
		t.Fatal(got)
	}
	if got := tapName("job-1", "api"); got != "nte28df752" {
		t.Fatal(got)
	}
	input, forward, bridges := instanceFirewallNames()
	if input != "NAOKI-GUEST-IN" || forward != "NAOKI-GUEST-FWD" || bridges != "br-n+" {
		t.Fatal(input, forward, bridges)
	}
}

func TestInstanceGNames(t *testing.T) {
	useInstance(t, "g")
	input, forward, bridges := instanceFirewallNames()
	if bridgeName("job-1") != "br-g026ab639c2" || tapName("job-1", "api") != "ntge28df752" ||
		input != "NAOKI-GUEST-IN-G" || forward != "NAOKI-GUEST-FWD-G" || bridges != "br-g+" {
		t.Fatal(bridgeName("job-1"), tapName("job-1", "api"), input, forward, bridges)
	}
}

func TestInstanceOwnershipPredicates(t *testing.T) {
	instances := []string{""}
	for letter := 'g'; letter <= 'z'; letter++ {
		if letter != 'n' {
			instances = append(instances, string(letter))
		}
	}
	for _, owner := range instances {
		t.Run("owner="+owner, func(t *testing.T) {
			useInstance(t, owner)
			bridge, tap := bridgeName("job-1"), tapName("job-1", "api")
			_, _, wildcard := instanceFirewallNames()
			for _, viewer := range instances {
				instance = viewer
				want := viewer == owner
				dns := "/usr/sbin/dnsmasq\x00--interface=" + bridge + "\x00--listen-address=10.58.1.1\x00"
				_, dnsOK := dnsBridge(dns)
				_, _, forwardOK := bridgeEgressRule("filter", strings.Fields("-A FORWARD -i "+bridge+" -o eth0 -j ACCEPT"))
				_, _, reverseOK := bridgeEgressRule("filter", strings.Fields("-A DOCKER-USER -i eth0 -o "+bridge+" -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT"))
				_, _, wildcardOK := bridgeEgressRule("filter", strings.Fields("-A FORWARD -i "+wildcard+" -o eth0 -j ACCEPT"))
				_, _, natWildcardOK := bridgeEgressRule("nat", strings.Fields("-A POSTROUTING -s "+subnetPrefix()+"1.0/24 -o "+wildcard+" -j MASQUERADE"))
				for name, got := range map[string]bool{
					"bridge": isNodeBridge(bridge), "tap": isNaokiTap(tap),
					"runtime tap": runtimeTapOwned(tap), "dns": dnsOK,
					"gateway dns":     isDNSCmdline(dns, "--listen-address=10.58.1.1"),
					"concrete bridge": concreteNodeBridge(bridge), "forward": forwardOK, "reverse": reverseOK,
				} {
					if got != want {
						t.Errorf("viewer=%q %s(%q, %q)=%v want %v", viewer, name, bridge, tap, got, want)
					}
				}
				if wildcardOK || natWildcardOK {
					t.Errorf("viewer=%q matched wildcard %s for cleanup", viewer, wildcard)
				}
			}
			if owner != "" {
				// These are the predicates in the old, instance-unaware binary.
				if strings.HasPrefix(bridge, "br-n") || len(tap) == 10 {
					t.Fatalf("old binary can see %s or %s", bridge, tap)
				}
				if len(bridge) != 14 || len(tap) != 11 {
					t.Fatal(bridge, tap)
				}
			}
		})
	}
}

func TestInstanceFirewallRulesMatchDefault(t *testing.T) {
	useInstance(t, "")
	wantChains, wantJumps := guestFirewallChains(), guestFirewallJumps(true)
	instance = "g"
	normalize := strings.NewReplacer("NAOKI-GUEST-IN-G", "NAOKI-GUEST-IN", "NAOKI-GUEST-FWD-G", "NAOKI-GUEST-FWD", "br-g+", "br-n+")
	gotChains := map[string][][]string{}
	for chain, rules := range guestFirewallChains() {
		// A named instance adds exactly one rule: dropping traffic toward the
		// default instance's bridges.
		if chain == "NAOKI-GUEST-FWD-G" {
			last := rules[len(rules)-1]
			if !reflect.DeepEqual(last, []string{"-o", "br-n+", "-j", "DROP"}) {
				t.Fatalf("instance forward chain does not end with the default-bridge drop: %v", rules)
			}
			rules = rules[:len(rules)-1]
		}
		for _, rule := range rules {
			for i := range rule {
				rule[i] = normalize.Replace(rule[i])
			}
		}
		gotChains[normalize.Replace(chain)] = rules
	}
	gotJumps := guestFirewallJumps(true)
	for i := range gotJumps {
		gotJumps[i][1] = normalize.Replace(gotJumps[i][1])
	}
	if !reflect.DeepEqual(gotChains, wantChains) || !reflect.DeepEqual(gotJumps, wantJumps) {
		t.Fatalf("chains=%v jumps=%v, want %v %v", gotChains, gotJumps, wantChains, wantJumps)
	}
}

func TestInstanceFirewallResetOnlyTouchesOwnChains(t *testing.T) {
	useInstance(t, "g")
	t.Setenv("NAOKI_METALNODE_DISABLE_GUEST_FIREWALL", "0")
	dir := t.TempDir()
	trace := filepath.Join(dir, "commands")
	t.Setenv("INSTANCE_TRACE", trace)
	writeTestFile(t, filepath.Join(dir, "sudo"), `#!/bin/sh
printf '%s\n' "$*" >> "$INSTANCE_TRACE"
if [ "$1" = iptables-restore ]; then cat >> "$INSTANCE_TRACE"; fi
case "$*" in *' -C '*) exit 1 ;; esac
`, 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	if err := ensureGuestFirewall(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	commands := string(raw)
	for _, want := range []string{
		"-F NAOKI-GUEST-IN-G\n", "-F NAOKI-GUEST-FWD-G\n",
		"-I INPUT 1 -i br-g+ -j NAOKI-GUEST-IN-G\n",
		"-I FORWARD 1 -i br-g+ -j NAOKI-GUEST-FWD-G\n",
		"-I DOCKER-USER 1 -i br-g+ -j NAOKI-GUEST-FWD-G\n",
	} {
		if !strings.Contains(commands, want) {
			t.Errorf("missing %q in %s", want, commands)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(commands), "\n") {
		for _, field := range strings.Fields(line) {
			if strings.HasPrefix(field, "NAOKI-GUEST-") && field != "NAOKI-GUEST-IN-G" && field != "NAOKI-GUEST-FWD-G" {
				t.Errorf("touched foreign chain: %s", line)
			}
		}
	}
}

func TestInstanceEgressCleanupPreservesPeers(t *testing.T) {
	for _, viewer := range []string{"", "g"} {
		t.Run("viewer="+viewer, func(t *testing.T) {
			useInstance(t, viewer)
			legacy := "-A FORWARD -i br-n026ab639c2 -o eth0 -j ACCEPT"
			named := "-A FORWARD -i br-g026ab639c2 -o eth0 -j ACCEPT"
			legacyNAT := "-A POSTROUTING -s 10.57.1.0/24 -o eth0 -j MASQUERADE"
			namedNAT := "-A POSTROUTING -s 10.58.1.0/24 -o eth0 -j MASQUERADE"
			f := &egressFirewall{interfaces: "[]", rules: map[string][]string{
				"filter": {legacy, named}, "nat": {legacyNAT, namedNAT},
			}}
			mockEgress(t, f)
			wantFilter, wantNAT := named, namedNAT
			if viewer == "g" {
				t.Setenv("NAOKI_METALNODE_SUBNET_PREFIX", "10.58.")
				wantFilter, wantNAT = legacy, legacyNAT
			}
			cleanupStaleBridgeEgress(context.Background(), nil, nil)
			if !reflect.DeepEqual(f.rules["filter"], []string{wantFilter}) || !reflect.DeepEqual(f.rules["nat"], []string{wantNAT}) {
				t.Fatalf("peer rules changed: %v", f.rules)
			}
		})
	}
}

func TestForeignInstanceRuntimeIsNotAdoptedOrCleaned(t *testing.T) {
	for _, viewer := range []string{"", "g"} {
		t.Run("viewer="+viewer, func(t *testing.T) {
			peer := ""
			if viewer == "" {
				peer = "g"
			}
			useInstance(t, peer)
			tap, bridge := tapName("job-1", "api"), bridgeName("job-1")
			instance = viewer
			oldRead, oldLink := readCmdline, checkLinkExists
			t.Cleanup(func() { readCmdline, checkLinkExists = oldRead, oldLink })
			readCmdline = func(int) (string, error) {
				t.Fatal("inspected a foreign VM process")
				return "", nil
			}
			checkLinkExists = func(string) bool {
				t.Fatal("inspected a foreign VM link")
				return false
			}
			dir := t.TempDir()
			dvm := durableVM{Tap: tap, PodIP: "192.0.2.1", FcPID: os.Getpid(), VmDir: dir}
			if _, ok := adoptDurableVM(dvm); ok {
				t.Fatal("adopted foreign VM")
			}
			s := &server{}
			dp := durableProject{Bridge: bridge, SubnetOctet: 1, VMs: map[string]durableVM{"api": dvm}}
			if _, ok := s.adoptDurableProject("job-1", dp); ok {
				t.Fatal("adopted foreign project")
			}
			cleanupDurableVMResources(dvm)
			cleanupDurableProjectResources(dp)
			if _, err := os.Stat(dir); err != nil {
				t.Fatal("removed foreign VM directory:", err)
			}
		})
	}
}

func TestValidateInstanceConfig(t *testing.T) {
	settings := []struct{ key, stock, distinct string }{
		{"NAOKI_METALNODE_DATA_DIR", "/var/lib/naoki", "/var/lib/naoki-g"},
		{"NAOKI_METALNODE_STATE", "/var/lib/naoki/state.json", "/var/lib/naoki-g/state.json"},
		{"NAOKI_METALNODE_ADDR", ":8090", "127.0.0.1:8090"},
		{"NAOKI_METALNODE_SUBNET_PREFIX", "10.57.", "10.58."},
		{"NAOKI_JAILER_CHROOT_BASE", "/var/lib/naoki/jailer", "/var/lib/naoki-g/jailer"},
		{"NAOKI_JAILER_UID_MIN", "200000", "210000"},
		{"NAOKI_NODE_PUBLISH_PORT_MIN", "18000", "18200"},
		{"NAOKI_NODE_PUBLISH_PORT_MAX", "18100", "18300"},
		{"NAOKI_OCI_CACHE_DIR", "/var/lib/naoki/oci-cache", "/var/lib/naoki-g/oci-cache"},
	}
	for _, setting := range settings {
		t.Setenv(setting.key, "")
	}
	if err := validateInstanceConfig(""); err != nil {
		t.Fatal("default instance requires no overrides:", err)
	}
	err := validateInstanceConfig("g")
	for _, setting := range settings {
		if err == nil || !strings.Contains(err.Error(), setting.key) {
			t.Errorf("missing %s in error %v", setting.key, err)
		}
		t.Setenv(setting.key, setting.distinct)
	}
	if err := validateInstanceConfig("g"); err != nil {
		t.Fatal(err)
	}
	for _, setting := range settings {
		for _, value := range []string{"", " ", setting.stock} {
			t.Run(setting.key+"="+value, func(t *testing.T) {
				t.Setenv(setting.key, value)
				if err := validateInstanceConfig("g"); err == nil || !strings.Contains(err.Error(), setting.key) {
					t.Fatalf("error = %v", err)
				}
			})
		}
	}
	for _, tc := range []struct{ key, value string }{
		{"NAOKI_METALNODE_DATA_DIR", "/var/lib/naoki/"},
		{"NAOKI_METALNODE_SUBNET_PREFIX", "10.57"},
		{"NAOKI_METALNODE_SUBNET_PREFIX", "invalid"},
		{"NAOKI_NODE_PUBLISH_PORT_MIN", "018000"},
		{"NAOKI_NODE_PUBLISH_PORT_MIN", "invalid"},
		{"NAOKI_NODE_PUBLISH_PORT_MAX", "18200"},
		{"NAOKI_JAILER_UID_MIN", "0200000"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if err := validateInstanceConfig("g"); err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}
