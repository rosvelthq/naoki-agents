// Command service-down stops local dev infra started by service-preflight (compose, then Supabase).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var composeServices = []string{"mailpit-smtp", "compose-registry"}

var supabaseReadyLine = regexp.MustCompile(`(?m)^(PUBLISHABLE_KEY|ANON_KEY|SERVICE_ROLE_KEY|DB_URL|API_URL)=`)

func main() {
	fs := flag.NewFlagSet("service-down", flag.ExitOnError)
	composeOnly := fs.Bool("compose-only", false, "stop root docker compose only")
	supabaseOnly := fs.Bool("supabase-only", false, "stop local Supabase only")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: service-down [-compose-only] [-supabase-only]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 {
		fs.Usage()
		os.Exit(2)
	}
	if *composeOnly && *supabaseOnly {
		fmt.Fprintln(os.Stderr, "service-down: -compose-only and -supabase-only are mutually exclusive")
		os.Exit(2)
	}

	root, err := gitTopLevel()
	if err != nil {
		logFail(err)
		os.Exit(1)
	}
	if err := run(root, *composeOnly, *supabaseOnly); err != nil {
		logFail(err)
		os.Exit(1)
	}
}

func run(root string, composeOnly, supabaseOnly bool) error {
	logBanner()
	stopCompose := !supabaseOnly
	stopSupabase := !composeOnly

	if stopCompose {
		if err := stopComposeStack(root); err != nil {
			return err
		}
	}
	if stopSupabase {
		if err := stopSupabaseStack(root); err != nil {
			return err
		}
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

func stopComposeStack(root string) error {
	composeFile := filepath.Join(root, "docker-compose.yml")
	if _, err := os.Stat(composeFile); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	logSection("Docker Compose")
	if !composeStackRunning(root, composeFile) {
		logPass("not running")
		return nil
	}

	dockerBin, err := requireExecutable("docker", "https://docs.docker.com/get-docker/")
	if err != nil {
		return err
	}
	compose, err := resolveCompose(dockerBin)
	if err != nil {
		return err
	}

	args := append(append(append([]string{}, compose...), "-f", composeFile, "down"), composeServices...)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = root
	if err := runManaged(cmd, "stopping "+strings.Join(composeServices, ", ")+"…", "docker compose down"); err != nil {
		return err
	}
	logPass("local containers stopped")
	return nil
}

func stopSupabaseStack(root string) error {
	sb, err := requireExecutable("supabase", "https://supabase.com/docs/guides/cli")
	if err != nil {
		return err
	}

	logSection("Supabase")
	if !supabaseRunning(root, sb) {
		logPass("not running")
		return nil
	}

	cmd := exec.Command(sb, "stop")
	cmd.Dir = root
	if err := runManaged(cmd, "stopping local stack (`supabase stop`)…", "supabase stop"); err != nil {
		return err
	}
	logPass("local stack stopped")
	return nil
}

func composeStackRunning(root, composeFile string) bool {
	dockerBin, err := exec.LookPath("docker")
	if err != nil {
		return false
	}
	compose, err := resolveCompose(dockerBin)
	if err != nil {
		return false
	}
	states, err := composeRunningStates(root, compose, composeFile)
	if err != nil {
		return false
	}
	for _, svc := range composeServices {
		if strings.EqualFold(states[svc], "running") {
			return true
		}
	}
	return false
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
		return nil, err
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
	return nil, fmt.Errorf("neither `docker compose` nor `docker-compose` is available")
}

func supabaseRunning(root, supabaseBin string) bool {
	cmd := exec.Command(supabaseBin, "status", "-o", "env")
	cmd.Dir = root
	out, err := runQuiet(cmd)
	if err != nil {
		return false
	}
	return supabaseReadyLine.MatchString(string(out))
}

func requireExecutable(name, hint string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s not found on PATH — %s", name, hint)
	}
	return path, nil
}
