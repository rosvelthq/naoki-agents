package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"naokiagents/service/core/domain/naokifile"
)

// Docker holds the runtime state, not nkfile. Everything a later command needs
// about a service is written onto its container as a label at `up` time and read
// back from there, so nkfile keeps no files and two shells never disagree.
const (
	labelNaokifile     = "dev.naoki.naokifile"
	labelProject       = "dev.naoki.project"
	labelService       = "dev.naoki.service"
	labelWorkdir       = "dev.naoki.workdir"
	labelRouteID       = "dev.naoki.route_id"
	labelPublicURL     = "dev.naoki.public_url"
	labelContainerPort = "dev.naoki.container_port"
	labelRouted        = "dev.naoki.routed"
	labelAddon         = "dev.naoki.addon"
	labelProxyPort     = "dev.naoki.proxy_port"
)

type sessionState struct {
	Project     string
	ProxyPort   int
	Services    []sessionService
	Addons      []sessionService
	ResourceIDs []string
	Stopped     []string
}

type sessionService struct {
	Slug          string
	ContainerID   string
	Naokifile     string
	Workdir       string
	RouteID       string
	PublicURL     string
	ContainerPort int
	HostPort      int
	Routed        bool

	// Env is the environment the container actually received. Scripts resolve
	// their ${VAR} references against it, the same way the platform resolves
	// them against the workspace's EnvValues.
	Env map[string]string
}

// naoki parses the NAOKIFILE the container was booted from. It is the service's
// own copy: editing the file on disk afterwards does not change what a running
// container's `exec` does, which is the honest behavior — and it is the only
// thing that can work for a service declared with --service text.
func (s sessionService) naoki() (naokifile.Naokifile, error) {
	if strings.TrimSpace(s.Naokifile) == "" {
		return naokifile.Naokifile{}, fmt.Errorf("%s: container carries no NAOKIFILE label — started outside nkfile?", s.Slug)
	}
	res, err := naokifileParser.Parse(context.Background(), []byte(s.Naokifile))
	if err != nil {
		return naokifile.Naokifile{}, fmt.Errorf("%s: %w", s.Slug, err)
	}
	return res.Naokifile, nil
}

type dockerInspect struct {
	ID     string `json:"Id"`
	Name   string `json:"Name"`
	Config struct {
		Image  string            `json:"Image"`
		Env    []string          `json:"Env"`
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	NetworkSettings struct {
		Ports map[string][]struct {
			HostIP   string `json:"HostIp"`
			HostPort string `json:"HostPort"`
		} `json:"Ports"`
	} `json:"NetworkSettings"`
	State struct {
		Running  bool   `json:"Running"`
		Status   string `json:"Status"`
		ExitCode int    `json:"ExitCode"`
		Error    string `json:"Error"`
	} `json:"State"`
}

func loadProject(project string) (sessionState, error) {
	cmd := exec.Command("docker", "container", "ls", "-a",
		"--filter", "label=com.docker.compose.project="+project,
		"--format", "{{.ID}}")
	out, err := cmd.Output()
	if err != nil {
		return sessionState{}, fmt.Errorf("discover project %s: %w", project, err)
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		return sessionState{}, fmt.Errorf("no active project %q — run nkfile up first", project)
	}
	sess := sessionState{Project: project}
	for _, id := range ids {
		raw, err := exec.Command("docker", "inspect", id).Output()
		if err != nil {
			return sessionState{}, fmt.Errorf("inspect %s: %w", id, err)
		}
		var rows []dockerInspect
		if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 1 {
			return sessionState{}, fmt.Errorf("inspect %s: invalid response", id)
		}
		row := rows[0]
		sess.ResourceIDs = append(sess.ResourceIDs, row.ID)
		if !row.State.Running {
			name := strings.TrimPrefix(row.Name, "/")
			sess.Stopped = append(sess.Stopped, fmt.Sprintf("%s (%s, exit %d: %s)", name, row.State.Status, row.State.ExitCode, row.State.Error))
		}
		labels := row.Config.Labels
		if labels[labelAddon] == "proxy" {
			sess.ProxyPort, _ = strconv.Atoi(labels[labelProxyPort])
			sess.Addons = append(sess.Addons, sessionService{
				Slug:        labels["com.docker.compose.service"],
				ContainerID: row.ID,
			})
			continue
		}
		slug := labels[labelService]
		if slug == "" {
			continue
		}
		port, _ := strconv.Atoi(labels[labelContainerPort])
		hostPort := 0
		if published := row.NetworkSettings.Ports[strconv.Itoa(port)+"/tcp"]; len(published) > 0 {
			hostPort, _ = strconv.Atoi(published[0].HostPort)
		}
		sess.Services = append(sess.Services, sessionService{
			Slug:          slug,
			ContainerID:   row.ID,
			Naokifile:     labels[labelNaokifile],
			Workdir:       labels[labelWorkdir],
			RouteID:       labels[labelRouteID],
			PublicURL:     labels[labelPublicURL],
			ContainerPort: port,
			HostPort:      hostPort,
			Routed:        labels[labelRouted] == "true",
			Env:           envMap(row.Config.Env),
		})
	}
	if len(sess.Services) == 0 {
		return sessionState{}, fmt.Errorf("project %q has no nkfile services", project)
	}
	return sess, nil
}

// envMap turns docker's KEY=VALUE list into the scope shape scripts resolve
// against. A value may itself contain '=', so only the first one splits.
func envMap(entries []string) map[string]string {
	out := make(map[string]string, len(entries))
	for _, entry := range entries {
		if k, v, ok := strings.Cut(entry, "="); ok {
			out[k] = v
		}
	}
	return out
}

func sessionServiceBySlug(sess sessionState, slug string) (sessionService, error) {
	slug = strings.TrimSpace(slug)
	for _, service := range sess.Services {
		if service.Slug == slug {
			return service, nil
		}
	}
	for _, addon := range sess.Addons {
		if addon.Slug == slug {
			return addon, nil
		}
	}
	return sessionService{}, fmt.Errorf("service %q not in project %q (have: %s)", slug, sess.Project, sessionSlugs(sess))
}

func sessionSlugs(sess sessionState) string {
	parts := make([]string, 0, len(sess.Services))
	for _, service := range sess.Services {
		parts = append(parts, service.Slug)
	}
	return strings.Join(parts, ", ")
}

// projectName settles the -p flag. Defaulting to the current directory means a
// developer who runs `nkfile up` and later `nkfile down` in the same repository
// hits the same project without having to name it twice.
func projectName(explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return sanitizeProjectName(explicit)
	}
	if value := strings.TrimSpace(os.Getenv("NKFILE_PROJECT")); value != "" {
		return sanitizeProjectName(value)
	}
	wd, err := os.Getwd()
	if err != nil {
		return "nkfile"
	}
	return sanitizeProjectName(filepath.Base(wd))
}

func sanitizeProjectName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case b.Len() > 0 && !lastDash:
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "nkfile"
	}
	return out
}
