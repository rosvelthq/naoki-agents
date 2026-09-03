// Command naoki-mount-ext4 mounts an ext4 block device (Naoki ephemeral volumes).
// Shipped into every guest so images without util-linux `mount` still get /workspace.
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
