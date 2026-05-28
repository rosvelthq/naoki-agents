//go:build integration

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// loadPresentationEnvForTests fills unset env vars from presentation/service/.env
// and, when needed, from `supabase status -o env` (same as scripts/service/e2e).
func loadPresentationEnvForTests() {
	applyEnvMap(loadDotenvFile(presentationEnvFilePath()))
	fillFromSupabaseStatusIfNeeded()
	applyDefaultsForLocalSupabase()
}

func presentationEnvFilePath() string {
	if p := os.Getenv("PRESENTATION_SERVICE_ENV_FILE"); p != "" {
		return p
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return ".env"
	}
	// .../presentation/service/e2e/internal/integration/dotenv.go → .../presentation/service/.env
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".env"))
}

func loadDotenvFile(path string) map[string]string {
	m, err := parseDotenvFile(path)
	if err != nil || len(m) == 0 {
		return nil
	}
	return m
}

func applyEnvMap(m map[string]string) {
	for k, v := range m {
		if v == "" || os.Getenv(k) != "" {
			continue
		}
		_ = os.Setenv(k, v)
	}
}

func fillFromSupabaseStatusIfNeeded() {
	if os.Getenv("SUPABASE_PUBLISHABLE_KEY") != "" {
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
	if pub != "" && os.Getenv("SUPABASE_PUBLISHABLE_KEY") == "" {
		_ = os.Setenv("SUPABASE_PUBLISHABLE_KEY", pub)
	}
	if v := m["API_URL"]; v != "" && os.Getenv("SUPABASE_URL") == "" {
		_ = os.Setenv("SUPABASE_URL", v)
	}
	if v := m["DB_URL"]; v != "" && os.Getenv("DATABASE_URL") == "" {
		_ = os.Setenv("DATABASE_URL", v)
	}
}

func applyDefaultsForLocalSupabase() {
	if os.Getenv("SUPABASE_URL") == "" {
		_ = os.Setenv("SUPABASE_URL", "http://127.0.0.1:54321")
	}
	if os.Getenv("DATABASE_URL") == "" {
		_ = os.Setenv("DATABASE_URL", "postgresql://postgres:postgres@127.0.0.1:54322/postgres")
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

func parseDotenvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return parseEnvLines(string(data)), nil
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
