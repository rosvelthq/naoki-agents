package fstools

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const searchFileLimit = 2 << 20

type walkFile struct {
	abs   string
	rel   string
	mtime time.Time
	size  int64
}

type walkResult struct {
	files   []walkFile
	omitted []string
	partial bool
	reason  string
}

type dirJob struct {
	abs   string
	rel   string
	rules []ignoreRule
}

type dirResult struct {
	dirs    []dirJob
	files   []walkFile
	omitted []string
}

func walkFiles(ctx context.Context, root, start string) walkResult {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	rootRules := ignoreRulesForStart(root, start)
	startRel, _ := filepath.Rel(root, start)
	if startRel == "." {
		startRel = ""
	}
	workers := runtime.GOMAXPROCS(0)
	if workers < 2 {
		workers = 2
	}
	if workers > 8 {
		workers = 8
	}
	jobs := make(chan dirJob)
	results := make(chan dirResult, workers)
	for range workers {
		go func() {
			for job := range jobs {
				results <- readDir(job)
			}
		}()
	}
	queue := []dirJob{{abs: start, rel: filepath.ToSlash(startRel), rules: rootRules}}
	inFlight := 0
	var out walkResult
	for len(queue) > 0 || inFlight > 0 {
		var send chan dirJob
		var next dirJob
		if len(queue) > 0 && inFlight < workers {
			send = jobs
			next = queue[0]
		}
		select {
		case <-ctx.Done():
			out.partial = true
			out.reason = ctx.Err().Error()
			close(jobs)
			return finalizeWalk(out)
		case send <- next:
			queue = queue[1:]
			inFlight++
		case result := <-results:
			inFlight--
			queue = append(queue, result.dirs...)
			out.files = append(out.files, result.files...)
			out.omitted = append(out.omitted, result.omitted...)
		}
	}
	close(jobs)
	return finalizeWalk(out)
}

func ignoreRulesForStart(root, start string) []ignoreRule {
	rules := rootIgnoreRules(root)
	rel, err := filepath.Rel(root, start)
	if err != nil || rel == "." {
		return rules
	}
	current := root
	parts := strings.Split(rel, string(filepath.Separator))
	for i := 0; i < len(parts); i++ {
		base, _ := filepath.Rel(root, current)
		if base == "." {
			base = ""
		}
		rules = append(rules, loadIgnoreFile(filepath.Join(current, ".gitignore"), filepath.ToSlash(base))...)
		current = filepath.Join(current, parts[i])
	}
	return rules
}

func readDir(job dirJob) dirResult {
	entries, err := os.ReadDir(job.abs)
	if err != nil {
		return dirResult{}
	}
	rules := append([]ignoreRule{}, job.rules...)
	rules = append(rules, loadIgnoreFile(filepath.Join(job.abs, ".gitignore"), job.rel)...)
	var out dirResult
	for _, entry := range entries {
		rel := entry.Name()
		if job.rel != "" {
			rel = job.rel + "/" + entry.Name()
		}
		if entry.Name() == ".git" && entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		isSymlink := info.Mode()&os.ModeSymlink != 0
		isDir := entry.IsDir()
		if ignoredBy(rules, rel, isDir) {
			if isDir {
				out.omitted = append(out.omitted, displayPath(rel, true))
			}
			continue
		}
		abs := filepath.Join(job.abs, entry.Name())
		if isDir {
			if !isSymlink {
				out.dirs = append(out.dirs, dirJob{abs: abs, rel: rel, rules: rules})
			}
			continue
		}
		if !info.Mode().IsRegular() || isSymlink {
			continue
		}
		out.files = append(out.files, walkFile{abs: abs, rel: filepathSlash(rel), mtime: info.ModTime(), size: info.Size()})
	}
	return out
}

func finalizeWalk(out walkResult) walkResult {
	sort.Slice(out.files, func(i, j int) bool { return out.files[i].rel < out.files[j].rel })
	sort.Strings(out.omitted)
	out.omitted = uniqueStrings(out.omitted)
	return out
}

func uniqueStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := in[:1]
	for _, value := range in[1:] {
		if value != out[len(out)-1] {
			out = append(out, value)
		}
	}
	return out
}

func omittedLine(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	if len(paths) > 10 {
		paths = paths[:10]
	}
	return "omitted: " + strings.Join(paths, ", ") + " (gitignored)"
}
