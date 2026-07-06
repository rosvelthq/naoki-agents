// Command service-lint runs golangci-lint for every Go module under
// source/service and scripts/, using the repo-root .golangci.yml.
// Requires golangci-lint on PATH (CI installs it; locally:
// go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest).
package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	root, err := gitTopLevel()
	if err != nil {
		fail(err)
	}
	if _, err := exec.LookPath("golangci-lint"); err != nil {
		fail(fmt.Errorf("golangci-lint not on PATH — install: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"))
	}

	mods, err := findGoMods(
		filepath.Join(root, "source", "service"),
		filepath.Join(root, "scripts"),
	)
	if err != nil {
		fail(err)
	}
	sort.Strings(mods)

	failures := 0
	for _, gomod := range mods {
		moddir := filepath.Dir(gomod)
		rel, err := filepath.Rel(root, moddir)
		if err != nil {
			fail(err)
		}
		fmt.Printf("==> %s\n", filepath.ToSlash(rel))
		cmd := exec.Command("golangci-lint", "run", "--timeout", "5m", "./...")
		cmd.Dir = moddir
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			failures++
		}
	}
	if failures > 0 {
		fail(fmt.Errorf("%d module(s) with lint issues", failures))
	}
	fmt.Printf("OK: %d module(s) clean\n", len(mods))
}

func findGoMods(roots ...string) ([]string, error) {
	var out []string
	for _, base := range roots {
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == "node_modules" || name == "vendor" {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Name() == "go.mod" {
				out = append(out, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "service-lint: %v\n", err)
	os.Exit(1)
}
