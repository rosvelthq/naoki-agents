// Command kata-status reports VM state and whether the forwarded containerd
// socket is reachable.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

const (
	vmName     = "naoki-kata"
	hostSocket = "/tmp/naoki-containerd.sock"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if _, err := exec.LookPath("limactl"); err != nil {
		return errors.New("limactl not found on PATH")
	}
	c := exec.Command("limactl", "list", vmName)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	_ = c.Run() // ignore: `limactl list <missing>` exits non-zero and is harmless here
	reportSocket()
	return nil
}

func reportSocket() {
	info, err := os.Stat(hostSocket)
	// Windows has no AF_UNIX socket mode bit on cross-filesystem paths; fall
	// back to plain existence.
	present := err == nil && (runtime.GOOS == "windows" || info.Mode()&os.ModeSocket != 0)
	if present {
		fmt.Printf("host socket:       %s (present)\n", hostSocket)
	} else {
		fmt.Printf("host socket:       %s (missing — is the VM running?)\n", hostSocket)
	}
}
