// Command service-e2e starts local Supabase and runs presentation/service integration tests.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var statusReadyLine = regexp.MustCompile(`(?m)^(PUBLISHABLE_KEY|ANON_KEY|SERVICE_ROLE_KEY|DB_URL|API_URL)=`)

func main() {
	root, err := gitTopLevel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "service-e2e: %v\n", err)
		os.Exit(1)
	}
	if err := runE2E(root); err != nil {
		fmt.Fprintf(os.Stderr, "service-e2e: %v\n", err)
		os.Exit(1)
	}
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func runE2E(root string) error {
	start := exec.Command("supabase", "start")
	start.Dir = root
	start.Stdout = os.Stdout
	start.Stderr = os.Stderr
	if err := start.Run(); err != nil {
		return fmt.Errorf("supabase start: %w", err)
	}

	if err := waitSupabaseReady(root); err != nil {
		return err
	}

	dotenvPath := filepath.Join(root, "source", "service", "presentation", "service", ".env")
	dotenvPath = filepath.Clean(dotenvPath)
	dotenvDir := filepath.Join(root, "scripts", "service", "dotenv")
	out, err := exec.Command("go", "run", "-C", dotenvDir, ".", "--file", dotenvPath, "json").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("service-dotenv: %w: %s", err, ee.Stderr)
		}
		return fmt.Errorf("service-dotenv: %w", err)
	}
	var fromFile map[string]string
	if err := json.Unmarshal(out, &fromFile); err != nil {
		return fmt.Errorf("service-dotenv json: %w", err)
	}

	envMap := make(map[string]string)
	for _, e := range os.Environ() {
		k, v, ok := strings.Cut(e, "=")
		if ok {
			envMap[k] = v
		}
	}
	maps.Copy(envMap, fromFile)

	// Fill missing vars from supabase status output using local-dev defaults as fallback.
	sbEnv := parseEnvLines(supabaseStatusEnvQuiet(root))
	if envMap["EXTERNALS__SUPABASE__URL"] == "" {
		envMap["EXTERNALS__SUPABASE__URL"] = firstNonEmpty(sbEnv["API_URL"], "http://127.0.0.1:11021")
	}
	pub := firstNonEmpty(sbEnv["PUBLISHABLE_KEY"], sbEnv["ANON_KEY"])
	if envMap["EXTERNALS__SUPABASE__PUBLISHABLE_KEY"] == "" && pub != "" {
		envMap["EXTERNALS__SUPABASE__PUBLISHABLE_KEY"] = pub
	}
	if envMap["INTERNAL__DATABASE_URLS__PRIMARY"] == "" {
		envMap["INTERNAL__DATABASE_URLS__PRIMARY"] = firstNonEmpty(sbEnv["DB_URL"], "postgresql://postgres:postgres@127.0.0.1:11022/postgres")
	}

	if envMap["EXTERNALS__SUPABASE__URL"] == "" {
		return fmt.Errorf("missing EXTERNALS__SUPABASE__URL")
	}
	if envMap["EXTERNALS__SUPABASE__PUBLISHABLE_KEY"] == "" {
		return fmt.Errorf("missing EXTERNALS__SUPABASE__PUBLISHABLE_KEY")
	}
	if envMap["INTERNAL__DATABASE_URLS__PRIMARY"] == "" {
		return fmt.Errorf("missing INTERNAL__DATABASE_URLS__PRIMARY")
	}

	env := make([]string, 0, len(envMap))
	for k, v := range envMap {
		env = append(env, k+"="+v)
	}

	pres := filepath.Join(root, "source", "service", "presentation", "service")
	test := exec.Command("go", "test", "-tags=integration", "-v", "./e2e/...")
	test.Dir = pres
	test.Stdout = os.Stdout
	test.Stderr = os.Stderr
	test.Env = env
	failed := test.Run()

	// Store adapters tested against the same database. Each module reads its
	// own variable and skips without it, so a plain `go test` stays offline.
	for _, st := range storeIntegrationTests {
		t := exec.Command("go", "test", "-tags=integration", "-count=1", "-v", "./...")
		t.Dir = filepath.Join(root, st.dir)
		t.Stdout = os.Stdout
		t.Stderr = os.Stderr
		t.Env = append(env, st.envVar+"="+localWithoutSSL(envMap["INTERNAL__DATABASE_URLS__PRIMARY"]))
		if err := t.Run(); err != nil && failed == nil {
			failed = fmt.Errorf("%s: %w", st.dir, err)
		}
	}
	return failed
}

// localWithoutSSL asks for no TLS when dsn points at a local database that
// does not say: local Supabase serves plain connections, and lib/pq (unlike
// pgx) refuses them unless told.
func localWithoutSSL(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil || u.Query().Has("sslmode") {
		return dsn
	}
	switch u.Hostname() {
	case "127.0.0.1", "localhost", "::1":
	default:
		return dsn
	}
	q := u.Query()
	q.Set("sslmode", "disable")
	u.RawQuery = q.Encode()
	return u.String()
}

// storeIntegrationTests are the modules whose integration tests talk to
// Postgres directly, with the variable each one reads the URL from.
var storeIntegrationTests = []struct{ dir, envVar string }{
	{"source/services/conversations", "CONVERSATIONS_TEST_DATABASE_URL"},
	{"source/services/jobmachine/postgres", "JOBQUEUE_TEST_DATABASE_URL"},
}

func supabaseStatusEnvQuiet(root string) string {
	cmd := exec.Command("supabase", "status", "-o", "env")
	cmd.Dir = root
	cmd.Stderr = io.Discard
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func parseEnvLines(raw string) map[string]string {
	m := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.TrimSpace(k) == "" {
			continue
		}
		m[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return m
}

func firstNonEmpty(vals ...string) string {
	for _, s := range vals {
		if s != "" {
			return s
		}
	}
	return ""
}

func waitSupabaseReady(root string) error {
	for range 120 {
		raw := supabaseStatusEnvQuiet(root)
		if statusReadyLine.MatchString(raw) {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("supabase status never exposed expected env vars")
}
