// Command kata-shell drops into a shell inside the naoki-kata VM. Extra args
// are forwarded to `limactl shell` (e.g. `-- sudo journalctl -u containerd`).
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

const vmName = "naoki-kata"

func main() {
	if _, err := exec.LookPath("limactl"); err != nil {
		fmt.Fprintln(os.Stderr, "limactl not found on PATH")
		os.Exit(1)
	}
	args := append([]string{"shell", vmName}, os.Args[1:]...)
	c := exec.Command("limactl", args...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := c.Run()
	if err == nil {
		return
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code >= 0 {
			os.Exit(code)
		}
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
