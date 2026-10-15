package fstools

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type ignoreRule struct {
	base    string
	re      *regexp.Regexp
	negate  bool
	dirOnly bool
}

func loadIgnoreFile(path, base string) []ignoreRule {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var rules []ignoreRule
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSuffix(s.Text(), "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		negate := false
		if strings.HasPrefix(line, `\#`) || strings.HasPrefix(line, `\!`) {
			line = line[1:]
		} else if strings.HasPrefix(line, "!") {
			negate = true
			line = line[1:]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		dirOnly := strings.HasSuffix(line, "/")
		line = strings.TrimSuffix(line, "/")
		anchored := strings.HasPrefix(line, "/")
		line = strings.TrimPrefix(line, "/")
		expr, err := globRegexp(line)
		if err != nil {
			continue
		}
		if !anchored && !strings.Contains(line, "/") {
			expr = `(?:^|.*/)` + expr
		} else {
			expr = `^` + expr
		}
		if dirOnly {
			expr += `(?:/.*)?`
		}
		re, err := regexp.Compile(expr + `$`)
		if err == nil {
			rules = append(rules, ignoreRule{base: filepathSlash(base), re: re, negate: negate, dirOnly: dirOnly})
		}
	}
	return rules
}

func ignoredBy(rules []ignoreRule, rel string, isDir bool) bool {
	rel = filepathSlash(rel)
	ignored := false
	for _, rule := range rules {
		local := rel
		if rule.base != "" {
			if rel == rule.base {
				local = ""
			} else if strings.HasPrefix(rel, rule.base+"/") {
				local = strings.TrimPrefix(rel, rule.base+"/")
			} else {
				continue
			}
		}
		if rule.dirOnly && !isDir && !strings.Contains(local, "/") {
			continue
		}
		if rule.re.MatchString(local) {
			ignored = !rule.negate
		}
	}
	return ignored
}

func rootIgnoreRules(root string) []ignoreRule {
	return loadIgnoreFile(filepath.Join(root, ".git", "info", "exclude"), "")
}
