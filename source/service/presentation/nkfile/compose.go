package main

import (
	"fmt"
	"html"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const composeControlCommand = `trap 'exit 0' TERM INT; while :; do sleep 3600 & wait $!; done`

type composeDocument struct {
	Name     string                    `yaml:"name,omitempty"`
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Image       string                               `yaml:"image"`
	Entrypoint  []string                             `yaml:"entrypoint"`
	Command     []string                             `yaml:"command"`
	WorkingDir  string                               `yaml:"working_dir,omitempty"`
	Environment map[string]string                    `yaml:"environment,omitempty"`
	Volumes     []string                             `yaml:"volumes,omitempty"`
	Ports       []string                             `yaml:"ports,omitempty"`
	Labels      map[string]string                    `yaml:"labels,omitempty"`
	Networks    map[string]composeNetworkAttachment  `yaml:"networks,omitempty"`
}

// composeNetworkAttachment is Compose v3 per-service network config (aliases).
type composeNetworkAttachment struct {
	Aliases []string `yaml:"aliases,omitempty"`
}

func writeCompose(path, project string, services map[string]composeService) error {
	// Every string Compose can interpolate has to be escaped, not just the ones
	// that usually contain a dollar. Labels carry the NAOKIFILE itself, which is
	// full of ${nki.…} — Compose would either blank them out or refuse the file.
	for slug, service := range services {
		for key, value := range service.Environment {
			service.Environment[key] = composeLiteral(value)
		}
		for key, value := range service.Labels {
			service.Labels[key] = composeLiteral(value)
		}
		for i, value := range service.Command {
			service.Command[i] = composeLiteral(value)
		}
		services[slug] = service
	}
	doc := composeDocument{Name: project, Services: services}
	data, err := yaml.Marshal(doc)
	if err != nil {
		return fmt.Errorf("marshal compose: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Compose interpolates dollar-prefixed values while loading YAML. Doubling the
// dollar preserves NKI defaults, shell variables and proxy config verbatim in
// the resulting container.
func composeLiteral(value string) string {
	return strings.ReplaceAll(value, "$", "$$")
}

func runCompose(composeFile, project string, args ...string) error {
	command := append([]string{"compose", "-f", composeFile, "-p", project}, args...)
	cmd := exec.Command("docker", command...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker %s: %w", strings.Join(command, " "), err)
	}
	return nil
}

func runDocker(args ...string) error {
	cmd := exec.Command("docker", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func dockerOutput(args ...string) (string, error) {
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker %s: %w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func availableProxyPort(start int) (int, error) {
	for port := start; port <= 65535; port++ {
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			continue
		}
		_ = listener.Close()
		return port, nil
	}
	return 0, fmt.Errorf("no available local proxy port at or above %d", start)
}

// proxyService is the CLI's simplified local edge: one container, one published
// port. Presentation-only — not the platform environments proxy.
//
// Routing is explicit, not invented:
//   - apex (localhost / {host} / unmatched Host) → static index of links
//   - {slug}.{host} → that service, where slug is the same identity IMAGE.PORTS
//     already declared via ${nki.service.<slug>.port} (and NKI public URLs)
func proxyService(plan planResult, host string, port int) composeService {
	var config strings.Builder
	config.WriteString("events {}\\nhttp {\\n")
	config.WriteString("  server_names_hash_bucket_size 128;\\n")
	config.WriteString("  map $http_upgrade $connection_upgrade { default upgrade; '' close; }\\n")
	// Apex first as default_server so a bare http://127.0.0.1:<port> never falls
	// through to a random app just because it happened to be first in the plan.
	config.WriteString("  server {\\n")
	config.WriteString("    listen 8080 default_server;\\n")
	fmt.Fprintf(&config, "    server_name %s _;\\n", host)
	config.WriteString("    root /usr/share/nginx/html;\\n")
	config.WriteString("    location / { try_files /index.html =404; }\\n")
	config.WriteString("  }\\n")
	for _, service := range plan.Services {
		if !service.Routed || service.ContainerPort <= 0 {
			continue
		}
		fmt.Fprintf(&config, "  server {\\n")
		fmt.Fprintf(&config, "    listen 8080;\\n")
		fmt.Fprintf(&config, "    server_name %s.%s;\\n", service.Slug, host)
		fmt.Fprintf(&config, "    location / {\\n")
		fmt.Fprintf(&config, "      proxy_pass http://%s:%d;\\n", service.Slug, service.ContainerPort)
		config.WriteString("      proxy_http_version 1.1;\\n")
		config.WriteString("      proxy_set_header Host $host;\\n")
		config.WriteString("      proxy_set_header Upgrade $http_upgrade;\\n")
		config.WriteString("      proxy_set_header Connection $connection_upgrade;\\n")
		config.WriteString("    }\\n")
		config.WriteString("  }\\n")
	}
	config.WriteString("}\\n")

	command := fmt.Sprintf(
		"printf '%%b' %s > /etc/nginx/nginx.conf && printf '%%s' %s > /usr/share/nginx/html/index.html && exec nginx -g 'daemon off;'",
		shellSingleQuote(config.String()),
		shellSingleQuote(proxyIndexHTML(plan, host, port)),
	)
	return composeService{
		Image:      "nginx:1.27-alpine",
		Entrypoint: []string{"/bin/sh", "-c"},
		Command:    []string{command},
		Ports:      []string{fmt.Sprintf("127.0.0.1:%d:8080", port)},
		Labels: map[string]string{
			labelAddon:     "proxy",
			labelProxyPort: strconv.Itoa(port),
		},
	}
}

// proxyIndexHTML is the apex page: one link per routed service, labeled with the
// slug that IMAGE.PORTS already chose. No entry picking, no redirects.
func proxyIndexHTML(plan planResult, host string, port int) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">")
	b.WriteString("<title>nkfile proxy</title>")
	b.WriteString("<style>")
	b.WriteString("body{font:16px/1.45 ui-sans-serif,system-ui,sans-serif;max-width:42rem;margin:2rem auto;padding:0 1rem;color:#111}")
	b.WriteString("h1{font-size:1.25rem;margin:0 0 .75rem} p,li{margin:.4rem 0}")
	b.WriteString("code{font:0.9em/1.3 ui-monospace,monospace} a{color:#06c}")
	b.WriteString("</style></head><body>")
	fmt.Fprintf(&b, "<h1>nkfile proxy · %s:%d</h1>\n", html.EscapeString(host), port)
	b.WriteString("<p>Each subdomain is the service <strong>slug</strong> from ")
	b.WriteString("<code>${nki.service.&lt;slug&gt;.port}</code> in <code>IMAGE.PORTS</code> ")
	b.WriteString("— the same name NKI and Compose already use. Apex is this index only.</p>\n<ul>\n")
	for _, service := range plan.Services {
		if !service.Routed || service.ContainerPort <= 0 {
			continue
		}
		url := strings.TrimSpace(service.PublicURL)
		if url == "" {
			url = fmt.Sprintf("http://%s.%s:%d", service.Slug, host, port)
		}
		fmt.Fprintf(&b,
			"<li><a href=\"%s\"><code>%s</code></a> — %s</li>\n",
			html.EscapeString(url),
			html.EscapeString(service.Slug),
			html.EscapeString(url),
		)
	}
	b.WriteString("</ul>\n</body></html>\n")
	return b.String()
}

func shellSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
