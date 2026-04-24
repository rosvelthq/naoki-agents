// Command kata-stop stops the naoki-kata Lima VM. Data is preserved; use
// `limactl delete naoki-kata` to wipe it.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const vmName = "naoki-kata"

func main() {
	if err := run(); err != nil {
		exitFrom(err)
	}
}

func run() error {
	if _, err := exec.LookPath("limactl"); err != nil {
		return errors.New("limactl not found on PATH")
	}
	exists, err := vmExists()
	if err != nil {
		return err
	}
	if !exists {
		fmt.Printf("%s VM does not exist; nothing to stop.\n", vmName)
		return nil
	}
	c := exec.Command("limactl", "stop", vmName)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

func vmExists() (bool, error) {
	out, err := exec.Command("limactl", "list", "--quiet").Output()
	if err != nil {
		return false, fmt.Errorf("limactl list: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == vmName {
			return true, nil
		}
	}
	return false, nil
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
