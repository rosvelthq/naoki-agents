// Command service-seed inserts reproducible fixture data into the service
// database so demos and e2e tests start from a known state. Each "set" is a
// self-contained seeder registered at init; add new sets under
// internal/sets/<name> and import them below.
//
// The service binary never links this package. Seeding is explicit and
// out-of-band — run `go run -C scripts/service/seed . <set>`. Env vars are
// resolved the same way as service-start: presentation .env via
// scripts/service/dotenv, merged over the current shell.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"

	"naokiagents/scripts/service-seed/internal/registry"
	_ "naokiagents/scripts/service-seed/internal/sets/blockerlab"
	_ "naokiagents/scripts/service-seed/internal/sets/demo"
	_ "naokiagents/scripts/service-seed/internal/sets/environmentlab"
	_ "naokiagents/scripts/service-seed/internal/sets/workbench"
	_ "naokiagents/scripts/service-seed/internal/sets/yasuilab"
	"naokiagents/scripts/service-seed/internal/wiring"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(argv []string, stdout, stderr *os.File) error {
	fs := flag.NewFlagSet("service-seed", flag.ContinueOnError)
	fs.SetOutput(stderr)
	help := fs.Bool("help", false, "print full usage and exit")
	list := fs.Bool("list", false, "list registered seed sets and exit")
	dotenv := fs.String("dotenv", "", "path to .env (default: presentation .env; merged like service-start)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: service-seed [flags] <set>")
		fmt.Fprintln(stderr, "  Env is loaded like service-start: presentation .env via scripts/service/dotenv, then shell.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(argv); err != nil {
		return err
	}
	if *help {
		fs.Usage()
		return nil
	}

	if *list {
		names := registry.Names()
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintln(stdout, n)
		}
		return nil
	}

	if fs.NArg() != 1 {
		if fs.NArg() == 0 {
			return errors.New("service-seed: missing set name (e.g. demo); use --list or --help")
		}
		return fmt.Errorf("service-seed: want exactly one set name, got %d arguments", fs.NArg())
	}
	name := fs.Arg(0)
	set, ok := registry.Get(name)
	if !ok {
		// After a bare "--", flags are not parsed; "nkd ... -- -help" lands here.
		if name == "-help" || name == "-h" {
			fs.Usage()
			return nil
		}
		return fmt.Errorf("unknown seed set %q (run --list to see available sets)", name)
	}

	env, err := presentationEnv(*dotenv)
	if err != nil {
		return err
	}
	cfg := wiring.ConfigFromEnv(env)
	deps, err := wiring.Build(context.Background(), cfg)
	if err != nil {
		return fmt.Errorf("build seeder deps: %w", err)
	}
	defer deps.Close()

	if err := set.Seed(context.Background(), deps); err != nil {
		return fmt.Errorf("seed %s: %w", name, err)
	}
	fmt.Fprintf(stdout, "seed set %q applied\n", name)
	return nil
}

// presentationEnv loads the same key/value map service-start would pass to a child:
// shell environment with presentation .env applied on top (service-dotenv json).
func presentationEnv(dotenvFlag string) (map[string]string, error) {
	root, err := gitTopLevel()
	if err != nil {
		return nil, fmt.Errorf("git top-level: %w", err)
	}
	path := dotenvFlag
	if path == "" {
		path = filepath.Join(root, "source", "service", "presentation", "service", ".env")
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}

	dotenvDir := filepath.Join(root, "scripts", "service", "dotenv")
	out, err := exec.Command("go", "run", "-C", dotenvDir, ".", "--file", path, "json").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("service-dotenv: %w: %s", err, ee.Stderr)
		}
		return nil, fmt.Errorf("service-dotenv: %w", err)
	}
	var fromFile map[string]string
	if err := json.Unmarshal(out, &fromFile); err != nil {
		return nil, fmt.Errorf("service-dotenv json: %w", err)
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
	return envMap, nil
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}
