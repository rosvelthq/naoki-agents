package referencehints

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"naokiagents/service/core/application/unit"
)

const (
	MaxBudget            = 1500 * time.Millisecond
	maxCandidatesPerRef  = 5
	maxConcurrentTargets = 4
	rootDir              = "/workspace"
)

var resultLine = regexp.MustCompile(`^(.*?):([0-9]+):(.*)$`)

type Host interface {
	ResolveWorkspace(name string) (unit.Executor, bool)
	WorkspaceNames() []string
}

type Candidate struct {
	Workspace string
	Path      string
	Line      int
	Snippet   string
	Query     Query
}

type Resolution struct {
	Ref        Ref
	Candidates []Candidate
}

type Stats struct {
	Refs       int
	Candidates int
	Duration   time.Duration
	TimedOut   bool
}

type Resolver struct {
	Budget time.Duration
}

func (r Resolver) Resolve(ctx context.Context, host Host, refs []Ref) ([]Resolution, Stats, error) {
	started := time.Now()
	stats := Stats{Refs: len(refs)}
	if len(refs) == 0 || host == nil {
		stats.Duration = time.Since(started)
		return nil, stats, nil
	}
	budget := r.Budget
	if budget <= 0 || budget > MaxBudget {
		budget = MaxBudget
	}
	resolveCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	targets, timedOut, err := snapshotTargets(resolveCtx, host)
	if err != nil {
		stats.Duration = time.Since(started)
		return nil, stats, err
	}
	if timedOut || len(targets) == 0 {
		stats.Duration = time.Since(started)
		stats.TimedOut = timedOut
		return nil, stats, nil
	}

	var resolved []Resolution
	for _, ref := range refs {
		candidates, refTimedOut, resolveErr := resolveRef(resolveCtx, targets, ref)
		if resolveErr != nil {
			stats.Duration = time.Since(started)
			return nil, stats, resolveErr
		}
		if !refTimedOut || len(candidates) > 0 {
			resolved = append(resolved, Resolution{Ref: ref, Candidates: candidates})
			stats.Candidates += len(candidates)
		}
		if refTimedOut {
			stats.Duration = time.Since(started)
			stats.TimedOut = true
			return resolved, stats, nil
		}
	}
	stats.Duration = time.Since(started)
	return resolved, stats, nil
}

func snapshotTargets(ctx context.Context, host Host) ([]searchTarget, bool, error) {
	done := make(chan []searchTarget, 1)
	go func() {
		names := orderedNames(host.WorkspaceNames(), "")
		targets := make([]searchTarget, 0, len(names))
		for _, name := range names {
			env, ok := host.ResolveWorkspace(name)
			if ok {
				targets = append(targets, searchTarget{name: name, env: env})
			}
		}
		done <- targets
	}()

	select {
	case targets := <-done:
		if err := ctx.Err(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, true, nil
			}
			return nil, false, err
		}
		return targets, false, nil
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, true, nil
		}
		return nil, false, ctx.Err()
	}
}

func resolveRef(ctx context.Context, targets []searchTarget, ref Ref) ([]Candidate, bool, error) {
	targets = rankTargets(targets, endpointService(ref.Endpoint))
	queries := Queries(ref)
	if len(queries) == 0 {
		return nil, false, nil
	}

	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan searchTarget, len(targets))
	results := make(chan targetResult, len(targets))
	workers := min(maxConcurrentTargets, len(targets))
	for range workers {
		go func() {
			for target := range jobs {
				matches, queryIndex, err := searchTargetQueries(workCtx, target, queries)
				results <- targetResult{target: target, candidates: matches, queryIndex: queryIndex, err: err}
			}
		}()
	}
	for _, target := range targets {
		jobs <- target
	}
	close(jobs)

	collected := make([]targetResult, 0, len(targets))
	for len(collected) < len(targets) {
		select {
		case result := <-results:
			if result.err != nil {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					collected = drainTargetResults(results, collected)
					return rankedCandidates(collected), true, nil
				}
				if ctx.Err() != nil {
					return nil, false, ctx.Err()
				}
				return nil, false, result.err
			}
			collected = append(collected, result)
		case <-ctx.Done():
			if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, false, ctx.Err()
			}
			collected = drainTargetResults(results, collected)
			return rankedCandidates(collected), true, nil
		}
	}
	return rankedCandidates(collected), false, nil
}

func drainTargetResults(results <-chan targetResult, collected []targetResult) []targetResult {
	for {
		select {
		case result := <-results:
			if result.err == nil {
				collected = append(collected, result)
			}
		default:
			return collected
		}
	}
}

type searchTarget struct {
	name string
	env  unit.Executor
	rank int
}

type targetResult struct {
	target     searchTarget
	candidates []Candidate
	queryIndex int
	err        error
}

func rankTargets(targets []searchTarget, preferred string) []searchTarget {
	byName := make(map[string]searchTarget, len(targets))
	names := make([]string, 0, len(targets))
	for _, target := range targets {
		byName[target.name] = target
		names = append(names, target.name)
	}
	ordered := orderedNames(names, preferred)
	out := make([]searchTarget, 0, len(ordered))
	for rank, name := range ordered {
		target := byName[name]
		target.rank = rank
		out = append(out, target)
	}
	return out
}

func searchTargetQueries(ctx context.Context, target searchTarget, queries []Query) ([]Candidate, int, error) {
	for index, query := range queries {
		if err := ctx.Err(); err != nil {
			return nil, index, err
		}
		matches, err := search(ctx, target.env, query)
		if err != nil {
			return nil, index, err
		}
		if len(matches) == 0 {
			continue
		}
		for i := range matches {
			matches[i].Workspace = target.name
		}
		return matches, index, nil
	}
	return nil, len(queries), nil
}

func rankedCandidates(results []targetResult) []Candidate {
	sort.SliceStable(results, func(i, j int) bool {
		leftKind := queryKindRank(results[i].candidates)
		rightKind := queryKindRank(results[j].candidates)
		if leftKind != rightKind {
			return leftKind < rightKind
		}
		if results[i].target.rank != results[j].target.rank {
			return results[i].target.rank < results[j].target.rank
		}
		return results[i].queryIndex < results[j].queryIndex
	})

	seen := make(map[string]struct{})
	out := make([]Candidate, 0, maxCandidatesPerRef)
	for _, result := range results {
		for _, candidate := range result.candidates {
			key := candidate.Workspace + ":" + candidate.Path + ":" + strconv.Itoa(candidate.Line)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, candidate)
			if len(out) == maxCandidatesPerRef {
				return out
			}
		}
	}
	return out
}

func queryKindRank(candidates []Candidate) int {
	if len(candidates) == 0 {
		return 3
	}
	switch candidates[0].Query.Kind {
	case QueryText:
		return 0
	case QueryComponent:
		return 1
	case QueryLabel:
		return 2
	default:
		return 3
	}
}

func orderedNames(names []string, preferred string) []string {
	unique := make(map[string]struct{}, len(names))
	for _, name := range names {
		if name != "" {
			unique[name] = struct{}{}
		}
	}
	ordered := make([]string, 0, len(unique))
	if _, ok := unique[preferred]; ok {
		ordered = append(ordered, preferred)
		delete(unique, preferred)
	}
	rest := make([]string, 0, len(unique))
	for name := range unique {
		rest = append(rest, name)
	}
	sort.Strings(rest)
	return append(ordered, rest...)
}

func endpointService(endpoint string) string {
	service, _, _ := strings.Cut(strings.TrimSpace(endpoint), ":")
	return service
}

// search asks git first: every workspace is a clone, git is there even in
// slim images (Alpine's BusyBox grep has no rg and no --exclude-dir), and it
// only reads tracked files, so dependencies and build output never match.
// "No match" from git is final; rg/grep only run when git cannot answer.
func search(ctx context.Context, env unit.Executor, query Query) ([]Candidate, error) {
	if res, err := env.Exec(ctx, gitGrepArgs(query.Value), rootDir); err == nil {
		switch res.ExitCode {
		case 0:
			matches := parseMatches(res.Stdout, query)
			if len(matches) > maxCandidatesPerRef {
				matches = matches[:maxCandidatesPerRef]
			}
			return matches, nil
		case 1:
			return nil, nil
		}
	} else if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return searchWithoutGit(ctx, env, query)
}

func gitGrepArgs(value string) []string {
	return []string{"git", "-c", "safe.directory=*", "-C", rootDir, "grep", "-n", "-i", "-F", "-I", "--no-color", "-e", value}
}

func searchWithoutGit(ctx context.Context, env unit.Executor, query Query) ([]Candidate, error) {
	res, err := env.Exec(ctx, rgArgs(query.Value), rootDir)
	if err != nil {
		if !binaryMissingError(err.Error()) {
			return nil, err
		}
		return fallback(ctx, env, query)
	}
	if binaryMissingError(res.Stderr) {
		return fallback(ctx, env, query)
	}
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return nil, fmt.Errorf("reference search: rg exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return parseMatches(res.Stdout, query), nil
}

func fallback(ctx context.Context, env unit.Executor, query Query) ([]Candidate, error) {
	res, err := env.Exec(ctx, grepArgs(query.Value), rootDir)
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return nil, fmt.Errorf("reference search: grep exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return parseMatches(res.Stdout, query), nil
}

func rgArgs(value string) []string {
	args := []string{"rg", "-F", "-i", "-n", "--max-count", "5", "--no-heading", "--color=never"}
	for _, pattern := range excludedGlobs() {
		args = append(args, "--glob", "!"+pattern)
	}
	return append(args, "--", value, rootDir)
}

func grepArgs(value string) []string {
	args := []string{"grep", "-r", "-F", "-i", "-n", "-m", "5"}
	for _, dir := range []string{"node_modules", ".git", "dist", "build", ".next", "out", "coverage", "vendor"} {
		args = append(args, "--exclude-dir="+dir)
	}
	for _, pattern := range excludedFiles() {
		args = append(args, "--exclude="+pattern)
	}
	return append(args, "--", value, rootDir)
}

func excludedGlobs() []string {
	patterns := []string{"**/node_modules/**", "**/.git/**", "**/dist/**", "**/build/**", "**/.next/**", "**/out/**", "**/coverage/**", "**/vendor/**"}
	return append(patterns, excludedFiles()...)
}

func excludedFiles() []string {
	return []string{
		"*.min.*", "*.map", "*.lock", "*.lockb", "package-lock.json", "pnpm-lock.yaml",
		"yarn.lock", "bun.lock", "bun.lockb", "composer.lock", "Cargo.lock", "Gemfile.lock",
		"Pipfile.lock", "poetry.lock", "uv.lock",
	}
}

func parseMatches(stdout string, query Query) []Candidate {
	var out []Candidate
	for _, line := range strings.Split(strings.TrimRight(stdout, "\n"), "\n") {
		parts := resultLine.FindStringSubmatch(line)
		if len(parts) != 4 {
			continue
		}
		lineNo, err := strconv.Atoi(parts[2])
		if err != nil {
			continue
		}
		path := strings.TrimPrefix(parts[1], rootDir+"/")
		path = strings.TrimPrefix(path, "./")
		out = append(out, Candidate{
			Path: path, Line: lineNo, Snippet: trimSnippet(parts[3]), Query: query,
		})
	}
	return out
}

func trimSnippet(value string) string {
	value = collapse(value)
	runes := []rune(value)
	if len(runes) <= 120 {
		return value
	}
	return string(runes[:119]) + "…"
}

func binaryMissingError(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value != "" && (strings.Contains(value, "not found") ||
		strings.Contains(value, "no such file") ||
		strings.Contains(value, "is not recognized as an internal or external command") ||
		strings.Contains(value, "executable file not found"))
}
