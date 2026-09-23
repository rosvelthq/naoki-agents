//go:build linux

// Command naoki-mount-ext4 mounts an ext4 block device (Naoki ephemeral volumes).
// Shipped into every guest so images without util-linux `mount` still get /workspace.
//
// Linux only: unix.Mount has a different signature on every other platform, so
// without this constraint the package fails to compile anywhere else — which
// made the repository's own test runner impossible to pass on a developer
// machine that is not Linux, while CI stayed green because CI is Linux.
package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintf(os.Stderr, "usage: %s <device> <mountpoint>\n", os.Args[0])
		os.Exit(2)
	}
	dev, target := os.Args[1], os.Args[2]
	if err := os.MkdirAll(target, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}
	if err := unix.Mount(dev, target, "ext4", 0, ""); err != nil {
		fmt.Fprintf(os.Stderr, "mount %s on %s: %v\n", dev, target, err)
		os.Exit(1)
	}
}
