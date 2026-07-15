package declare

import (
	"path"
	"sort"
	"strings"
)

// maxDotenvContractFiles caps how many contract files we fetch per repo
// when walking the VCS tree (best-effort declare checklist).
const MaxDotenvContractFiles = 64

// DotenvContract is one dotenv-family file discovered in a repo tree.
type DotenvContract struct {
	Path    string // repo-relative, e.g. apps/web/.env.example
	AppPath string // directory containing the file ("." for root)
	Source  string
	Tier    int
}

// ClassifyDotenvBase classifies a basename as a Tier 1/2 dotenv contract.
// Values are never harvested by callers — keys only.
func ClassifyDotenvBase(base string) (source string, tier int, ok bool) {
	switch {
	case base == ".env.example",
		base == ".env.template",
		base == ".env.sample",
		base == ".env.dist":
		return "env.example", 1, true
	case strings.HasPrefix(base, ".env.example."),
		strings.HasPrefix(base, ".env.") && strings.HasSuffix(base, ".example"):
		return "env.example", 1, true
	case base == "env.example.yaml", base == ".env.example.yaml",
		base == "env.example.yml", base == ".env.example.yml":
		return "env.example.yaml", 1, true
	case base == ".envrc", base == ".envrc.example":
		return "envrc", 2, true
	case base == ".flaskenv":
		return "flaskenv", 2, true
	case base == ".env", strings.HasPrefix(base, ".env."):
		return "dotenv", 2, true
	default:
		return "", 0, false
	}
}

// SkipTreePath reports vendor/generated dirs that must not be scanned for contracts.
func SkipTreePath(rel string) bool {
	rel = path.Clean(strings.TrimPrefix(rel, "/"))
	if rel == "." || rel == "" {
		return false
	}
	parts := strings.Split(rel, "/")
	for _, p := range parts {
		switch p {
		case "node_modules", ".git", "vendor", "dist", "build", ".next",
			"coverage", "target", "__pycache__", ".turbo", ".cache":
			return true
		}
	}
	return false
}

// DiscoverDotenvContracts returns dotenv Tier 1/2 files from a recursive tree listing.
func DiscoverDotenvContracts(relativePaths []string) []DotenvContract {
	seen := map[string]struct{}{}
	var out []DotenvContract
	for _, p := range relativePaths {
		p = path.Clean(strings.TrimPrefix(p, "/"))
		if p == "." || p == "" || SkipTreePath(p) {
			continue
		}
		base := path.Base(p)
		source, tier, ok := ClassifyDotenvBase(base)
		if !ok {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		dir := path.Dir(p)
		if dir == "" || dir == "." {
			dir = "."
		}
		out = append(out, DotenvContract{
			Path:    p,
			AppPath: dir,
			Source:  source,
			Tier:    tier,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tier != out[j].Tier {
			return out[i].Tier < out[j].Tier
		}
		return out[i].Path < out[j].Path
	})
	if len(out) > MaxDotenvContractFiles {
		out = out[:MaxDotenvContractFiles]
	}
	return out
}

// ParseDotenvContractBody parses keys from a contract file body (names only).
func ParseDotenvContractBody(c DotenvContract, body string) []Key {
	if c.Source == "env.example.yaml" {
		keys := parseYAMLEnvKeys(body, c.AppPath, c.Source, c.Tier)
		if len(keys) > 0 {
			return keys
		}
		// Fall through: some repos use KEY= lines inside *.yaml contracts.
	}
	if c.Tier <= 1 {
		return ParseEnvExampleKeys(body, c.AppPath)
	}
	return ParseDotenvKeys(body, c.AppPath)
}

// parseYAMLEnvKeys extracts top-level KEY: entries that look like ENV names.
func parseYAMLEnvKeys(body, appPath, source string, tier int) []Key {
	var out []Key
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Nested / list / document markers — skip for v1.
		if strings.HasPrefix(line, "-") || strings.HasPrefix(line, "...") || strings.HasPrefix(line, "---") {
			continue
		}
		name, rest, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, " \t\"'") {
			continue
		}
		// Indentation means nested — only top-level (no leading spaces kept after TrimSpace).
		_ = rest
		if !looksLikeEnvName(name) {
			continue
		}
		out = append(out, Key{Name: name, AppPath: appPath, Source: source, Tier: tier})
	}
	return out
}

func looksLikeEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if i == 0 {
			if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_') {
				return false
			}
			continue
		}
		if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

// DiscoverNaokifilePaths returns repo-relative NAOKIFILE paths from a tree listing.
func DiscoverNaokifilePaths(relativePaths []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, p := range relativePaths {
		p = path.Clean(strings.TrimPrefix(p, "/"))
		if p == "." || p == "" || SkipTreePath(p) {
			continue
		}
		base := path.Base(p)
		if base != "NAOKIFILE" && base != "NAOKIFILE.yml" && base != "NAOKIFILE.yaml" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}
