// Command kata-start brings the naoki-kata Lima VM up, picking the Lima template
// matching the host OS. First run pulls the image and installs Kata (~5 min).
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
		return errors.New("limactl not found on PATH. Install Lima:\n" +
			"  macOS:   brew install lima\n" +
			"  Linux:   https://github.com/lima-vm/lima#getting-started\n" +
			"  Windows: winget install --id=canonical.limactl  (or: scoop install lima)")
	}
	tpl, err := templatePath()
	if err != nil {
		return err
	}
	exists, err := vmExists()
	if err != nil {
		return err
	}
	if exists {
		if err := runInherit("limactl", "start", vmName); err != nil {
			return err
		}
	} else {
		if err := runInherit("limactl", "start", "--name="+vmName, "--tty=false", tpl); err != nil {
			return err
		}
	}
	fmt.Println()
	fmt.Printf("VM:                %s (running)\n", vmName)
	fmt.Printf("template:          %s\n", filepath.Base(tpl))
	fmt.Println("containerd socket: /tmp/naoki-containerd.sock")
	fmt.Println("Shell into VM:     go run -C scripts/kata/shell .")
	fmt.Println("Smoke test:        go run -C scripts/kata/smoke .")
	return nil
}

func templatePath() (string, error) {
	root, err := gitTopLevel()
	if err != nil {
		return "", err
	}
	var name string
	switch runtime.GOOS {
	case "darwin":
		name = "darwin.yaml"
	case "linux":
		name = "linux.yaml"
	case "windows":
		name = "wsl2.yaml"
	default:
		return "", fmt.Errorf("unsupported host OS: %s", runtime.GOOS)
	}
	p := filepath.Join(root, "scripts", "kata", "$lima", name)
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("lima template %s not found: %w", p, err)
	}
	return p, nil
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

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("git top-level: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func runInherit(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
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
