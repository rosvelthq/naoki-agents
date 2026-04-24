// Command kata-smoke runs an end-to-end smoke test: pulls alpine and runs it
// under the Kata runtime handler. Must print "hello from kata" and exit 0.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

const (
	vmName = "naoki-kata"
	image  = "docker.io/library/alpine:3.20"
)

func main() {
	if _, err := exec.LookPath("limactl"); err != nil {
		fmt.Fprintln(os.Stderr, "limactl not found on PATH")
		os.Exit(1)
	}
	steps := [][]string{
		{"shell", vmName, "--", "sudo", "ctr", "image", "pull", image},
		{"shell", vmName, "--",
			"sudo", "ctr", "run", "--rm",
			"--runtime", "io.containerd.kata.v2",
			image, "naoki-smoke",
			"/bin/sh", "-c", `echo "hello from kata"`},
	}
	for _, args := range steps {
		c := exec.Command("limactl", args...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			exitFrom(err)
		}
	}
}

func exitFrom(err error) {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code >= 0 {
			os.Exit(code)
		}
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
