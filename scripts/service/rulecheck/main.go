// Command service-rulecheck enforces the architecture rules that grep can
// see (docs/source/service/rules/): forbidden import directions and
// forbidden file/dir names. Violations that predate the check live in
// baseline.txt; the command fails only on NEW violations, so the baseline
// shrinks over time and CI blocks regressions.
//
//	go run -C scripts/service/rulecheck .            # check against baseline
//	go run -C scripts/service/rulecheck . -update    # rewrite baseline from current state
package main

import (
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const baselineFile = "baseline.txt"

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
	fmt.Printf("OK: no new violations (%d baselined)\n", len(violations)-len(fixed))
}

// Collect walks source/service and returns every rule violation found.
func Collect(root string) ([]Violation, error) {
	var out []Violation

	core := filepath.Join(root, "source", "service", "core")
	err := filepath.WalkDir(core, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))

		if d.IsDir() {
			name := d.Name()
			if name == "helpers" || name == "utilities" {
				out = append(out, Violation{Rule: "forbidden-dir-name", Path: rel})
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		if strings.Contains(rel, "/application/services/") && d.Name() == "service.go" {
			out = append(out, Violation{Rule: "service-root-filename", Path: rel})
		}

		imports, err := fileImports(path)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		out = append(out, importViolations(rel, imports)...)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out, nil
}

// importViolations applies the import-direction rules to one file.
func importViolations(rel string, imports []string) []Violation {
	const (
		usecases = "naokiagents/service/core/application/usecases/"
		services = "naokiagents/service/core/application/services/"
	)
	inUsecases := strings.Contains(rel, "/application/usecases/")
	inServices := strings.Contains(rel, "/application/services/")
	inCore := strings.Contains(rel, "source/service/core/")

	var out []Violation
	for _, imp := range imports {
		switch {
		case inUsecases && strings.HasPrefix(imp, services):
			// RSC-03: use cases must depend on interfaces/, not concrete services.
			out = append(out, Violation{Rule: "usecase-imports-concrete-service", Path: rel, Detail: imp})
		case inServices && strings.HasPrefix(imp, usecases):
			// RSC-02: dependency direction is usecase -> service, never back.
			out = append(out, Violation{Rule: "service-imports-usecase", Path: rel, Detail: imp})
		case inUsecases && strings.HasPrefix(imp, usecases) && !strings.Contains(imp, "/library"):
			// RAP-02: usecase -> usecase composition is forbidden; extract a service.
			out = append(out, Violation{Rule: "usecase-imports-usecase", Path: rel, Detail: imp})
		case inCore && imp == "log":
			// Core logs through output.Logger, not the stdlib global logger.
			out = append(out, Violation{Rule: "core-imports-log", Path: rel, Detail: imp})
		}
	}
	return out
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

func fileImports(path string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(f.Imports))
	for _, imp := range f.Imports {
		out = append(out, strings.Trim(imp.Path.Value, `"`))
	}
	return out, nil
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
	b.WriteString("# Shrink this file by fixing entries; never grow it silently.\n")
	b.WriteString("# Regenerate: go run -C scripts/service/rulecheck . -update\n")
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
