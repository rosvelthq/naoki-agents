// Package stacktags turns the file listing of a repository into the tags that
// trigger memory. It is a detector of "file present -> tag", nothing more: what
// to do for a stack lives in memory notes, never here.
package stacktags

import (
	"path"
	"sort"
	"strings"
)

// Max is how many tags Detect returns; a note carries at most this many.
const Max = 12

type rule struct {
	// pattern is a path.Match pattern against the path relative to the project
	// root (a monorepo package root is a project root too).
	pattern string
	tags    []string
}

var rules = []rule{
	{"package.json", []string{"node"}},
	{"package-lock.json", []string{"node", "npm"}},
	{"yarn.lock", []string{"node", "yarn"}},
	{"pnpm-lock.yaml", []string{"node", "pnpm"}},
	{"pnpm-workspace.yaml", []string{"node", "pnpm", "monorepo"}},
	{"next.config.*", []string{"node", "next"}},
	{"vite.config.*", []string{"node", "vite"}},
	{"Gemfile", []string{"ruby"}},
	{"config/application.rb", []string{"ruby", "rails"}},
	{"bin/rails", []string{"ruby", "rails"}},
	{"composer.json", []string{"php", "composer"}},
	{"artisan", []string{"php", "laravel"}},
	{"pom.xml", []string{"java", "maven", "jvm"}},
	{"build.gradle", []string{"gradle", "jvm"}},
	{"build.gradle.kts", []string{"gradle", "jvm", "kotlin"}},
	{"settings.gradle*", []string{"gradle", "jvm"}},
	{"gradlew", []string{"gradle", "jvm"}},
	{"*/*.kt", []string{"kotlin", "jvm"}},
	{"*.kt", []string{"kotlin", "jvm"}},
	{"go.mod", []string{"go"}},
	{"Cargo.toml", []string{"rust", "cargo"}},
	{"mix.exs", []string{"elixir", "mix"}},
	{"requirements.txt", []string{"python", "pip"}},
	{"pyproject.toml", []string{"python"}},
	{"manage.py", []string{"python", "django"}},
	{"docker-compose.y*ml", []string{"compose", "docker-compose", "docker"}},
	{"compose.y*ml", []string{"compose", "docker-compose", "docker"}},
	{"Dockerfile", []string{"docker"}},
}

// monorepoDirs hold packages that are projects of their own.
var monorepoDirs = map[string]bool{"apps": true, "packages": true}

// Detect returns the sorted, deduplicated tags for paths, which are relative to
// the repository root. Only the root and one level of apps/* and packages/* are
// read: deeper files say nothing about how the repository runs. A repository
// with an index.html and no other manifest is "static".
func Detect(paths []string) []string {
	found := map[string]bool{}
	ecosystem, indexHTML := false, false
	for _, p := range paths {
		rel, ok := projectRelative(p)
		if !ok {
			continue
		}
		if rel == "index.html" {
			indexHTML = true
			continue
		}
		for _, r := range rules {
			if matches(r.pattern, rel) {
				for _, t := range r.tags {
					found[t] = true
					if t != "docker" && t != "compose" && t != "docker-compose" {
						ecosystem = true
					}
				}
			}
		}
	}
	if indexHTML && !ecosystem {
		found["static"], found["html"] = true, true
	}

	out := make([]string, 0, len(found))
	for t := range found {
		out = append(out, t)
	}
	sort.Strings(out)
	if len(out) > Max {
		out = out[:Max]
	}
	return out
}

// projectRelative strips apps/<x>/ or packages/<x>/ and drops anything that is
// not at a project root or one directory below it.
func projectRelative(p string) (string, bool) {
	p = strings.TrimPrefix(path.Clean(strings.TrimSpace(p)), "./")
	p = strings.TrimPrefix(p, "/")
	if p == "" || p == "." || strings.HasPrefix(p, "..") {
		return "", false
	}
	parts := strings.Split(p, "/")
	if len(parts) >= 3 && monorepoDirs[parts[0]] {
		parts = parts[2:]
	}
	if len(parts) > 2 {
		return "", false
	}
	return strings.Join(parts, "/"), true
}

func matches(pattern, rel string) bool {
	// path.Match lets * stop at a slash, so a bare pattern names a file at the
	// project root and a slashed one a fixed path.
	ok, err := path.Match(pattern, rel)
	return err == nil && ok
}
