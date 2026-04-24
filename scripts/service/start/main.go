// Command service-start loads the presentation .env (via service-dotenv) and runs the app.
// The child process gets the current environment with all .env entries applied on top.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	fs := flag.NewFlagSet("service-start", flag.ExitOnError)
	dotenv := fs.String("dotenv", "", "path to .env (default: presentation service .env under git top-level)")
	nolima := fs.Bool("nolima", false, "skip the Lima VM bring-up when NAOKI_JOBS_ENABLED is set (use a natively-installed containerd instead)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: service-start [-dotenv path] [--nolima] [--] [command args...]")
		fmt.Fprintln(os.Stderr, "  default command: go run .")
		fmt.Fprintln(os.Stderr, "  Go has no built-in hot reload; use air or similar if you need it.")
		fmt.Fprintln(os.Stderr, "  When NAOKI_JOBS_ENABLED is truthy, service-start ensures the Kata Lima VM is up unless --nolima is passed.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if err := run(fs.Args(), *dotenv, *nolima); err != nil {
		exitFromCmd(err)
	}
}

func run(cmdArgv []string, dotenvFlag string, nolima bool) error {
	root, err := gitTopLevel()
	if err != nil {
		return fmt.Errorf("git top-level: %w", err)
	}
	path := dotenvFlag
	if path == "" {
		path = filepath.Join(root, "source", "service", "presentation", "service", ".env")
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}

	loadDir := filepath.Join(root, "scripts", "service", "dotenv")
	out, err := exec.Command("go", "run", "-C", loadDir, ".", "-file", path, "json").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("service-dotenv: %w: %s", err, ee.Stderr)
		}
		return fmt.Errorf("service-dotenv: %w", err)
	}
	var fromFile map[string]string
	if err := json.Unmarshal(out, &fromFile); err != nil {
		return fmt.Errorf("service-dotenv json: %w", err)
	}

	envMap := make(map[string]string)
	for _, e := range os.Environ() {
		k, v, ok := strings.Cut(e, "=")
		if ok {
			envMap[k] = v
		}
	}
	for k, v := range fromFile {
		envMap[k] = v
	}

	if jobsEnabled(envMap) && !nolima {
		if err := ensureLimaUp(root); err != nil {
			return fmt.Errorf("ensure kata lima VM: %w (pass --nolima to skip)", err)
		}
		if _, set := envMap["NAOKI_CONTAINERD_ADDRESS"]; !set {
			envMap["NAOKI_CONTAINERD_ADDRESS"] = "/tmp/naoki-containerd.sock"
		}
	}

	env := make([]string, 0, len(envMap))
	for k, v := range envMap {
		env = append(env, k+"="+v)
	}

	if len(cmdArgv) == 0 {
		cmdArgv = []string{"go", "run", "."}
	}
	cmd := exec.Command(cmdArgv[0], cmdArgv[1:]...)
	cmd.Dir = filepath.Join(root, "source", "service", "presentation", "service")
	cmd.Env = env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func jobsEnabled(env map[string]string) bool {
	switch strings.ToLower(env["NAOKI_JOBS_ENABLED"]) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func ensureLimaUp(root string) error {
	dir := filepath.Join(root, "scripts", "kata", "start")
	cmd := exec.Command("go", "run", "-C", dir, ".")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func exitFromCmd(err error) {
	if err == nil {
		os.Exit(0)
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
