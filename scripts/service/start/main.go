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
	skipPreflight := fs.Bool("skip-preflight", false, "do not run scripts/service/preflight before start")
	minimal := fs.Bool("minimal", false, "run preflight in day-1 mode (see docs/source/service/operations/local-dev-day1.md)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: service-start [-dotenv path] [--skip-preflight] [--minimal] [--] [command args...]")
		fmt.Fprintln(os.Stderr, "  default command: go run .")
		fmt.Fprintln(os.Stderr, "  runs: go run -C scripts/service/preflight . (unless --skip-preflight)")
		fmt.Fprintln(os.Stderr, "  --minimal and --skip-preflight cannot be used together")
		fmt.Fprintln(os.Stderr, "  Go has no built-in hot reload; use air or similar if you need it.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if *skipPreflight && *minimal {
		fmt.Fprintln(os.Stderr, "service-start: --minimal requires preflight; do not combine with --skip-preflight")
		os.Exit(2)
	}
	if err := run(fs.Args(), *dotenv, *skipPreflight, *minimal); err != nil {
		exitFromCmd(err)
	}
}

func run(cmdArgv []string, dotenvFlag string, skipPreflight, minimal bool) error {
	root, err := gitTopLevel()
	if err != nil {
		return fmt.Errorf("git top-level: %w", err)
	}
	if !skipPreflight {
		if err := invokePreflight(root, dotenvFlag, minimal); err != nil {
			return err
		}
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
	out, err := exec.Command("go", "run", "-C", loadDir, ".", "--file", path, "json").Output()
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

func invokePreflight(root, dotenvFlag string, minimal bool) error {
	dir := filepath.Join(root, "scripts", "service", "preflight")
	args := []string{"run", "-C", dir, "."}
	if dotenvFlag != "" {
		args = append(args, "-dotenv", dotenvFlag)
	}
	if minimal {
		args = append(args, "--minimal")
	}
	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("service-preflight: %w", err)
	}
	return nil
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
