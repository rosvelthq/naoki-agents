// Command service-lint runs golangci-lint for every Go module under
// source/service and scripts/, using the repo-root .golangci.yml.
// It only inspects code — it never applies fixes (no --fix).
// Requires golangci-lint on PATH (CI installs it; locally:
// go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest).
//
// Scope: by default every module is linted. Set SERVICE_LINT_BASE to a git
// ref/sha (CI passes the PR base) to lint only the modules touched by the
// diff plus every module that depends on them (a change in A can alter
// staticcheck results in modules that import A). When the diff cannot be
// resolved, or a lint-wide input like .golangci.yml changed, it falls back
// to linting everything.
//
// Modules run in parallel (default: GOMAXPROCS). Override with SERVICE_LINT_JOBS.
package main

import (
	"bufio"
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

func main() {
	root, err := gitTopLevel()
	if err != nil {
		fail(err)
	}
	if _, err := exec.LookPath("golangci-lint"); err != nil {
		fail(fmt.Errorf("golangci-lint not on PATH — install: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"))
	}

	var roots []string
	for _, rel := range lintRoots {
		roots = append(roots, filepath.Join(root, filepath.FromSlash(rel)))
	}
	mods, err := findGoMods(roots...)
	if err != nil {
		fail(err)
	}
	sort.Strings(mods)

	targets, reason := selectModules(root, mods, strings.TrimSpace(os.Getenv("SERVICE_LINT_BASE")))
	sort.Strings(targets)

	jobs := lintJobs()
	fmt.Printf("service-lint: %d of %d module(s), jobs=%d (%s)\n", len(targets), len(mods), jobs, reason)
	if len(targets) == 0 {
		fmt.Println("OK: no modules in scope")
		return
	}

	var failures atomic.Int32
	sem := make(chan struct{}, jobs)
	var wg sync.WaitGroup
	var printMu sync.Mutex

	for _, gomod := range targets {
		moddir := filepath.Dir(gomod)
		rel, err := filepath.Rel(root, moddir)
		if err != nil {
			fail(err)
		}
		rel = filepath.ToSlash(rel)

		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			var buf bytes.Buffer
			fmt.Fprintf(&buf, "==> %s\n", rel)
			// --allow-parallel-runners: without it golangci-lint takes an
			// exclusive file lock on the shared cache and sibling workers abort
			// with "parallel golangci-lint is running".
			cmd := exec.Command("golangci-lint", "run", "--allow-parallel-runners", "--timeout", "5m", "./...")
			cmd.Dir = moddir
			cmd.Stdout = &buf
			cmd.Stderr = &buf
			runErr := cmd.Run()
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

	n := int(failures.Load())
	if n > 0 {
		fail(fmt.Errorf("%d module(s) with lint issues", n))
	}
	fmt.Printf("OK: %d module(s) clean\n", len(targets))
}

// selectModules narrows the go.mod list to what a PR actually needs linted.
// base is a git ref/sha to diff HEAD against; empty means "lint everything".
// It returns the go.mod paths to lint and a human-readable reason for the log.
func selectModules(root string, allMods []string, base string) ([]string, string) {
	if base == "" {
		return allMods, "full scan: SERVICE_LINT_BASE unset"
	}

	changed, err := changedFiles(root, base)
	if err != nil {
		// A shallow clone or unknown base must never silently skip linting.
		return allMods, fmt.Sprintf("full scan: diff against %s failed (%v)", base, err)
	}

	graph, err := buildModGraph(root, allMods)
	if err != nil {
		return allMods, fmt.Sprintf("full scan: module graph failed (%v)", err)
	}

	// Directly-touched modules, plus any lint-wide trigger that forces a full scan.
	seeds := map[string]bool{}
	for _, f := range changed {
		if f == ".golangci.yml" {
			return allMods, "full scan: .golangci.yml changed"
		}
		if dir, ok := graph.owner(f); ok {
			seeds[dir] = true
		}
		// Files outside any module (workflows, docs, root config) cannot change
		// Go lint results, so they add nothing to the scope.
	}
	if len(seeds) == 0 {
		return nil, fmt.Sprintf("nothing to lint for diff against %s", base)
	}

	// Expand to every module that (transitively) depends on a touched one.
	scope := graph.withDependents(seeds)
	out := make([]string, 0, len(scope))
	for dir := range scope {
		out = append(out, filepath.Join(root, filepath.FromSlash(dir), "go.mod"))
	}
	return out, fmt.Sprintf("scoped to diff against %s (%d touched)", base, len(seeds))
}

// changedFiles returns repo-relative slash paths changed between the merge-base
// of base..HEAD and HEAD (three-dot: the PR's own changes, ignoring commits
// that only landed on base since the branch point).
func changedFiles(root, base string) ([]string, error) {
	cmd := exec.Command("git", "diff", "--name-only", base+"...HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var files []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			files = append(files, filepath.ToSlash(line))
		}
	}
	return files, sc.Err()
}

// modGraph maps modules to their internal dependents. Directories are
// repo-relative slash paths (the go.mod's directory).
type modGraph struct {
	dirs       []string            // module dirs, longest first (for owner lookup)
	dependents map[string][]string // module dir -> dirs that import it
}

// owner returns the module directory that owns file (the nearest ancestor
// directory holding a go.mod).
func (g *modGraph) owner(file string) (string, bool) {
	for _, dir := range g.dirs { // longest-first: nested submodules win
		if dir == "." {
			return dir, true
		}
		if file == dir || strings.HasPrefix(file, dir+"/") {
			return dir, true
		}
	}
	return "", false
}

// withDependents returns seeds plus every module transitively depending on them.
func (g *modGraph) withDependents(seeds map[string]bool) map[string]bool {
	scope := map[string]bool{}
	queue := make([]string, 0, len(seeds))
	for dir := range seeds {
		scope[dir] = true
		queue = append(queue, dir)
	}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		for _, dep := range g.dependents[dir] {
			if !scope[dep] {
				scope[dep] = true
				queue = append(queue, dep)
			}
		}
	}
	return scope
}

// buildModGraph parses each module's path and internal requires to build the
// reverse-dependency edges used to expand a lint scope.
func buildModGraph(root string, gomods []string) (*modGraph, error) {
	pathToDir := map[string]string{}  // module path -> repo-relative dir
	requires := map[string][]string{} // repo-relative dir -> required module paths
	dirs := make([]string, 0, len(gomods))

	for _, gomod := range gomods {
		modPath, reqs, err := parseGoMod(gomod)
		if err != nil {
			return nil, err
		}
		dir, err := filepath.Rel(root, filepath.Dir(gomod))
		if err != nil {
			return nil, err
		}
		dir = filepath.ToSlash(dir)
		dirs = append(dirs, dir)
		if modPath != "" {
			pathToDir[modPath] = dir
		}
		requires[dir] = reqs
	}

	dependents := map[string][]string{}
	for dir, reqs := range requires {
		for _, req := range reqs {
			if depDir, ok := pathToDir[req]; ok { // internal edge: dir imports depDir
				dependents[depDir] = append(dependents[depDir], dir)
			}
		}
	}

	// Longest dir first so owner() resolves nested submodules to the inner module.
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	return &modGraph{dirs: dirs, dependents: dependents}, nil
}

// parseGoMod extracts the module path and the module paths it requires.
// It is a line scanner, not a full go.mod parser: enough for our internal
// require/replace wiring without pulling in golang.org/x/mod.
func parseGoMod(gomod string) (modPath string, requires []string, err error) {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return "", nil, err
	}
	inRequireBlock := false
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if i := strings.Index(line, "//"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "module "):
			modPath = strings.TrimSpace(strings.TrimPrefix(line, "module "))
		case line == "require (":
			inRequireBlock = true
		case inRequireBlock && line == ")":
			inRequireBlock = false
		case inRequireBlock:
			if p := firstField(line); p != "" {
				requires = append(requires, p)
			}
		case strings.HasPrefix(line, "require "):
			if p := firstField(strings.TrimPrefix(line, "require ")); p != "" {
				requires = append(requires, p)
			}
		}
	}
	return modPath, requires, sc.Err()
}

func firstField(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func lintJobs() int {
	if v := strings.TrimSpace(os.Getenv("SERVICE_LINT_JOBS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			fail(fmt.Errorf("SERVICE_LINT_JOBS must be a positive integer, got %q", v))
		}
		return n
	}
	n := runtime.GOMAXPROCS(0)
	if n < 1 {
		return 1
	}
	return n
}

// lintRoots are every tree whose modules must be linted. The destination trees
// of the services migration are listed before they exist, so the first service
// is not born unlinted.
var lintRoots = []string{
	"source/service",
	"source/services",
	"source/host",
	"source/platform",
	"scripts",
}

func findGoMods(roots ...string) ([]string, error) {
	var out []string
	for _, base := range roots {
		// A tree that does not exist yet is not an error.
		if _, err := os.Stat(base); errors.Is(err, fs.ErrNotExist) {
			continue
		}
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
