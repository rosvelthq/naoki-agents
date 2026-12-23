package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Set once, before serve touches host resources. Empty preserves the legacy node.
var instance string

func parseInstance(value string) (string, error) {
	if value == "" || len(value) == 1 && value[0] >= 'g' && value[0] <= 'z' && value != "n" {
		return value, nil
	}
	return "", fmt.Errorf("invalid NAOKI_METALNODE_INSTANCE %q: expected one lowercase letter g-z other than n, or empty for the default instance", value)
}

func instanceBridgePrefix() string {
	if instance == "" {
		return "br-n"
	}
	return "br-" + instance
}

func instanceTapPrefix() string { return "nt" + instance }

func isNodeBridge(name string) bool { return strings.HasPrefix(name, instanceBridgePrefix()) }

func instanceFirewallNames() (input, forward, bridges string) {
	suffix := ""
	if instance != "" {
		suffix = "-" + strings.ToUpper(instance)
	}
	return guestInputChain + suffix, guestForwardChain + suffix, instanceBridgePrefix() + "+"
}

// Legacy adoption accepted arbitrary nonempty TAP names. Preserve that behavior,
// except for the reserved namespace belonging to named instances.
func runtimeTapOwned(name string) bool {
	if instance != "" {
		return isNaokiTap(name)
	}
	return !(len(name) == 11 && strings.HasPrefix(name, "nt") && name[2] >= 'g' && name[2] <= 'z' && name[2] != 'n')
}

// Explicit settings keep the new node away from the stock node's runtime.
// Operators must also keep them distinct from any customized peer settings.
func validateInstanceConfig(value string) error {
	if value == "" {
		return nil
	}
	defaults := []struct{ key, value string }{
		{"NAOKI_METALNODE_DATA_DIR", "/var/lib/naoki"},
		{"NAOKI_METALNODE_STATE", "/var/lib/naoki/state.json"},
		{"NAOKI_METALNODE_ADDR", defaultAuthListenAddr},
		{"NAOKI_METALNODE_SUBNET_PREFIX", "10.57."},
		{"NAOKI_JAILER_CHROOT_BASE", "/var/lib/naoki/jailer"},
		{"NAOKI_JAILER_UID_MIN", "200000"},
		{"NAOKI_NODE_PUBLISH_PORT_MIN", "18000"},
		{"NAOKI_NODE_PUBLISH_PORT_MAX", "18100"},
		{"NAOKI_OCI_CACHE_DIR", defaultOCICacheDir},
	}
	var invalid []string
	for _, setting := range defaults {
		v := strings.TrimSpace(os.Getenv(setting.key))
		bad := v == "" || v == setting.value
		switch setting.key {
		case "NAOKI_METALNODE_DATA_DIR", "NAOKI_METALNODE_STATE", "NAOKI_JAILER_CHROOT_BASE", "NAOKI_OCI_CACHE_DIR":
			bad = bad || filepath.Clean(v) == setting.value
		case "NAOKI_METALNODE_SUBNET_PREFIX":
			prefix := strings.TrimSuffix(v, ".") + "."
			ip := net.ParseIP(prefix + "0.0")
			bad = bad || prefix == setting.value || ip == nil || ip.To4() == nil
		case "NAOKI_JAILER_UID_MIN", "NAOKI_NODE_PUBLISH_PORT_MIN", "NAOKI_NODE_PUBLISH_PORT_MAX":
			n, err := strconv.Atoi(v)
			bad = bad || err != nil || n <= 0 || strconv.Itoa(n) == setting.value
			if setting.key != "NAOKI_JAILER_UID_MIN" {
				bad = bad || n > 65535
				if setting.key == "NAOKI_NODE_PUBLISH_PORT_MAX" {
					min, err := strconv.Atoi(strings.TrimSpace(os.Getenv("NAOKI_NODE_PUBLISH_PORT_MIN")))
					bad = bad || err != nil || n <= min
				}
			}
		}
		if bad {
			invalid = append(invalid, setting.key)
		}
	}
	if len(invalid) != 0 {
		return fmt.Errorf("NAOKI_METALNODE_INSTANCE=%s requires explicit non-default values for: %s", value, strings.Join(invalid, ", "))
	}
	return nil
}
