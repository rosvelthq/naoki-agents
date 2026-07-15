// Package declare unions declared env keys from repo contract files (Q14).
package declare

import (
	"path"
	"sort"
	"strings"
)

// Key is one declared name tagged by app path and source tier.
type Key struct {
	Name    string
	AppPath string // "." or relative path
	Source  string // e.g. env.example, dotenv, naokifile, compose, framework
	Tier    int
}

// Union merges keys by name within each AppPath (first wins for source metadata).
func Union(keys []Key) []Key {
	type loc struct{ app, name string }
	seen := map[loc]Key{}
	for _, k := range keys {
		app := k.AppPath
		if app == "" {
			app = "."
		}
		l := loc{app: app, name: k.Name}
		if _, ok := seen[l]; ok {
			continue
		}
		k.AppPath = app
		seen[l] = k
	}
	out := make([]Key, 0, len(seen))
	for _, k := range seen {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AppPath != out[j].AppPath {
			return out[i].AppPath < out[j].AppPath
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ParseEnvExampleKeys extracts KEY= from .env.example-style bodies (keys only).
func ParseEnvExampleKeys(body, appPath string) []Key {
	return parseDotenvKeys(body, appPath, "env.example", 1)
}

// ParseDotenvKeys extracts KEY= from dotenv files (keys only, never values for gaps).
func ParseDotenvKeys(body, appPath string) []Key {
	return parseDotenvKeys(body, appPath, "dotenv", 2)
}

func parseDotenvKeys(body, appPath, source string, tier int) []Key {
	var out []Key
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		name, _, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		out = append(out, Key{Name: name, AppPath: appPath, Source: source, Tier: tier})
	}
	return out
}

// DiscoverAppPaths returns unique directory prefixes that look like app targets
// (contain a Tier 1 contract file and/or NAOKIFILE). Heuristic only (Q5 / Q9).
func DiscoverAppPaths(relativePaths []string) []string {
	set := map[string]struct{}{}
	for _, p := range relativePaths {
		p = path.Clean(strings.TrimPrefix(p, "/"))
		if SkipTreePath(p) {
			continue
		}
		base := path.Base(p)
		dir := path.Dir(p)
		if dir == "" {
			dir = "."
		}
		switch {
		case base == "NAOKIFILE" || base == "NAOKIFILE.yml" || base == "NAOKIFILE.yaml":
			set[dir] = struct{}{}
		default:
			if _, tier, ok := ClassifyDotenvBase(base); ok && tier == 1 {
				set[dir] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(set))
	for d := range set {
		if d == "" {
			d = "."
		}
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}
