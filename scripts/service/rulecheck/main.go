// Command service-rulecheck enforces the architecture rules that a parser can
// see (docs/source/service/rules/): forbidden import directions, forbidden
// file and dir names, use case tree shape, leaves without a test, and the
// service-locator ban outside the composition root. It covers both trees of
// the services migration — source/service/ on its way out and
// source/services/ + host/ + platform/ on its way in — so the destination
// layout cannot accumulate debt while it grows.
//
// Violations that predate a rule live in baseline.txt; the command fails only
// on NEW violations, so the baseline shrinks over time and CI blocks
// regressions.
//
//	go run -C scripts/service/rulecheck .            # check against baseline
//	go run -C scripts/service/rulecheck . -update    # rewrite baseline from current state
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const baselineFile = "baseline.txt"

// Trees the checker walks. One that does not exist yet is skipped: the
// destination layout grows a service at a time, and source/service/ is meant
// to disappear at the end of the migration.
var walkRoots = []string{
	"source/service",
	"source/services",
	"source/host",
	"source/platform",
}

// Import path prefixes the direction rules match on.
const (
	impLegacy   = "naokiagents/service/" // the tree being strangled (singular)
	impUsecases = "naokiagents/service/core/application/usecases/"
	impServices = "naokiagents/service/core/application/services/"
	impPortsOut = "naokiagents/service/core/ports/output"
	impDI       = "naokiagents/service/infrastructure/di"
)

// Repo-relative path prefixes that scope each rule. A rule that does not name
// its scope here applies to everything the walk reaches.
const (
	dirCore        = "source/service/core/"
	dirAppLibrary  = "source/service/core/application/library/"
	dirUsecases    = "source/service/core/application/usecases/"
	dirAdapters    = "source/service/adapters/"
	dirLegacyRoot  = "source/service/presentation/"
	dirNewServices = "source/services/"
	dirHost        = "source/host/"
	dirPlatform    = "source/platform/"
)

// Violation is one broken rule at one location.
type Violation struct {
	Rule   string // stable rule id
	Path   string // repo-relative file or directory
	Detail string // e.g. the offending import path
}

func (v Violation) Key() string {
	if v.Detail == "" {
		return v.Rule + "\t" + v.Path
	}
	return v.Rule + "\t" + v.Path + "\t" + v.Detail
}

// service is one directory under source/services/: a unit of the destination
// layout.
type service struct {
	Name   string // directory name, which is also its root file's base name
	Dir    string // repo-relative directory
	Module string // module path from its go.mod, or the conventional mirror of Dir
}

// crossing is one import that carries a service-to-service edge, remembered
// with its site so the cycle rule can key on a file instead of a graph node.
type crossing struct {
	From, To  string
	File, Imp string
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func main() {
	fs := flag.NewFlagSet("service-rulecheck", flag.ExitOnError)
	update := fs.Bool("update", false, "rewrite baseline.txt from the current tree")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}

	root, err := gitTopLevel()
	if err != nil {
		fail(err)
	}

	violations, err := Collect(root)
	if err != nil {
		fail(err)
	}

	baselinePath := filepath.Join(root, "scripts", "service", "rulecheck", baselineFile)
	if *update {
		if err := writeBaseline(baselinePath, violations); err != nil {
			fail(err)
		}
		fmt.Printf("OK: baseline rewritten with %d entries\n", len(violations))
		return
	}

	baseline, err := readBaseline(baselinePath)
	if err != nil {
		fail(err)
	}

	fresh, fixed := Diff(violations, baseline)
	for _, v := range fixed {
		fmt.Printf("note: baseline entry fixed, run -update to shrink it: %s\n", v)
	}
	if len(fresh) > 0 {
		fmt.Fprintf(os.Stderr, "%d new rule violation(s):\n", len(fresh))
		for _, v := range fresh {
			fmt.Fprintf(os.Stderr, "  [%s] %s", v.Rule, v.Path)
			if v.Detail != "" {
				fmt.Fprintf(os.Stderr, " -> %s", v.Detail)
			}
			fmt.Fprintln(os.Stderr)
		}
		fmt.Fprintln(os.Stderr, "rules: docs/source/service/rules/ — fix the violation or discuss the rule; do not add to baseline.txt silently")
		os.Exit(1)
	}
	// The live count is what the tree has, and it is the only number worth reporting
	// debt with. Subtracting the fixed entries was wrong twice over: they are baseline
	// lines that no longer match anything, so they were never in this total, and the
	// result understated the live debt by exactly the number of fixes not yet written
	// to the file — which is how a commit message came to claim a baseline shrank when
	// only the live count had moved.
	fmt.Printf("OK: no new violations (%d live)\n", len(violations))
	if len(fixed) > 0 {
		fmt.Printf("baseline.txt carries %d entr%s that no longer match; run -update to shrink it to %d\n",
			len(fixed), plural(len(fixed), "y", "ies"), len(violations))
	}
}

// Collect walks every tree of the migration and returns each rule violation
// found, sorted and deduplicated so the baseline is stable across runs.
func Collect(root string) ([]Violation, error) {
	services, err := discoverServices(root)
	if err != nil {
		return nil, err
	}
	// serviceOf maps an import path to the service that owns it.
	serviceOf := func(imp string) (service, bool) {
		for _, s := range services {
			if imp == s.Module || strings.HasPrefix(imp, s.Module+"/") {
				return s, true
			}
		}
		return service{}, false
	}

	out := serviceShapeViolations(root, services)
	edges := map[string][]string{}
	var crossings []crossing

	trees := 0
	for _, tree := range walkRoots {
		abs := filepath.Join(root, filepath.FromSlash(tree))
		if _, err := os.Stat(abs); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		trees++
		err := filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel := filepath.ToSlash(strings.TrimPrefix(p, root+string(filepath.Separator)))

			if d.IsDir() {
				switch d.Name() {
				case "testdata", "node_modules":
					return fs.SkipDir
				case "helpers", "utilities":
					// RAP-01: shared mechanics live in library/, never in a
					// folder named for being a junk drawer.
					if strings.HasPrefix(rel, dirCore) {
						out = append(out, Violation{Rule: "forbidden-dir-name", Path: rel})
					}
				}
				return nil
			}
			if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}

			// RSC-02: a service package root file is {service}_service.go.
			if strings.Contains(rel, "/application/services/") && d.Name() == "service.go" {
				out = append(out, Violation{Rule: "service-root-filename", Path: rel})
			}
			out = append(out, usecaseShapeViolations(rel, filepath.Dir(p))...)

			src, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), p, src, parser.SkipObjectResolution)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			imports := fileImports(file)
			out = append(out, importViolations(rel, imports)...)
			out = append(out, serviceLocatorViolations(rel, src, file)...)

			owner := ownerService(rel)
			out = append(out, newTreeViolations(rel, imports)...)
			out = append(out, serviceSliceViolations(rel, filepath.Dir(p), imports, owner, services)...)
			out = append(out, concreteOutsideHost(rel, file, serviceOf, owner)...)
			if owner != "" {
				for _, imp := range imports {
					dep, ok := serviceOf(imp)
					if !ok || dep.Name == owner {
						continue
					}
					edges[owner] = append(edges[owner], dep.Name)
					crossings = append(crossings, crossing{From: owner, To: dep.Name, File: rel, Imp: imp})
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if trees == 0 {
		return nil, fmt.Errorf("no source tree found under %s (looked for %s)", root, strings.Join(walkRoots, ", "))
	}

	out = append(out, graphCycleViolations(edges, crossings)...)

	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return dedupe(out), nil
}

// importViolations applies the import-direction rules to one file.
func importViolations(rel string, imports []string) []Violation {
	inUsecases := strings.Contains(rel, "/application/usecases/")
	inServices := strings.Contains(rel, "/application/services/")
	inPresentation := strings.HasPrefix(rel, dirLegacyRoot)
	inAppLibrary := strings.HasPrefix(rel, dirAppLibrary)
	inAdapters := strings.HasPrefix(rel, dirAdapters)
	inCore := strings.HasPrefix(rel, dirCore)

	var out []Violation
	for _, imp := range imports {
		switch {
		case inAppLibrary && strings.HasPrefix(imp, impPortsOut):
			// RAP-01: library is stateless mechanics and factories. Holding a
			// port makes it orchestration, which belongs to a use case.
			out = append(out, Violation{Rule: "library-imports-port", Path: rel, Detail: imp})
		case inAppLibrary && strings.HasPrefix(imp, impServices):
			// RAP-01, textually: "core/application/library/ MUST NOT import
			// use case leaves or concrete service packages". Most of these
			// point at services/agentloop — the coupling that has to break
			// when agents becomes a service of its own.
			out = append(out, Violation{Rule: "library-imports-service", Path: rel, Detail: imp})
		case inAppLibrary && strings.HasPrefix(imp, impUsecases):
			// RAP-01 scope law: the widest library must not reach back into
			// the narrowest layer above it.
			out = append(out, Violation{Rule: "library-imports-usecase", Path: rel, Detail: imp})
		case inAdapters && strings.HasPrefix(imp, impServices):
			// RSC-03 states this for application callers ("MUST NOT import the
			// concrete service package"); the direction is the same for an
			// adapter, which enters through a use case. The adapter-side rule
			// (RAD) is still a TODO in docs/source/service/rules/TODO.md — this
			// check measures the debt meanwhile.
			out = append(out, Violation{Rule: "adapter-imports-service", Path: rel, Detail: imp})
		case inUsecases && strings.HasPrefix(imp, impServices):
			// RSC-03: use cases must depend on interfaces/, not concrete services.
			out = append(out, Violation{Rule: "usecase-imports-concrete-service", Path: rel, Detail: imp})
		case inServices && strings.HasPrefix(imp, impUsecases):
			// RSC-02: dependency direction is usecase -> service, never back.
			out = append(out, Violation{Rule: "service-imports-usecase", Path: rel, Detail: imp})
		case inUsecases && strings.HasPrefix(imp, impUsecases) && !strings.Contains(imp, "/library"):
			// RAP-02: usecase -> usecase composition is forbidden; extract a service.
			out = append(out, Violation{Rule: "usecase-imports-usecase", Path: rel, Detail: imp})
		case inPresentation && strings.HasPrefix(imp, impUsecases) && strings.Contains(imp, "/library"):
			// A use case's library/ is its own internals: helpers factored out of
			// one capability, not an API anybody outside it should read. A
			// presentation layer that reaches in depends on the shape of somebody
			// else's implementation, and the module graph follows it -- the CLI
			// imported the whole ticket execution pipeline to use one struct, of
			// whose ten fields it read two.
			//
			// Importing a use case itself stays allowed: that is what a
			// composition root does, and presentation/service does it four times
			// on purpose. This rule is only about the library/ underneath one.
			out = append(out, Violation{Rule: "presentation-imports-usecase-library", Path: rel, Detail: imp})
		case inCore && imp == "log":
			// Core logs through output.Logger, not the stdlib global logger.
			out = append(out, Violation{Rule: "core-imports-log", Path: rel, Detail: imp})
		}
	}
	return out
}

// newTreeViolations reports the destination tree reaching back into the tree
// being strangled. The strangler only terminates if the arrow points one way:
// the old tree calls the new one through a bridge adapter, and the new one
// never calls the old one. The day a new service needs a type and finds it in
// source/service/, importing it drags the whole old tree into the new go.mod
// and the extraction never finishes.
func newTreeViolations(rel string, imports []string) []Violation {
	if !inNewTree(rel) {
		return nil
	}
	var out []Violation
	for _, imp := range imports {
		if strings.HasPrefix(imp, impLegacy) {
			out = append(out, Violation{Rule: "new-imports-legacy", Path: rel, Detail: imp})
		}
	}
	return out
}

// serviceSliceViolations applies the shape of a service in the new tree that
// workers ignored twice when it lived only in prose (conversations L6,
// 2026-10-02): the root package is the contract and holds no implementation;
// a slice's policy (execute.go) does no I/O; and a slice has its test.
//
//   - service-root-implementation: a file of the service's root package
//     imports its own internal/ or database/sql. The implementation belongs in
//     a sibling package (ecosystem/docker, conversations/postgres), which can
//     import internal/ while the root stays the contract others read.
//   - execute-imports-io: an execute.go imports database/sql, net/http or a
//     driver. SQL goes in the slice's postgres.go behind the slice's port.
//   - service-slice-without-test: a directory with execute.go has no
//     execute_test.go next to it.
func serviceSliceViolations(rel, dir string, imports []string, owner string, services []service) []Violation {
	if owner == "" {
		return nil
	}
	var svc service
	for _, s := range services {
		if s.Name == owner {
			svc = s
		}
	}
	var out []Violation
	if svc.Dir != "" && path.Dir(rel) == svc.Dir {
		for _, imp := range imports {
			if imp == "database/sql" || imp == svc.Module+"/internal" || strings.HasPrefix(imp, svc.Module+"/internal/") {
				out = append(out, Violation{Rule: "service-root-implementation", Path: rel, Detail: imp})
			}
		}
	}
	if path.Base(rel) != "execute.go" {
		return out
	}
	for _, imp := range imports {
		switch imp {
		case "database/sql", "net/http", "github.com/lib/pq", "github.com/jackc/pgx/v5":
			out = append(out, Violation{Rule: "execute-imports-io", Path: rel, Detail: imp})
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "execute_test.go")); errors.Is(err, fs.ErrNotExist) {
		out = append(out, Violation{Rule: "service-slice-without-test", Path: path.Dir(rel)})
	}
	return out
}

// concreteOutsideHost reports naming another service's concrete constructor
// outside the composition root: only host/ builds concrete types (README §Las
// cuatro reglas, #2), everyone else declares a narrow port and receives it.
//
// What a parser can see is the constructor — New… on another service's package
// — which is how a concrete type actually enters a consumer. Naming that
// service's contract types is allowed and is not a constructor: a narrow port
// says Provision(ctx, ecosystem.Spec) precisely so the caller never builds one.
//
// Scoped to the new tree. source/service/ is excluded on purpose: the bridge
// adapter that step 02 installs (adapters/environments/microvm/ calling
// ecosystem.NewRemote) is the intended seam, wired by the old tree's own DI.
func concreteOutsideHost(rel string, file *ast.File, serviceOf func(string) (service, bool), owner string) []Violation {
	if !inNewTree(rel) || strings.HasPrefix(rel, dirHost) {
		return nil
	}
	locals := map[string]service{}
	for _, imp := range file.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		dep, ok := serviceOf(p)
		if !ok || dep.Name == owner {
			continue
		}
		name := path.Base(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "_" || name == "." {
			continue
		}
		locals[name] = dep
	}
	if len(locals) == 0 {
		return nil
	}

	var out []Violation
	seen := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || !strings.HasPrefix(sel.Sel.Name, "New") {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		dep, ok := locals[id.Name]
		if !ok {
			return true
		}
		if detail := dep.Name + "." + sel.Sel.Name; !seen[detail] {
			seen[detail] = true
			out = append(out, Violation{Rule: "concrete-outside-host", Path: rel, Detail: detail})
		}
		return true
	})
	return out
}

// graphCycleViolations reports the import that closes a cycle between
// services: A -> B where B already reaches A (README §Las cuatro reglas, #3).
// Keyed on the file and the import, like every other direction rule, so the
// entry survives unrelated edits and never depends on traversal order.
func graphCycleViolations(edges map[string][]string, crossings []crossing) []Violation {
	var out []Violation
	for _, c := range crossings {
		if reaches(edges, c.To, c.From) {
			out = append(out, Violation{Rule: "service-graph-cycle", Path: c.File, Detail: c.Imp})
		}
	}
	return out
}

// reaches reports whether from can get to target by following service imports.
func reaches(edges map[string][]string, from, target string) bool {
	seen := map[string]bool{}
	stack := []string{from}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == target {
			return true
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		stack = append(stack, edges[n]...)
	}
	return false
}

// serviceShapeViolations reports a service with no public API. The root package
// file is the service's entire declared surface (README §La forma de un
// servicio); without it there is nothing for a consumer to depend on, and
// internal/ is reachable only by the service itself anyway.
//
// Nothing here checks access to another service's internal/: the Go compiler
// already refuses it. A rule for that would be redundant and would suggest the
// guarantee comes from this checker.
func serviceShapeViolations(root string, services []service) []Violation {
	var out []Violation
	for _, s := range services {
		api := filepath.Join(root, filepath.FromSlash(s.Dir), s.Name+".go")
		if _, err := os.Stat(api); errors.Is(err, fs.ErrNotExist) {
			out = append(out, Violation{Rule: "service-shape", Path: s.Dir, Detail: s.Name + ".go"})
		}
	}
	return out
}

// discoverServices lists the destination services. Each module path comes from
// the service's own go.mod, so the import rules do not depend on guessing a
// naming convention before step 02 picks one; a service without go.mod yet
// falls back to the mirror of its directory, which every module in this repo
// follows.
func discoverServices(root string) ([]service, error) {
	dir := filepath.Join(root, filepath.FromSlash(dirNewServices))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var out []service
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		s := service{Name: e.Name(), Dir: dirNewServices + e.Name()}
		s.Module = "naokiagents/" + strings.TrimPrefix(s.Dir, "source/")
		mod, ok, err := modulePath(filepath.Join(dir, e.Name(), "go.mod"))
		if err != nil {
			return nil, err
		}
		if ok {
			s.Module = mod
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func modulePath(goMod string) (string, bool, error) {
	data, err := os.ReadFile(goMod)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(rest), true, nil
		}
	}
	return "", false, nil
}

// ownerService names the service a file belongs to, or "" outside services/.
func ownerService(rel string) string {
	if !strings.HasPrefix(rel, dirNewServices) {
		return ""
	}
	name, _, _ := strings.Cut(strings.TrimPrefix(rel, dirNewServices), "/")
	return name
}

func inNewTree(rel string) bool {
	return strings.HasPrefix(rel, dirNewServices) ||
		strings.HasPrefix(rel, dirHost) ||
		strings.HasPrefix(rel, dirPlatform)
}

// usecaseShapeViolations applies the rules a use case leaf's own files reveal:
// where the leaf sits (RUC-01) and whether it has a test (RUC-02). Both are
// keyed on the leaf directory, so the entry survives edits inside the leaf.
func usecaseShapeViolations(rel, dir string) []Violation {
	if !strings.HasPrefix(rel, dirUsecases) || !strings.HasSuffix(rel, "_execute.go") {
		return nil
	}
	leaf := path.Dir(rel)
	var out []Violation

	// RUC-01: exactly {module}/{resources|capabilities}/{subject}/{usecase}.
	segments := strings.Split(strings.TrimPrefix(leaf, dirUsecases), "/")
	if len(segments) != 4 || (segments[1] != "resources" && segments[1] != "capabilities") {
		out = append(out, Violation{Rule: "usecase-tree-shape", Path: leaf})
	}

	// RUC-02: the five root files of a leaf include {prefix}_test.go.
	prefix := strings.TrimSuffix(path.Base(rel), "_execute.go")
	if _, err := os.Stat(filepath.Join(dir, prefix+"_test.go")); errors.Is(err, fs.ErrNotExist) {
		out = append(out, Violation{Rule: "slice-without-test", Path: leaf, Detail: prefix})
	}
	return out
}

// serviceLocatorViolations reports resolving dependencies from the DI container
// outside the composition root. presentation/ wires the graph; everywhere else
// takes its dependencies as parameters, or the graph is unreviewable. core/ is
// already blocked from importing the container by depguard (.golangci.yml
// core-inward-only), so this covers adapters/ and infrastructure/. The rule it
// will cite once written is RBO (docs/source/service/rules/TODO.md).
//
// Keyed on the file, not the call site: a line number would churn the baseline
// on every edit above it.
func serviceLocatorViolations(rel string, src []byte, file *ast.File) []Violation {
	if strings.HasPrefix(rel, dirLegacyRoot) || !bytes.Contains(src, []byte("MustGet")) {
		return nil
	}
	local, ok := diLocalName(file)
	if !ok {
		return nil
	}
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "MustGet" {
			return !found
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == local {
			found = true
		}
		return !found
	})
	if !found {
		return nil
	}
	return []Violation{{Rule: "adapter-service-locator", Path: rel, Detail: local + ".MustGet"}}
}

// diLocalName returns the name the file uses for the DI package, so an alias
// is caught and a lookalike selector (goxdi.MustGet) is not.
func diLocalName(file *ast.File) (string, bool) {
	for _, imp := range file.Imports {
		if strings.Trim(imp.Path.Value, `"`) != impDI {
			continue
		}
		if imp.Name == nil {
			return "di", true
		}
		if name := imp.Name.Name; name != "_" && name != "." {
			return name, true
		}
	}
	return "", false
}

// Diff splits current violations into new-vs-baseline and reports baseline
// entries that no longer occur.
func Diff(current []Violation, baseline map[string]bool) (fresh []Violation, fixed []string) {
	seen := make(map[string]bool, len(current))
	for _, v := range current {
		seen[v.Key()] = true
		if !baseline[v.Key()] {
			fresh = append(fresh, v)
		}
	}
	for k := range baseline {
		if !seen[k] {
			fixed = append(fixed, k)
		}
	}
	sort.Strings(fixed)
	return fresh, fixed
}

// dedupe drops repeated keys from a sorted slice: directory-keyed rules fire
// once per file in the directory.
func dedupe(sorted []Violation) []Violation {
	out := sorted[:0]
	var last string
	for i, v := range sorted {
		if key := v.Key(); i == 0 || key != last {
			out = append(out, v)
			last = key
		}
	}
	return out
}

func fileImports(file *ast.File) []string {
	out := make([]string, 0, len(file.Imports))
	for _, imp := range file.Imports {
		out = append(out, strings.Trim(imp.Path.Value, `"`))
	}
	return out
}

func readBaseline(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]bool{}, nil
		}
		return nil, err
	}
	out := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out[line] = true
	}
	return out, nil
}

func writeBaseline(path string, violations []Violation) error {
	var b strings.Builder
	b.WriteString("# Known rule violations, frozen so CI only blocks NEW ones.\n")
	b.WriteString("# This file may only shrink: fix entries to remove them, never add one.\n")
	b.WriteString("# A new violation is a CI failure, not a baseline entry.\n")
	b.WriteString("# The destination tree (source/services, host, platform) has no entries\n")
	b.WriteString("# here and must keep none: its rules were written while it was empty.\n")
	b.WriteString("# Regenerate after fixing: go run -C scripts/service/rulecheck . -update\n")
	for _, v := range violations {
		b.WriteString(v.Key())
		b.WriteString("\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "service-rulecheck: %v\n", err)
	os.Exit(1)
}
