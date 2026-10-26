package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBootCleanupFailedTapAttachPreservesUnownedTap(t *testing.T) {
	for _, jailed := range []bool{false, true} {
		t.Run(map[bool]string{false: "unjailed", true: "jailed"}[jailed], func(t *testing.T) {
			bin := ownersSandbox(t)
			unownedTap := filepath.Join(t.TempDir(), "unowned.tap")
			ownersWrite(t, unownedTap, "existing TAP")
			t.Setenv("BOOT_CLEANUP_UNOWNED_TAP", unownedTap)
			ownersScript(t, bin, "sudo", "exec \"$@\"\n")
			ownersScript(t, bin, "ip", `case "$1 $2" in
  'tuntap add') exit 23 ;;
  'link delete') rm -f "$BOOT_CLEANUP_UNOWNED_TAP" ;;
esac
`)
			p := &project{jobID: "cleanup", bridge: "br-fixture", subnetOctet: 1, nextPodHost: 2}
			var jail *vmJail
			if jailed {
				jail = &vmJail{UID: 12345}
			}
			b := bootAttempt{p: p, name: "api", jail: jail}
			err := b.attachNetwork(context.Background())
			if err == nil || !strings.Contains(err.Error(), "network:") || !strings.Contains(err.Error(), "exit status 23") {
				t.Fatalf("did not reach TAP attach failure: %v", err)
			}
			b.owner.abort(p.jobID, "api")
			if raw, err := os.ReadFile(unownedTap); err != nil || string(raw) != "existing TAP" {
				t.Fatal("failed TAP attach removed an unowned TAP")
			}
		})
	}
}
