package kata

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJobIDShort_Truncates(t *testing.T) {
	if got := jobIDShort("01HZXYABCDEFGHJKMNPQRSTVWX"); len(got) != 8 {
		t.Errorf("len = %d, want 8", len(got))
	}
	if got := jobIDShort("short"); got != "short" {
		t.Errorf("short id should be returned verbatim, got %q", got)
	}
}

func TestJobBridgeIface_UnderIfnamSize(t *testing.T) {
	iface := jobBridgeIface("01HZXYABCDEFGHJK")
	// Linux IFNAMSIZ includes the NUL terminator; usable chars ≤ 15.
	if len(iface) > 15 {
		t.Errorf("iface %q len %d > 15 (IFNAMSIZ)", iface, len(iface))
	}
	if !strings.HasPrefix(iface, bridgeIfacePrefix) {
		t.Errorf("iface missing prefix: %q", iface)
	}
}

func TestJobCNIConfig_HasExpectedShape(t *testing.T) {
	b := jobCNIConfig("job-abc12345", "10.88.7.0/24")
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, b)
	}
	if got := doc["name"]; got != "naoki-job-job-abc1" {
		t.Errorf("name = %v, want naoki-job-job-abc1", got)
	}
	plugins, ok := doc["plugins"].([]any)
	if !ok || len(plugins) == 0 {
		t.Fatalf("plugins missing: %v", doc)
	}
	bridge, ok := plugins[0].(map[string]any)
	if !ok {
		t.Fatalf("plugins[0] wrong type")
	}
	if bridge["type"] != "bridge" || bridge["bridge"] != "nkj-job-abc1" {
		t.Errorf("bridge plugin wrong: %v", bridge)
	}
	ipam := bridge["ipam"].(map[string]any)
	ranges := ipam["ranges"].([]any)
	first := ranges[0].([]any)
	subnet := first[0].(map[string]any)["subnet"]
	if subnet != "10.88.7.0/24" {
		t.Errorf("subnet = %v", subnet)
	}
	// The chain is bridge + portmap + firewall in that order. `tuning`
	// was dropped because the Lima VM doesn't ship the binary and it
	// only set sysctls we don't depend on — its absence was making
	// container teardown fail forever.
	types := make([]string, len(plugins))
	for i, p := range plugins {
		types[i] = p.(map[string]any)["type"].(string)
	}
	want := []string{"bridge", "portmap", "firewall"}
	for i, w := range want {
		if i >= len(types) || types[i] != w {
			t.Errorf("plugin order = %v, want %v", types, want)
			break
		}
	}
}

func TestSubnetPool_DistinctAssignments(t *testing.T) {
	_, pool, _ := net.ParseCIDR("10.88.0.0/16")
	p := loadSubnetPool(pool, 24, "")
	a, err := p.Acquire("job-a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.Acquire("job-b")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Errorf("distinct jobs got same subnet: %s", a)
	}
	if !strings.HasSuffix(a, "/24") || !strings.HasSuffix(b, "/24") {
		t.Errorf("not /24: %s %s", a, b)
	}
	// Reacquire is stable.
	if got, _ := p.Acquire("job-a"); got != a {
		t.Errorf("reacquire drifted: first=%q second=%q", a, got)
	}
}

func TestSubnetPool_ReleaseReuses(t *testing.T) {
	_, pool, _ := net.ParseCIDR("10.88.0.0/24") // only one /24 available
	p := loadSubnetPool(pool, 24, "")
	if _, err := p.Acquire("j1"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Acquire("j2"); err == nil {
		t.Fatal("expected pool exhausted")
	}
	p.Release("j1")
	if _, err := p.Acquire("j2"); err != nil {
		t.Errorf("release did not free block: %v", err)
	}
}

func TestSubnetPool_PersistsAcrossRestart(t *testing.T) {
	_, pool, _ := net.ParseCIDR("10.88.0.0/16")
	path := filepath.Join(t.TempDir(), "pool.json")
	p1 := loadSubnetPool(pool, 24, path)
	got1, err := p1.Acquire("job-x")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a restart.
	p2 := loadSubnetPool(pool, 24, path)
	if assigned := p2.Assigned(); assigned["job-x"] != got1 {
		t.Errorf("persistence lost: reload=%v want %q", assigned, got1)
	}
	got2, err := p2.Acquire("job-x")
	if err != nil {
		t.Fatal(err)
	}
	if got2 != got1 {
		t.Errorf("reacquire after restart drifted: %q vs %q", got1, got2)
	}
}

func TestSubnetPool_CorruptFileStartsFresh(t *testing.T) {
	_, pool, _ := net.ParseCIDR("10.88.0.0/16")
	path := filepath.Join(t.TempDir(), "pool.json")
	if err := writeFile(path, []byte("this is not json")); err != nil {
		t.Fatal(err)
	}
	p := loadSubnetPool(pool, 24, path)
	if got := p.Assigned(); len(got) != 0 {
		t.Errorf("corrupt file should be discarded; got %v", got)
	}
	if _, err := p.Acquire("j"); err != nil {
		t.Errorf("acquire after corrupt-reset failed: %v", err)
	}
}

func writeFile(path string, b []byte) error {
	return os.WriteFile(path, b, 0o644)
}
