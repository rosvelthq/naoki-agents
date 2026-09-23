// Command service-test runs Go unit tests for every module under source/service,
// source/services, source/host, source/platform, source/metalnode and
// source/naokipod.
// Presentation/service uses go list + e2e path exclusion (same behavior as legacy CI shell).
//
// Modules run in parallel (default: GOMAXPROCS). Override with SERVICE_TEST_JOBS.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

const presentationRel = "source/service/presentation/service"

// moduleRoots are every tree that holds Go modules to test. The destination
// trees of the services migration are listed before they exist: a runner scoped
// to source/service only is how a new service lands with no tests in CI.
var moduleRoots = []string{
	"source/service",
	"source/services",
	"source/host",
	"source/platform",
	"source/metalnode",
	"source/naokipod",
}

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
	var mods []string
	for _, rel := range moduleRoots {
		base := filepath.Join(root, filepath.FromSlash(rel))
		found, err := findGoMods(base)
		if err != nil {
			return err
		}
		mods = append(mods, found...)
	}
	sort.Strings(mods)

	jobs := testJobs()
	fmt.Printf("service-test: %d module(s), jobs=%d\n", len(mods), jobs)

	var failures atomic.Int32
	sem := make(chan struct{}, jobs)
	var wg sync.WaitGroup
	var printMu sync.Mutex

	for _, gomod := range mods {
		moddir := filepath.Dir(gomod)
		rel, err := filepath.Rel(root, moddir)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			var buf bytes.Buffer
			fmt.Fprintf(&buf, "==> %s\n", rel)
			var runErr error
			if rel == presentationRel {
				runErr = testPresentation(moddir, &buf)
			} else {
				runErr = goTest(moddir, &buf, "./...")
			}
			if runErr != nil {
				failures.Add(1)
				fmt.Fprintf(&buf, "FAIL: %s: %v\n", rel, runErr)
			}

			out := buf.Bytes()
			printMu.Lock()
			os.Stdout.Write(out)
			if len(out) == 0 || out[len(out)-1] != '\n' {
				fmt.Fprintln(os.Stdout)
			}
			printMu.Unlock()
		}()
	}
	wg.Wait()

	if n := int(failures.Load()); n != 0 {
		return fmt.Errorf("FAILED: %d module(s) had test failures", n)
	}
	return nil
}

func testJobs() int {
	if v := strings.TrimSpace(os.Getenv("SERVICE_TEST_JOBS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			fmt.Fprintf(os.Stderr, "service-test: SERVICE_TEST_JOBS must be a positive integer, got %q\n", v)
			os.Exit(1)
		}
		return n
	}
	if n := runtime.GOMAXPROCS(0); n > 1 {
		return n
	}
	return 1
}

func findGoMods(root string) ([]string, error) {
	// A tree that does not exist yet is not an error: the destination layout
	// grows one service at a time.
	if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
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

func testPresentation(moddir string, out *bytes.Buffer) error {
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
		return goTest(moddir, out, ".")
	}
	return goTest(moddir, out, filtered...)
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

func goTest(dir string, out *bytes.Buffer, pkgs ...string) error {
	args := append([]string{"test", "-count=1"}, pkgs...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd.Run()
}
