// Command service-test runs Go unit tests for every module under source/service.
// Presentation/service uses go list + e2e path exclusion (same behavior as legacy CI shell).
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

const presentationRel = "source/service/presentation/service"

func main() {
	root, err := gitTopLevel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "service-test: %v\n", err)
		os.Exit(1)
	}
	if err := runAll(root); err != nil {
		fmt.Fprintf(os.Stderr, "service-test: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("OK: all modules passed")
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func runAll(root string) error {
	base := filepath.Join(root, "source", "service")
	mods, err := findGoMods(base)
	if err != nil {
		return err
	}
	sort.Strings(mods)

	failures := 0
	for _, gomod := range mods {
		moddir := filepath.Dir(gomod)
		rel, err := filepath.Rel(root, moddir)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		fmt.Printf("==> %s\n", rel)

		var runErr error
		if rel == presentationRel {
			runErr = testPresentation(moddir)
		} else {
			runErr = goTest(moddir, "./...")
		}
		if runErr != nil {
			failures++
		}
		fmt.Println()
	}

	if failures != 0 {
		return fmt.Errorf("FAILED: %d module(s) had test failures", failures)
	}
	return nil
}

func findGoMods(root string) ([]string, error) {
	var out []string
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
	return out, err
}

func testPresentation(moddir string) error {
	pkgs, err := goListPackages(moddir)
	if err != nil {
		return err
	}
	var filtered []string
	for _, line := range pkgs {
		if excludeE2EPackage(line) {
			continue
		}
		filtered = append(filtered, line)
	}
	if len(filtered) == 0 {
		return goTest(moddir, ".")
	}
	return goTest(moddir, filtered...)
}

func goListPackages(moddir string) ([]string, error) {
	cmd := exec.Command("go", "list", "./...")
	cmd.Dir = moddir
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var pkgs []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			pkgs = append(pkgs, line)
		}
	}
	return pkgs, nil
}

func excludeE2EPackage(importPath string) bool {
	return strings.Contains(importPath, "/e2e/") || strings.HasSuffix(importPath, "/e2e")
}

func goTest(dir string, pkgs ...string) error {
	args := append([]string{"test", "-count=1"}, pkgs...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
