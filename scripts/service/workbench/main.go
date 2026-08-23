// Command service-workbench runs the Vite dev UI (HMR) with the same env as the presentation API.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	fs := flag.NewFlagSet("service-workbench", flag.ExitOnError)
	dotenv := fs.String("dotenv", "", "path to .env (default: presentation service .env under git top-level)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: service-workbench [-dotenv path] [--] [command args...]")
		fmt.Fprintln(os.Stderr, "  default command: npm run dev")
		fs.PrintDefaults()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if err := run(fs.Args(), *dotenv); err != nil {
		exitFromCmd(err)
	}
}

func run(cmdArgv []string, dotenvFlag string) error {
	root, err := gitTopLevel()
	if err != nil {
		return fmt.Errorf("git top-level: %w", err)
	}
	path := dotenvFlag
	if path == "" {
		path = presentationDotenvPath(root)
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	env, err := presentationRunEnv(root, path)
	if err != nil {
		return err
	}
	dir := workbenchDir(root)
	if err := npmInstallIfStale(dir); err != nil {
		return err
	}
	if len(cmdArgv) == 0 {
		cmdArgv = []string{"npm", "run", "dev"}
	}
	cmd := exec.Command(cmdArgv[0], cmdArgv[1:]...)
	cmd.Dir = dir
	cmd.Env = environSlice(env)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func presentationRunEnv(repoRoot, dotenvPath string) (map[string]string, error) {
	raw := supabaseStatusEnvQuiet(repoRoot)
	m := parseEnvLines(raw)
	env := fromEnviron()
	if err := mergeFileIfAbsent(env, dotenvPath); err != nil {
		return nil, err
	}
	pub := m["PUBLISHABLE_KEY"]
	if pub == "" {
		pub = m["ANON_KEY"]
	}
	if pub != "" {
		env["EXTERNALS__SUPABASE__PUBLISHABLE_KEY"] = pub
	}
	if sr := m["SERVICE_ROLE_KEY"]; sr != "" {
		env["EXTERNALS__SUPABASE__SECRET_KEY"] = sr
	}
	if env["EXTERNALS__SUPABASE__URL"] == "" {
		env["EXTERNALS__SUPABASE__URL"] = firstNonEmpty(m["API_URL"], "http://127.0.0.1:11021")
	}
	if env["INTERNAL__DATABASE_URLS__PRIMARY"] == "" {
		env["INTERNAL__DATABASE_URLS__PRIMARY"] = firstNonEmpty(m["DB_URL"], "postgresql://postgres:postgres@127.0.0.1:11022/postgres")
	}
	if env["PRESENTATION__WORKBENCH__VITE__PROXY_TARGET"] == "" {
		if origin := serviceHTTPOrigin(env["PRESENTATION__API__PORT"]); origin != "" {
			env["PRESENTATION__WORKBENCH__VITE__PROXY_TARGET"] = origin
		}
	}
	wireWorkbenchDevEnv(env, dotenvPath)
	if proxy := env["PRESENTATION__WORKBENCH__VITE__PROXY_TARGET"]; proxy != "" {
		env["VITE_PROXY_TARGET"] = proxy
	}
	if url := env["EXTERNALS__SUPABASE__URL"]; url != "" {
		env["VITE_SUPABASE_URL"] = url
	}
	if pubKey := env["EXTERNALS__SUPABASE__PUBLISHABLE_KEY"]; pubKey != "" {
		env["VITE_SUPABASE_PUBLISHABLE_KEY"] = pubKey
	}
	if v := env["INTERNAL__AUTH__SIGNUP_ENABLED"]; v != "" {
		env["VITE_AUTH_SIGNUP_ENABLED"] = v
	}
	if v := env["INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED"]; v != "" {
		env["VITE_AUTH_PASSWORD_LOGIN_ENABLED"] = v
	}
	return env, nil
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

func serviceHTTPOrigin(serviceAddr string) string {
	addr := strings.TrimSpace(serviceAddr)
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return addr
	}
	if strings.HasPrefix(addr, ":") {
		return "http://127.0.0.1" + addr
	}
	// Bare port number, e.g. "8080".
	if isDigits(addr) {
		return "http://127.0.0.1:" + addr
	}
	return "http://" + addr
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

func fromEnviron() map[string]string {
	m := make(map[string]string)
	for _, e := range os.Environ() {
		k, v, ok := strings.Cut(e, "=")
		if !ok {
			continue
		}
		m[k] = v
	}
	return m
}

func mergeFileIfAbsent(dest map[string]string, path string) error {
	m, err := loadPresentationConfigFile(path)
	if err != nil {
		return err
	}
	for k, v := range m {
		if _, exists := dest[k]; !exists {
			dest[k] = v
		}
	}
	return nil
}

func loadPresentationConfigFile(path string) (map[string]string, error) {
	root, err := gitTopLevel()
	if err != nil {
		return nil, fmt.Errorf("git top-level: %w", err)
	}
	dotenvDir := filepath.Join(root, "scripts", "service", "dotenv")
	out, err := exec.Command("go", "run", "-C", dotenvDir, ".", "--file", path, "json").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("service-dotenv: %w: %s", err, ee.Stderr)
		}
		return nil, fmt.Errorf("service-dotenv: %w", err)
	}
	var m map[string]string
	if err := json.Unmarshal(out, &m); err != nil {
		return nil, fmt.Errorf("service-dotenv json: %w", err)
	}
	return m, nil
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
		m[k] = parseValue(vpart)
	}
	return m
}

func parseValue(vpart string) string {
	s := strings.TrimSpace(vpart)
	if s == "" {
		return ""
	}
	switch s[0] {
	case '"':
		val, _ := parseDoubleQuoted(s)
		return val
	case '\'':
		val, _ := parseSingleQuoted(s)
		return val
	default:
		if i := strings.Index(s, " #"); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
		return s
	}
}

func parseDoubleQuoted(s string) (value string, end int) {
	var b strings.Builder
	i := 1
	for i < len(s) {
		switch s[i] {
		case '\\':
			if i+1 >= len(s) {
				i++
				continue
			}
			switch s[i+1] {
			case '"', '\\':
				b.WriteByte(s[i+1])
				i += 2
			default:
				b.WriteByte(s[i])
				i++
			}
		case '"':
			return b.String(), i + 1
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String(), len(s)
}

func parseSingleQuoted(s string) (value string, end int) {
	i := 1
	for i < len(s) {
		if s[i] == '\'' {
			return s[1:i], i + 1
		}
		i++
	}
	return s[1:], len(s)
}

func firstNonEmpty(vals ...string) string {
	for _, s := range vals {
		if s != "" {
			return s
		}
	}
	return ""
}

// wireWorkbenchDevEnv applies presentation .env values that must win over stale shell exports.
func wireWorkbenchDevEnv(env map[string]string, dotenvPath string) {
	file, err := loadPresentationConfigFile(dotenvPath)
	if err != nil || len(file) == 0 {
		return
	}
	presentationDir := filepath.Dir(dotenvPath)

	base := file["PRESENTATION__API__BASE_URL"]
	if base != "" {
		env["PRESENTATION__API__BASE_URL"] = base
		env["PRESENTATION__WORKBENCH__VITE__PROXY_TARGET"] = base
		env["VITE_API_BASE_URL"] = base
	} else if proxy := file["PRESENTATION__WORKBENCH__VITE__PROXY_TARGET"]; proxy != "" {
		env["PRESENTATION__WORKBENCH__VITE__PROXY_TARGET"] = proxy
		env["VITE_API_BASE_URL"] = proxy
	}

	for _, key := range []string{"PRESENTATION__API__TLS__CERT", "PRESENTATION__API__TLS__KEY"} {
		if v := file[key]; v != "" {
			env[key] = resolveTLSBytesEnv(presentationDir, v)
		}
	}
}

// resolveTLSBytesEnv mirrors presentation env.GetBytes for workbench child env:
// inline PEM body as-is; file:/path resolved absolute under presentationDir when relative.
func resolveTLSBytesEnv(presentationDir, v string) string {
	trimmed := strings.TrimSpace(v)
	const filePrefix = "file:"
	if !strings.HasPrefix(trimmed, filePrefix) {
		return v
	}
	pathPart := strings.TrimSpace(strings.TrimPrefix(trimmed, filePrefix))
	if pathPart == "" {
		return v
	}
	return filePrefix + resolvePresentationPath(presentationDir, pathPart)
}

func resolvePresentationPath(presentationDir, p string) string {
	p = strings.TrimSpace(p)
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return filepath.Join(presentationDir, p)
}

func presentationDotenvPath(repoRoot string) string {
	return filepath.Join(repoRoot, "source", "service", "presentation", "service", ".env")
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func npmInstallIfStale(dir string) error {
	pkgStat, err := os.Stat(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil // no package.json, nothing to do
	}
	// node_modules/.package-lock.json is rewritten by npm on every install (npm v7+)
	sentinel := filepath.Join(dir, "node_modules", ".package-lock.json")
	modStat, err := os.Stat(sentinel)
	if err != nil || modStat.ModTime().Before(pkgStat.ModTime()) {
		fmt.Fprintln(os.Stderr, "node_modules outdated or missing — running npm ci")
		cmd := exec.Command("npm", "ci")
		cmd.Dir = dir
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	return nil
}

func workbenchDir(repoRoot string) string {
	return filepath.Join(repoRoot, "source", "service", "presentation", "service", "workbench")
}

func environSlice(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
}

func exitFromCmd(err error) {
	if err == nil {
		os.Exit(0)
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code >= 0 {
			os.Exit(code)
		}
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
