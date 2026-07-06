//go:build integration

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// loadPresentationEnvForTests fills unset env vars when tests run without
// scripts/service/e2e (which loads presentation/service/.env via service-dotenv).
func loadPresentationEnvForTests() {
	fillFromSupabaseStatusIfNeeded()
	applyDefaultsForLocalSupabase()
}

func fillFromSupabaseStatusIfNeeded() {
	if os.Getenv("EXTERNALS__SUPABASE__PUBLISHABLE_KEY") != "" {
		return
	}
	root, err := gitTopLevel()
	if err != nil {
		return
	}
	cmd := exec.Command("supabase", "status", "-o", "env")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return
	}
	m := parseEnvLines(string(out))
	pub := firstNonEmpty(m["PUBLISHABLE_KEY"], m["ANON_KEY"])
	if pub != "" && os.Getenv("EXTERNALS__SUPABASE__PUBLISHABLE_KEY") == "" {
		_ = os.Setenv("EXTERNALS__SUPABASE__PUBLISHABLE_KEY", pub)
	}
	if v := m["API_URL"]; v != "" && os.Getenv("EXTERNALS__SUPABASE__URL") == "" {
		_ = os.Setenv("EXTERNALS__SUPABASE__URL", v)
	}
	if v := m["DB_URL"]; v != "" && os.Getenv("INTERNAL__DATABASE_URLS__PRIMARY") == "" {
		_ = os.Setenv("INTERNAL__DATABASE_URLS__PRIMARY", v)
	}
}

func applyDefaultsForLocalSupabase() {
	if os.Getenv("EXTERNALS__SUPABASE__URL") == "" {
		_ = os.Setenv("EXTERNALS__SUPABASE__URL", "http://127.0.0.1:54321")
	}
	if os.Getenv("INTERNAL__DATABASE_URLS__PRIMARY") == "" {
		_ = os.Setenv("INTERNAL__DATABASE_URLS__PRIMARY", "postgresql://postgres:postgres@127.0.0.1:54322/postgres")
	}
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func firstNonEmpty(vals ...string) string {
	for _, s := range vals {
		if s != "" {
			return s
		}
	}
	return ""
}

func parseEnvLines(raw string) map[string]string {
	m := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		line = strings.TrimSpace(line)
		k, vpart, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		m[k] = parseDotenvValue(vpart)
	}
	return m
}

func parseDotenvValue(vpart string) string {
	s := strings.TrimSpace(vpart)
	if s == "" {
		return ""
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return strings.ReplaceAll(s[1:len(s)-1], `\"`, `"`)
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return s[1 : len(s)-1]
	}
	if i := strings.Index(s, " #"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s
}
