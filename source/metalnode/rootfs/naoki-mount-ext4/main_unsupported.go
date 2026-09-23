//go:build !linux

// This file exists so the package still builds off Linux. A main package with
// every file excluded is a build error, which would leave the same hole the
// constraint on main.go was added to close.
package main

import (
	"fmt"
	"os"
	"runtime"
)

func main() {
	fmt.Fprintf(os.Stderr, "naoki-mount-ext4 runs inside a Naoki guest and is linux-only (this is %s)\n", runtime.GOOS)
	os.Exit(1)
}
