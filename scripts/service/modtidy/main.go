// Command service-modtidy runs go mod tidy for Go modules under source/service and scripts/.
//
// Usage:
//
//	go run -C scripts/service/modtidy .          # tidy all modules (fix)
//	go run -C scripts/service/modtidy . -check     # tidy + fail if go.mod/go.sum drift
//	go run -C scripts/service/modtidy . -check -staged  # pre-commit: only staged modules
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	fs := flag.NewFlagSet("service-modtidy", flag.ExitOnError)
	check := fs.Bool("check", false, "exit 1 when go mod tidy changes any go.mod or go.sum")
	staged := fs.Bool("staged", false, "only modules touched by staged files (implies paths from git index)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: service-modtidy [-check] [-staged]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 {
		fs.Usage()
		os.Exit(2)
	}

	root, err := gitTopLevel()
	if err != nil {
		fail(err)
	}

	mods, err := modulesToTidy(root, *staged)
	if err != nil {
		fail(err)
	}
	if len(mods) == 0 {
		fmt.Println("OK: no Go modules to tidy")
		return
	}

	sort.Strings(mods)
	for _, gomod := range mods {
		moddir := filepath.Dir(gomod)
		rel, err := filepath.Rel(root, moddir)
		if err != nil {
			fail(err)
		}
		fmt.Printf("==> %s\n", filepath.ToSlash(rel))
		if err := goModTidy(moddir); err != nil {
			fail(fmt.Errorf("%s: %w", rel, err))
		}
	}

	if !*check {
		fmt.Printf("OK: tidied %d module(s)\n", len(mods))
		return
	}

	changed, err := changedGoDepFiles(root)
	if err != nil {
		fail(err)
	}
	if len(changed) > 0 {
		for _, f := range changed {
			fmt.Fprintf(os.Stderr, "  %s\n", f)
		}
		fail(fmt.Errorf("go.mod/go.sum out of date — run: go run -C scripts/service/modtidy ."))
	}
	fmt.Printf("OK: %d module(s) tidy\n", len(mods))
}

// tidyRoots are every tree whose modules must stay tidy. The destination trees
// of the services migration are listed before they exist, so a new service
// cannot land with an untidy go.mod that CI never looks at.
var tidyRoots = []string{
	"source/service",
	"source/services",
	"source/host",
	"source/platform",
	"scripts",
}

func modulesToTidy(root string, stagedOnly bool) ([]string, error) {
	var roots []string
	for _, rel := range tidyRoots {
		roots = append(roots, filepath.Join(root, filepath.FromSlash(rel)))
	}
	all, err := findGoMods(roots...)
	if err != nil {
		return nil, err
	}
	if !stagedOnly {
		return all, nil
	}

	stagedFiles, err := gitStagedFiles(root)
	if err != nil {
		return nil, err
	}
	if len(stagedFiles) == 0 {
		return nil, nil
	}

	byDir := make(map[string]bool, len(all))
	for _, gomod := range all {
		byDir[filepath.Dir(gomod)] = true
	}

	selected := make(map[string]bool)
	for _, rel := range stagedFiles {
		rel = filepath.ToSlash(rel)
		if !isGoDepRelevant(rel) {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		dir := abs
		if !strings.HasSuffix(rel, "/") {
			dir = filepath.Dir(abs)
		}
		for dir != root && dir != "." {
			if byDir[dir] {
				selected[dir] = true
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}

	out := make([]string, 0, len(selected))
	for dir := range selected {
		out = append(out, filepath.Join(dir, "go.mod"))
	}
	return out, nil
}

func isGoDepRelevant(path string) bool {
	switch {
	case strings.HasSuffix(path, ".go"):
		return true
	case strings.HasSuffix(path, "go.mod"), strings.HasSuffix(path, "go.sum"):
		return true
	default:
		return false
	}
}

func findGoMods(roots ...string) ([]string, error) {
	var out []string
	for _, root := range roots {
		// A tree that does not exist yet is not an error.
		if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				switch d.Name() {
				case "vendor", ".git":
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Base(path) == "go.mod" {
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

func goModTidy(dir string) error {
	cmd := exec.Command("go", "mod", "tidy", "-C", dir)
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

func gitStagedFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "diff", "--cached", "--name-only", "--diff-filter=ACMR")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}

func changedGoDepFiles(root string) ([]string, error) {
	args := append([]string{"diff", "--name-only", "--"}, tidyRoots...)
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasSuffix(line, "go.mod") || strings.HasSuffix(line, "go.sum") {
			changed = append(changed, line)
		}
	}
	sort.Strings(changed)
	return changed, nil
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "service-modtidy: %v\n", err)
	os.Exit(1)
}
