package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestOwnersEgressSnapshotDeletesNewOwnerRule(t *testing.T) {
	ownersSandbox(t)
	rule := "-A POSTROUTING -s 10.57.1.0/24 -o eth0 -m comment --comment naoki-egress:br-nold:10.57.1.0/24:old -j MASQUERADE"
	newRule := strings.ReplaceAll(rule, ":old ", ":new ")
	f := &egressFirewall{rules: map[string][]string{"nat": {rule}}, interfaces: "[]"}
	mockEgress(t, f)
	oldRestore := egressRestore
	peerInstalled := false
	egressRestore = func(ctx context.Context, table string, rules [][]string) error {
		if table == "nat" {
			// Between -S and --noflush, replace the old generation and create
			// its bridge. Tagged deletion must spare the new generation.
			f.rules["nat"] = []string{newRule}
			f.interfaces = `[{"ifname":"br-gpeer","addr_info":[{"local":"10.57.1.1","prefixlen":24}]}]`
			peerInstalled = true
		}
		return oldRestore(ctx, table, rules)
	}
	cleanupStaleBridgeEgress(context.Background(), map[string]struct{}{}, map[string]struct{}{})
	if !peerInstalled {
		t.Fatal("fixture did not reach the list/delete seam")
	}
	if !slices.Contains(f.rules["nat"], newRule) {
		t.Fatal("OWN-10: stale egress snapshot deleted the peer's new NAT rule; atomic restore did not own the preceding observation")
	}
}

func TestOwnersFirewallResetExposesEmptyAttachedChain(t *testing.T) {
	bin := ownersSandbox(t)
	t.Setenv("NAOKI_METALNODE_DISABLE_GUEST_FIREWALL", "0")
	trace := filepath.Join(t.TempDir(), "firewall")
	t.Setenv("OWNERS_TRACE", trace)
	// -L/-C succeed: these chains already exist and are attached to live
	// bridges. Record every externally visible mutation, as packet traversal
	// may run between any two commands regardless of guestFirewallMu.
	ownersScript(t, bin, "sudo", "printf '%s\\n' \"$*\" >> \"$OWNERS_TRACE\"\n")
	previous := guestFirewallRestore
	calls := 0
	t.Cleanup(func() { guestFirewallRestore = previous })
	guestFirewallRestore = func(ctx context.Context, table string, rules [][]string) error {
		calls++
		if table != "filter" {
			t.Fatalf("wrong transaction table: %s", table)
		}
		for chain, expected := range guestFirewallChains() {
			var actual [][]string
			for _, rule := range rules {
				if len(rule) > 2 && rule[0] == "-A" && rule[1] == chain {
					actual = append(actual, rule[2:])
				}
			}
			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("incomplete policy for %s: %v", chain, actual)
			}
		}
		return previous(ctx, table, rules)
	}
	if err := ensureGuestFirewall(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("policy was split across %d commits", calls)
	}
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "iptables -F NAOKI-GUEST-") {
			t.Fatalf("OWN-11: live packets can traverse an empty attached guest chain after %q and before its DROP rules are rebuilt", line)
		}
	}
}

func TestOwnersKernelConcurrentPublishSharesTemporaryFile(t *testing.T) {
	bin := ownersSandbox(t)
	ready, first := ownersFIFO(t), ownersFIFO(t)
	locking := ownersFIFO(t)
	t.Setenv("OWNERS_FLOCK_READY", locking.Name())
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("OWNERS_TEST_BINARY", exe)
	ownersScript(t, bin, "flock", "exec \"$OWNERS_TEST_BINARY\" -test.run '^TestOwnersArtifactFlockHelper$'\n")
	src, dest := filepath.Join(t.TempDir(), "built-kernel"), filepath.Join(t.TempDir(), "vmlinux")
	ownersWrite(t, src, "trusted kernel")
	t.Setenv("NAOKI_KERNEL_BUILT", src)
	t.Setenv("NAOKI_KERNEL", dest)
	t.Setenv("OWNERS_READY", ready.Name())
	// The actual ensure-kernel.sh runs offline, taking its prebuilt-kernel
	// branch. Intercept cp after writing its private temporary, before publication.
	ownersScript(t, bin, "cp", "/bin/cp \"$@\"\nprintf x > \"$OWNERS_READY\"\nread -r line < \"$OWNERS_RELEASE\"\n")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := func(release string) <-chan error {
		done := make(chan error, 1)
		go func() {
			cmd := exec.CommandContext(ctx, "/bin/bash", filepath.Join("rootfs", "ensure-kernel.sh"))
			cmd.Env = append(os.Environ(), "OWNERS_RELEASE="+release)
			done <- cmd.Run()
		}()
		return done
	}
	a := start(first.Name())
	ownersAwait(t, locking)
	ownersAwait(t, ready)
	b := start(first.Name())
	ownersAwait(t, locking)
	// The second actual script has reached the occupied artifact lease while
	// the first copy remains incomplete. Nothing is published yet.
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("partial kernel published: %v", err)
	}
	_, _ = first.WriteString("continue\n")
	errA := ownersResult(t, a)
	errB := ownersResult(t, b)
	raw, err := os.ReadFile(dest)
	if err != nil || string(raw) != "trusted kernel" {
		t.Fatalf("kernel=%q err=%v", raw, err)
	}
	if errA != nil || errB != nil {
		t.Fatalf("OWN-12: concurrent legacy boots shared vmlinux.tmp; first publish=%v second publish=%v", errA, errB)
	}
}

func TestOwnersKernelAgentBuildPublishesPartialArtifact(t *testing.T) {
	bin := ownersSandbox(t)
	ready, release := ownersFIFO(t), ownersFIFO(t)
	src := t.TempDir()
	source := filepath.Join(src, "main.go")
	ownersWrite(t, source, "package main\nfunc main() {}\n")
	past := time.Unix(1, 0)
	if err := os.Chtimes(source, past, past); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NAOKI_NAOKIPOD_SRC", src)
	t.Setenv("OWNERS_READY", ready.Name())
	t.Setenv("OWNERS_RELEASE", release.Name())
	// Model Go's cached-output CopyFile path: create/truncate the supplied -o
	// destination before copying finishes. No actual compiler or download.
	ownersScript(t, bin, "go", "printf partial > \"$4\"\nprintf x > \"$OWNERS_READY\"\nread -r line < \"$OWNERS_RELEASE\"\nprintf complete > \"$4\"\n")
	dest := filepath.Join(dataDir, "nkpod")
	s := limitsServer()
	done := make(chan error, 1)
	go func() { done <- s.buildNkpod(context.Background(), dest) }()
	ownersAwait(t, ready)
	// This is the exact timestamp gate the second buildNkpod call uses.
	reuse := !nkpodNeedsBuild(src, dest)
	raw, readErr := os.ReadFile(dest)
	_, _ = release.WriteString("continue\n")
	if err := ownersResult(t, done); err != nil {
		t.Fatal(err)
	}
	// A private build temp legitimately leaves the final path absent; a
	// reader must either see absence or the previous complete generation.
	if readErr != nil && !os.IsNotExist(readErr) {
		t.Fatal(readErr)
	}
	complete, err := os.ReadFile(dest)
	if err != nil || string(complete) != "complete" {
		t.Fatalf("published=%q err=%v", complete, err)
	}
	if reuse && string(raw) == "partial" {
		t.Fatal("OWN-12: a concurrent legacy boot accepts the fresh mtime of an unfinished nkpod output")
	}
}

// Portable real-flock implementation for the shell fixture on macOS, where
// util-linux flock is absent. FD 9 shares the script's open file description.
func TestOwnersArtifactFlockHelper(t *testing.T) {
	path := os.Getenv("OWNERS_FLOCK_READY")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("x")
	_ = f.Close()
	if err := syscall.Flock(9, syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
}
