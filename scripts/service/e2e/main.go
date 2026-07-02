// Command service-e2e starts local Supabase and runs presentation/service integration tests.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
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
	if err := checkDockerEngine(); err != nil {
		return err
	}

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
	out, err := exec.Command("go", "run", "-C", dotenvDir, ".", "-file", dotenvPath, "json").Output()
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
	if envMap["SUPABASE_URL"] == "" {
		envMap["SUPABASE_URL"] = firstNonEmpty(sbEnv["API_URL"], "http://127.0.0.1:54321")
	}
	pub := firstNonEmpty(sbEnv["PUBLISHABLE_KEY"], sbEnv["ANON_KEY"])
	if envMap["SUPABASE_PUBLISHABLE_KEY"] == "" && pub != "" {
		envMap["SUPABASE_PUBLISHABLE_KEY"] = pub
	}
	if envMap["DATABASE_URL"] == "" {
		envMap["DATABASE_URL"] = firstNonEmpty(sbEnv["DB_URL"], "postgresql://postgres:postgres@127.0.0.1:54322/postgres")
	}

	if envMap["SUPABASE_URL"] == "" {
		return fmt.Errorf("missing SUPABASE_URL")
	}
	if envMap["SUPABASE_PUBLISHABLE_KEY"] == "" {
		return fmt.Errorf("missing SUPABASE_PUBLISHABLE_KEY")
	}
	if envMap["DATABASE_URL"] == "" {
		return fmt.Errorf("missing DATABASE_URL")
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
	return test.Run()
}

func checkDockerEngine() error {
	dockerBin, err := exec.LookPath("docker")
	if err != nil {
		return fmt.Errorf("docker not found on PATH")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, dockerBin, "version", "--format", "{{.Server.Version}}")
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("docker engine did not respond within 30s; start Docker Desktop or set DOCKER_HOST")
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return fmt.Errorf("docker engine is not reachable: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return fmt.Errorf("docker engine is not reachable: %w", err)
	}
	if strings.TrimSpace(string(out)) == "" {
		return fmt.Errorf("docker client works but server version is empty; is the daemon running?")
	}
	return nil
}

func supabaseStatusEnvQuiet(root string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "supabase", "status", "-o", "env")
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
