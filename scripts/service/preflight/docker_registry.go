package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const defaultOCIRegistry = "127.0.0.1:11032"

type dockerIndexConfig struct {
	Name   string `json:"Name"`
	Secure bool   `json:"Secure"`
}

type daemonJSON struct {
	InsecureRegistries []string `json:"insecure-registries"`
}

// insecureRegistryError carries a host so logFail can print a colored JSON example.
type insecureRegistryError struct {
	msg  string
	host string
}

func (e *insecureRegistryError) Error() string {
	return e.msg
}

func ociRegistryHost(repoRoot, dotenvFlag string) (string, error) {
	path := resolveDotenvPath(repoRoot, dotenvFlag)
	values, err := loadDotenvJSON(repoRoot, path)
	if err != nil {
		return "", err
	}
	host := strings.TrimSpace(values["INTERNAL__OCI__REGISTRY"])
	if host == "" {
		return defaultOCIRegistry, nil
	}
	return normalizeOCIRegistryHost(host), nil
}

func normalizeOCIRegistryHost(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if i := strings.Index(s, "/"); i >= 0 {
		s = s[:i]
	}
	return s
}

func checkDockerInsecureRegistry(dockerBin, host string) error {
	active, err := dockerRegistryActive(dockerBin, host)
	if err != nil {
		return err
	}
	if active {
		logPass("insecure-registry " + host)
		return nil
	}

	docs := insecureRegistryDocsURL()
	if daemonHas, path := daemonJSONListsRegistry(host); daemonHas {
		return &insecureRegistryError{
			msg: fmt.Sprintf(
				"Docker Engine has %q in %s but it is not active — add %q under insecure-registries, then Apply & Restart\nDocs: %s",
				host, path, host, docs,
			),
			host: host,
		}
	}

	return &insecureRegistryError{
		msg: fmt.Sprintf(
			"Docker Engine must allow insecure registry %s — merge the example below into Docker Engine JSON, then Apply & Restart\nDocs: %s",
			host, docs,
		),
		host: host,
	}
}

func insecureRegistryDocsURL() string {
	switch runtime.GOOS {
	case "darwin":
		return "https://docs.docker.com/desktop/settings/mac/#insecure-registries"
	case "windows":
		return "https://docs.docker.com/desktop/settings/windows/#insecure-registries"
	default:
		return "https://docs.docker.com/engine/daemon/#insecure-registries"
	}
}

func dockerEngineRegistryExample(host string) string {
	keyLine := `  "insecure-registries": [`
	valLine := fmt.Sprintf(`    "%s"`, host)
	closeLine := `  ]`
	if colorEnabled() {
		keyLine = paint(ansiRed, keyLine)
		valLine = paint(ansiRed, valLine)
		closeLine = paint(ansiRed, closeLine)
	}
	return fmt.Sprintf(`
Example:
{
  "builder": {
    "gc": {
      "defaultKeepStorage": "20GB",
      "enabled": true
    }
  },
  "experimental": false,
%s
%s
%s
}
`, keyLine, valLine, closeLine)
}

func dockerRegistryActive(dockerBin, host string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, dockerBin, "info", "--format", "{{json .RegistryConfig.IndexConfigs}}")
	out, err := runQuiet(cmd)
	if err != nil {
		return false, fmt.Errorf("docker info registry config: %w", err)
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" || raw == "null" {
		return false, nil
	}
	var configs map[string]dockerIndexConfig
	if err := json.Unmarshal(out, &configs); err != nil {
		return false, fmt.Errorf("decode docker registry config: %w", err)
	}
	cfg, ok := configs[host]
	return ok && !cfg.Secure, nil
}

func daemonJSONListsRegistry(host string) (bool, string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, ""
	}
	candidates := []string{
		filepath.Join(home, ".docker", "daemon.json"),
		filepath.Join(home, "Library", "Group Containers", "group.com.docker", "daemon.json"),
	}
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var cfg daemonJSON
		if err := json.Unmarshal(data, &cfg); err != nil {
			continue
		}
		for _, entry := range cfg.InsecureRegistries {
			if strings.TrimSpace(entry) == host {
				return true, path
			}
		}
	}
	return false, ""
}
