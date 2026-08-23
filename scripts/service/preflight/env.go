package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func presentationDotenvPath(repoRoot string) string {
	return filepath.Join(repoRoot, "source", "service", "presentation", "service", ".env")
}

func resolveDotenvPath(repoRoot, dotenvFlag string) string {
	if dotenvFlag == "" {
		return presentationDotenvPath(repoRoot)
	}
	path := filepath.Clean(dotenvFlag)
	if !filepath.IsAbs(path) {
		path = filepath.Join(repoRoot, path)
	}
	return path
}

func checkPresentationEnv(repoRoot, dotenvFlag string, minimal bool) error {
	logSection("Environment")
	path := resolveDotenvPath(repoRoot, dotenvFlag)
	if err := requireDotenvFile(path); err != nil {
		return err
	}
	logPass(".env")
	values, err := loadDotenvJSON(repoRoot, path)
	if err != nil {
		return err
	}
	if minimal {
		return validateMinimalBootEnv(values)
	}
	return validateGithubPrivateKey(values, filepath.Dir(path))
}

var minimalBootEnvKeys = []string{
	"INTERNAL__DATABASE_URLS__PRIMARY",
	"EXTERNALS__SUPABASE__URL",
	"EXTERNALS__SUPABASE__PUBLISHABLE_KEY",
}

func validateMinimalBootEnv(values map[string]string) error {
	for _, key := range minimalBootEnvKeys {
		if strings.TrimSpace(values[key]) == "" {
			return fmt.Errorf(
				"%s is empty in .env — copy source/service/presentation/service/.env.example or compare `supabase status -o env`",
				key,
			)
		}
	}
	logPass("Supabase env (minimal boot)")
	return nil
}

func requireDotenvFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf(
				"presentation .env file is missing at %s — copy source/service/presentation/service/.env.example to .env and configure it",
				path,
			)
		}
		return fmt.Errorf("cannot access .env at %s: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory, expected a .env file", path)
	}
	return nil
}

func loadDotenvJSON(repoRoot, dotenvPath string) (map[string]string, error) {
	dir := filepath.Join(repoRoot, "scripts", "service", "dotenv")
	cmd := exec.Command("go", "run", "-C", dir, ".", "--file", dotenvPath, "json")
	out, err := runQuiet(cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to parse .env: %w", err)
	}
	var m map[string]string
	if err := json.Unmarshal(out, &m); err != nil {
		return nil, fmt.Errorf("failed to decode .env json: %w", err)
	}
	return m, nil
}

func validateGithubPrivateKey(values map[string]string, envFileDir string) error {
	rawKey := strings.TrimSpace(values["EXTERNALS__GITHUB__PRIVATE_KEY"])
	if rawKey != "" {
		if strings.HasPrefix(rawKey, "file:") {
			path := strings.TrimSpace(strings.TrimPrefix(rawKey, "file:"))
			return validateGithubPrivateKeyPath(path, envFileDir)
		}
		logPass("valid EXTERNALS__GITHUB__PRIVATE_KEY")
		return nil
	}
	return validateGithubPrivateKeyPath(values["EXTERNALS__GITHUB__PRIVATE_KEY_PATH"], envFileDir)
}

func validateGithubPrivateKeyPath(raw, envFileDir string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf(
			"GitHub App private key missing — set EXTERNALS__GITHUB__PRIVATE_KEY (PEM body) or EXTERNALS__GITHUB__PRIVATE_KEY_PATH (file) in .env",
		)
	}
	resolved, err := resolveKeyPath(raw, envFileDir)
	if err != nil {
		return err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("EXTERNALS__GITHUB__PRIVATE_KEY_PATH points to a missing file — fix the path in your .env")
		}
		return fmt.Errorf("EXTERNALS__GITHUB__PRIVATE_KEY_PATH is not accessible — check the path in your .env: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("EXTERNALS__GITHUB__PRIVATE_KEY_PATH points to a directory, expected a PEM file — fix the path in your .env")
	}
	f, err := os.Open(resolved)
	if err != nil {
		return fmt.Errorf("EXTERNALS__GITHUB__PRIVATE_KEY_PATH cannot be read — check permissions and your .env: %w", err)
	}
	_ = f.Close()
	logPass("valid EXTERNALS__GITHUB__PRIVATE_KEY_PATH")
	return nil
}

func resolveKeyPath(raw, baseDir string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", fmt.Errorf("EXTERNALS__GITHUB__PRIVATE_KEY_PATH is empty")
	}
	if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("EXTERNALS__GITHUB__PRIVATE_KEY_PATH uses ~ but home directory is unknown: %w", err)
		}
		p = filepath.Join(home, p[2:])
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(baseDir, p)
	}
	return filepath.Clean(p), nil
}
