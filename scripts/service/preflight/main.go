// Command service-preflight checks local dev dependencies and starts Supabase + root compose if needed.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var supabaseReadyLine = regexp.MustCompile(`(?m)^(PUBLISHABLE_KEY|ANON_KEY|SERVICE_ROLE_KEY|DB_URL|API_URL)=`)

// composeServices lists root docker-compose.yml services started for local dev.
var composeServices = []string{"mailpit-smtp", "compose-registry"}

func main() {
	fs := flag.NewFlagSet("service-preflight", flag.ExitOnError)
	dotenv := fs.String("dotenv", "", "path to .env (default: presentation service .env under git top-level)")
	minimal := fs.Bool("minimal", false, "day-1 setup: .env + Supabase + Docker engine only (no GitHub PEM, registry, or compose)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: service-preflight [-dotenv path] [--minimal]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 {
		fs.Usage()
		os.Exit(2)
	}

	root, err := gitTopLevel()
	if err != nil {
		logFail(err)
		os.Exit(1)
	}
	if err := run(root, *dotenv, *minimal); err != nil {
		logFail(err)
		os.Exit(1)
	}
}

func run(root, dotenvFlag string, minimal bool) error {
	logBanner(minimal)
	if err := checkPresentationEnv(root, dotenvFlag, minimal); err != nil {
		return err
	}
	sb, err := requireExecutable("supabase", supabaseInstallHint())
	if err != nil {
		return err
	}
	dockerBin, err := requireExecutable("docker", dockerInstallHint())
	if err != nil {
		return err
	}
	if err := checkDockerEngine(root, dotenvFlag, dockerBin, minimal); err != nil {
		return err
	}
	if err := ensureSupabase(root, sb); err != nil {
		return err
	}
	if minimal {
		logDone()
		return nil
	}
	compose, err := resolveCompose(dockerBin)
	if err != nil {
		return err
	}
	if err := ensureCompose(root, compose); err != nil {
		return err
	}
	logDone()
	return nil
}

func gitTopLevel() (string, error) {
	out, err := runQuiet(exec.Command("git", "rev-parse", "--show-toplevel"))
	if err != nil {
		return "", fmt.Errorf("git top-level: %w", err)
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func requireExecutable(name, hint string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s not found on PATH — %s", name, hint)
	}
	return path, nil
}

func supabaseInstallHint() string {
	switch runtime.GOOS {
	case "darwin":
		return "brew install supabase/tap/supabase, or see https://supabase.com/docs/guides/cli"
	default:
		return "see https://supabase.com/docs/guides/cli"
	}
}

func dockerInstallHint() string {
	switch runtime.GOOS {
	case "darwin":
		return "install Docker Desktop, or colima/lima with DOCKER_HOST set — https://docs.docker.com/get-docker/"
	case "windows":
		return "install Docker Desktop — https://docs.docker.com/desktop/install/windows-install/"
	default:
		return "https://docs.docker.com/get-docker/"
	}
}

func resolveCompose(dockerBin string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, dockerBin, "compose", "version", "--short")
	if _, err := runQuiet(cmd); err == nil {
		return []string{dockerBin, "compose"}, nil
	}
	if path, err := exec.LookPath("docker-compose"); err == nil {
		return []string{path}, nil
	}
	return nil, fmt.Errorf("neither `docker compose` nor `docker-compose` is available — %s", dockerInstallHint())
}

func checkDockerEngine(repoRoot, dotenvFlag, dockerBin string, minimal bool) error {
	logSection("Docker Engine")
	if host := strings.TrimSpace(os.Getenv("DOCKER_HOST")); host != "" {
		logNote("DOCKER_HOST=%s", host)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ver := exec.CommandContext(ctx, dockerBin, "version", "--format", "{{.Server.Version}}")
	out, err := runQuiet(ver)
	if err != nil {
		return fmt.Errorf("docker is installed but the engine is not reachable (`docker version` failed) — start Docker Desktop or your VM, or set DOCKER_HOST — %w", err)
	}
	serverVer := strings.TrimSpace(string(out))
	if serverVer == "" {
		return fmt.Errorf("docker client works but server version is empty — is the daemon running?")
	}
	engineDetail := "engine " + serverVer
	if ctxName, err := dockerContextShow(dockerBin); err == nil && ctxName != "" {
		engineDetail += " · " + ctxName
	}
	logPass(engineDetail)

	info := exec.CommandContext(ctx, dockerBin, "info", "--format", "{{if .ServerErrors}}{{json .ServerErrors}}{{end}}")
	infoOut, err := runQuiet(info)
	if err != nil {
		return fmt.Errorf("docker info: %w", err)
	}
	if errs := strings.TrimSpace(string(infoOut)); errs != "" && errs != "null" && errs != "[]" {
		return fmt.Errorf("docker engine reported errors: %s", errs)
	}

	if minimal {
		return nil
	}
	registryHost, err := ociRegistryHost(repoRoot, dotenvFlag)
	if err != nil {
		return err
	}
	return checkDockerInsecureRegistry(dockerBin, registryHost)
}

func dockerContextShow(dockerBin string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, dockerBin, "context", "show")
	out, err := runQuiet(cmd)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func ensureSupabase(root, supabaseBin string) error {
	logSection("Supabase")
	if supabaseStatusReady(root, supabaseBin) {
		logPass("local stack")
		return nil
	}
	start := exec.Command(supabaseBin, "start")
	start.Dir = root
	if err := runManaged(start, "starting local stack (`supabase start`)…", "supabase start"); err != nil {
		return err
	}
	return waitSupabaseReady(root, supabaseBin)
}

func supabaseStatusReady(root, supabaseBin string) bool {
	raw := supabaseStatusEnv(root, supabaseBin)
	return supabaseReadyLine.MatchString(raw)
}

func supabaseStatusEnv(root, supabaseBin string) string {
	cmd := exec.Command(supabaseBin, "status", "-o", "env")
	cmd.Dir = root
	out, err := runQuiet(cmd)
	if err != nil {
		return ""
	}
	return string(out)
}

func waitSupabaseReady(root, supabaseBin string) error {
	for range 120 {
		if supabaseStatusReady(root, supabaseBin) {
			logPass("local stack")
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("timed out waiting for supabase status env (API_URL, DB_URL, keys)")
}

func ensureCompose(root string, compose []string) error {
	composeFile := filepath.Join(root, "docker-compose.yml")
	if _, err := os.Stat(composeFile); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	logSection("Docker Compose")
	running, err := composeRunningStates(root, compose, composeFile)
	if err != nil {
		return err
	}
	var need []string
	for _, svc := range composeServices {
		if !strings.EqualFold(running[svc], "running") {
			need = append(need, svc)
		}
	}
	if len(need) == 0 {
		logPass("local containers")
		return nil
	}
	args := append(append(append([]string{}, compose...), "-f", composeFile, "up", "-d"), composeServices...)
	up := exec.Command(args[0], args[1:]...)
	up.Dir = root
	progress := "starting " + strings.Join(need, ", ") + "…"
	if err := runManaged(up, progress, "docker compose up"); err != nil {
		return err
	}
	return waitComposeRunning(root, compose, composeFile)
}

func composeRunningStates(root string, compose []string, composeFile string) (map[string]string, error) {
	args := append(append(append([]string{}, compose...), "-f", composeFile, "ps", "--format", "{{.Service}}\t{{.State}}"), composeServices...)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = root
	out, err := runQuiet(cmd)
	if len(out) > 0 {
		return parseComposePS(out), nil
	}
	if err != nil {
		return nil, fmt.Errorf("docker compose ps: %w", err)
	}
	return parseComposePS(out), nil
}

func parseComposePS(out []byte) map[string]string {
	states := make(map[string]string)
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		svc, state, ok := strings.Cut(line, "\t")
		if !ok {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				svc, state = parts[0], parts[len(parts)-1]
			} else {
				continue
			}
		}
		states[strings.TrimSpace(svc)] = strings.TrimSpace(state)
	}
	return states
}

func waitComposeRunning(root string, compose []string, composeFile string) error {
	for range 60 {
		states, err := composeRunningStates(root, compose, composeFile)
		if err != nil {
			return err
		}
		ok := true
		for _, svc := range composeServices {
			if !strings.EqualFold(states[svc], "running") {
				ok = false
				break
			}
		}
		if ok {
			logPass("local containers")
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("timed out waiting for %v to reach running state", composeServices)
}
