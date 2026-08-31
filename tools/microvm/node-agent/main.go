// node-agent boots Firecracker microVMs for the Naoki microvm environments adapter.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	hostCIDR    = "172.16.0.1/30"
	guestAgentP = 9090
	dataDir     = "/var/lib/naoki"
)

type server struct {
	mu       sync.Mutex
	projects map[string]*project
	scripts  string
}

type project struct {
	jobID      string
	vms        map[string]*vm
	status     string
	statusEnvs []envResp
}

type vm struct {
	name    string
	tap     string
	guestIP string
	fcPID   int
	rootfs  string
	image   string
	ports   []int
}

type portReq struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol,omitempty"`
}

type envReq struct {
	Name       string            `json:"name"`
	Image      string            `json:"image"`
	Ports      []portReq         `json:"ports"`
	CPU        int               `json:"cpu,omitempty"`
	Memory     int               `json:"memory,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	Command    []string          `json:"command,omitempty"`
	WorkingDir string            `json:"workingDir,omitempty"`
}

type createReq struct {
	Environments []envReq `json:"environments"`
	TTLMinutes   int      `json:"ttlMinutes"`
}

type envResp struct {
	Name     string `json:"name"`
	Host     string `json:"host"`
	Ports    []int  `json:"ports"`
	Endpoint string `json:"endpoint"`
	Status   string `json:"status"`
	Error    string `json:"error,omitempty"`
}

type projectResp struct {
	ProjectID    string    `json:"projectId"`
	Namespace    string    `json:"namespace"`
	Status       string    `json:"status"`
	Error        string    `json:"error,omitempty"`
	Environments []envResp `json:"environments"`
}

type execReq struct {
	Command        []string `json:"command"`
	Workdir        string   `json:"workDir,omitempty"`
	TimeoutSeconds int      `json:"timeoutSeconds"`
}

type execResp struct {
	ExitCode int    `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Error    string `json:"error,omitempty"`
}

func main() {
	scripts := os.Getenv("NAOKI_MICROVM_SCRIPTS")
	if scripts == "" {
		scripts = "/naoki/ovh-investigation/tools/microvm/scripts"
	}
	s := &server{
		projects: make(map[string]*project),
		scripts:  scripts,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /v1/projects/{projectId}/environments", s.handleGet)
	mux.HandleFunc("POST /v1/projects/{projectId}/environments", s.handleCreate)
	mux.HandleFunc("DELETE /v1/projects/{projectId}/environments", s.handleDelete)
	mux.HandleFunc("POST /v1/projects/{projectId}/environments/{name}/exec", s.handleExec)

	addr := os.Getenv("NAOKI_NODE_AGENT_ADDR")
	if addr == "" {
		addr = ":8090"
	}
	log.Printf("node-agent listening on %s scripts=%s", addr, scripts)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func (s *server) handleGet(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	s.mu.Lock()
	p, ok := s.projects[projectID]
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.projectResp(p))
}

func (s *server) handleCreate(w http.ResponseWriter, r *http.Request) {
	projectID := strings.TrimSpace(r.PathValue("projectId"))
	if projectID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "projectId required"})
		return
	}
	var req createReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if len(req.Environments) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "environments required"})
		return
	}

	s.mu.Lock()
	if _, exists := s.projects[projectID]; exists {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "project already exists"})
		return
	}
	p := &project{jobID: projectID, vms: make(map[string]*vm)}
	s.projects[projectID] = p
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()

	responses := make([]envResp, 0, len(req.Environments))
	status := "running"
	for _, env := range req.Environments {
		resp, err := s.bootEnv(ctx, p, env)
		if err != nil {
			resp = envResp{
				Name:   env.Name,
				Status: "failed",
				Error:  err.Error(),
			}
			status = "failed"
		}
		responses = append(responses, resp)
	}
	if status == "failed" {
		_ = s.destroyProject(context.Background(), projectID)
	}

	p.status = status
	p.statusEnvs = responses
	writeJSON(w, http.StatusAccepted, projectResp{
		ProjectID:    projectID,
		Namespace:    projectID + ".naoki.local",
		Status:       status,
		Environments: responses,
	})
}

func (s *server) handleDelete(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if err := s.destroyProject(r.Context(), projectID); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleExec(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	name := r.PathValue("name")
	var req execReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	p, ok := s.projects[projectID]
	if !ok {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "project not found"})
		return
	}
	v, ok := p.vms[name]
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "environment not found"})
		return
	}
	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	result, err := guestExec(ctx, v.guestIP, req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, execResp{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *server) projectResp(p *project) projectResp {
	if len(p.statusEnvs) > 0 {
		st := p.status
		if st == "" {
			st = "running"
		}
		return projectResp{
			ProjectID:    p.jobID,
			Namespace:    p.jobID + ".naoki.local",
			Status:       st,
			Environments: p.statusEnvs,
		}
	}
	envs := make([]envResp, 0, len(p.vms))
	for name, v := range p.vms {
		port := 8022
		if len(v.ports) > 0 {
			port = v.ports[0]
		}
		envs = append(envs, envResp{
			Name:     name,
			Host:     v.guestIP,
			Ports:    []int{port},
			Endpoint: fmt.Sprintf("%s:%d", v.guestIP, port),
			Status:   "running",
		})
		_ = name
	}
	return projectResp{
		ProjectID:    p.jobID,
		Namespace:    p.jobID + ".naoki.local",
		Status:       "running",
		Environments: envs,
	}
}

func (s *server) bootEnv(ctx context.Context, p *project, env envReq) (envResp, error) {
	name := strings.TrimSpace(env.Name)
	image := strings.TrimSpace(env.Image)
	if name == "" || image == "" {
		return envResp{}, errors.New("name and image required")
	}
	memMiB := env.Memory / (1024 * 1024)
	if memMiB <= 0 {
		memMiB = 512
	}
	vcpu := env.CPU
	if vcpu <= 0 {
		vcpu = 1
	}

	if err := runScript(ctx, filepath.Join(s.scripts, "ensure-kernel.sh")); err != nil {
		return envResp{}, fmt.Errorf("kernel: %w", err)
	}

	guestBin := filepath.Join(dataDir, "guest-agent")
	if err := s.buildGuestAgent(ctx, guestBin); err != nil {
		return envResp{}, err
	}

	safeImage := strings.NewReplacer("/", "_", ":", "_", "@", "_").Replace(image)
	rootfs := filepath.Join(dataDir, "rootfs", safeImage+".ext4")
	if err := os.MkdirAll(filepath.Dir(rootfs), 0o755); err != nil {
		return envResp{}, err
	}
	if err := runScript(ctx, filepath.Join(s.scripts, "build-rootfs-from-oci.sh"), image, rootfs, guestBin); err != nil {
		return envResp{}, fmt.Errorf("rootfs: %w", err)
	}

	tap := fmt.Sprintf("naoki-%s-%s", sanitizeID(p.jobID), sanitizeID(name))
	if len(tap) > 15 {
		tap = tap[:15]
	}
	guestIP := "172.16.0.2"
	if err := setupTap(ctx, tap, hostCIDR); err != nil {
		return envResp{}, fmt.Errorf("network: %w", err)
	}
	if err := enableGuestEgress(ctx, tap); err != nil {
		_ = teardownTap(tap)
		return envResp{}, fmt.Errorf("guest egress: %w", err)
	}

	vmDir := filepath.Join(dataDir, "vms", sanitizeID(p.jobID), sanitizeID(name))
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		_ = teardownTap(tap)
		return envResp{}, err
	}
	fcSock := filepath.Join(vmDir, "firecracker.sock")
	cfgPath := filepath.Join(vmDir, "config.json")
	bootArgs := "console=ttyS0 reboot=k panic=1 pci=off init=/sbin/init ip=172.16.0.2::172.16.0.1:255.255.255.252"
	if runtime.GOARCH == "arm64" {
		bootArgs = "keep_bootcon " + bootArgs
	}
	cfg := map[string]any{
		"boot-source": map[string]any{
			"kernel_image_path": filepath.Join(dataDir, "vmlinux"),
			"boot_args":         bootArgs,
		},
		"drives": []any{
			map[string]any{
				"drive_id":       "rootfs",
				"path_on_host":   rootfs,
				"is_root_device": true,
				"is_read_only":   false,
			},
		},
		"network-interfaces": []any{
			map[string]any{
				"iface_id":      "eth0",
				"guest_mac":     "AA:FC:00:00:01:01",
				"host_dev_name": tap,
			},
		},
		"machine-config": map[string]any{
			"vcpu_count":   vcpu,
			"mem_size_mib": memMiB,
		},
	}
	if err := writeJSONFile(cfgPath, cfg); err != nil {
		_ = teardownTap(tap)
		return envResp{}, err
	}

	pid, err := startFirecracker(fcSock, cfgPath)
	if err != nil {
		_ = teardownTap(tap)
		return envResp{}, err
	}

	if err := waitGuestAgent(ctx, guestIP); err != nil {
		_ = stopFirecracker(pid)
		_ = teardownTap(tap)
		return envResp{}, err
	}

	port := 8022
	if len(env.Ports) > 0 {
		port = env.Ports[0].Port
	}
	p.vms[name] = &vm{
		name:    name,
		tap:     tap,
		guestIP: guestIP,
		fcPID:   pid,
		rootfs:  rootfs,
		image:   image,
		ports:   []int{port},
	}

	return envResp{
		Name:     name,
		Host:     guestIP,
		Ports:    []int{port},
		Endpoint: fmt.Sprintf("%s:%d", guestIP, port),
		Status:   "running",
	}, nil
}

func (s *server) destroyProject(_ context.Context, projectID string) error {
	s.mu.Lock()
	p, ok := s.projects[projectID]
	if !ok {
		s.mu.Unlock()
		return errors.New("not found")
	}
	delete(s.projects, projectID)
	s.mu.Unlock()
	for _, v := range p.vms {
		_ = stopFirecracker(v.fcPID)
		_ = teardownTap(v.tap)
	}
	return nil
}

func (s *server) buildGuestAgent(ctx context.Context, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	src := filepath.Join(filepath.Dir(s.scripts), "guest-agent")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", dest, ".")
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+goArch())
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("build guest-agent: %w: %s", err, out)
	}
	return nil
}

func goArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "amd64"
	default:
		return "arm64"
	}
}

func runScript(ctx context.Context, script string, args ...string) error {
	cmd := exec.CommandContext(ctx, "bash", append([]string{script}, args...)...)
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", script, err, out)
	}
	return nil
}

func setupTap(ctx context.Context, tap, cidr string) error {
	steps := [][]string{
		{"ip", "tuntap", "add", tap, "mode", "tap"},
		{"ip", "addr", "add", cidr, "dev", tap},
		{"ip", "link", "set", tap, "up"},
	}
	for _, args := range steps {
		if err := runCmd(ctx, "sudo", args...); err != nil {
			if strings.Contains(err.Error(), "File exists") {
				continue
			}
			return err
		}
	}
	return nil
}

func enableGuestEgress(ctx context.Context, tap string) error {
	if os.Getenv("NAOKI_MICROVM_DISABLE_GUEST_EGRESS") == "1" {
		return nil
	}
	out, err := exec.CommandContext(ctx, "ip", "route", "show", "default").CombinedOutput()
	if err != nil {
		return fmt.Errorf("default route: %w: %s", err, out)
	}
	fields := strings.Fields(string(out))
	var uplink string
	for i, f := range fields {
		if f == "dev" && i+1 < len(fields) {
			uplink = fields[i+1]
			break
		}
	}
	if uplink == "" {
		return errors.New("default route uplink not found")
	}
	guestNet := strings.Split(hostCIDR, "/")[0]
	if idx := strings.LastIndex(guestNet, "."); idx > 0 {
		guestNet = guestNet[:idx] + ".0/30"
	}
	rules := [][]string{
		{"iptables", "-t", "nat", "-C", "POSTROUTING", "-s", guestNet, "-o", uplink, "-j", "MASQUERADE"},
	}
	for _, args := range rules {
		if err := runCmd(ctx, "sudo", args...); err == nil {
			return enableTapForward(ctx, tap, uplink)
		}
	}
	if err := runCmd(ctx, "sudo", "iptables", "-t", "nat", "-A", "POSTROUTING", "-s", guestNet, "-o", uplink, "-j", "MASQUERADE"); err != nil {
		return err
	}
	return enableTapForward(ctx, tap, uplink)
}

func enableTapForward(ctx context.Context, tap, uplink string) error {
	forwardRules := [][]string{
		{"iptables", "-C", "FORWARD", "-i", tap, "-o", uplink, "-j", "ACCEPT"},
	}
	for _, args := range forwardRules {
		if err := runCmd(ctx, "sudo", args...); err == nil {
			return nil
		}
	}
	if err := runCmd(ctx, "sudo", "iptables", "-A", "FORWARD", "-i", tap, "-o", uplink, "-j", "ACCEPT"); err != nil {
		return err
	}
	return runCmd(ctx, "sudo", "iptables", "-A", "FORWARD", "-i", uplink, "-o", tap, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT")
}

func teardownTap(tap string) error {
	return runCmd(context.Background(), "sudo", "ip", "link", "delete", tap)
}

func startFirecracker(sock, cfg string) (int, error) {
	_ = os.Remove(sock)
	cmd := exec.Command("firecracker", "--api-sock", sock, "--config-file", cfg)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	return cmd.Process.Pid, nil
}

func stopFirecracker(pid int) error {
	if pid <= 0 {
		return nil
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return nil
	}
	return proc.Kill()
}

func waitGuestAgent(ctx context.Context, guestIP string) error {
	url := fmt.Sprintf("http://%s:%d/healthz", guestIP, guestAgentP)
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(2 * time.Minute)
	}
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return errors.New("guest agent timeout")
}

func guestExec(ctx context.Context, guestIP string, req execReq) (execResp, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return execResp{}, err
	}
	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		fmt.Sprintf("http://%s:%d/exec", guestIP, guestAgentP),
		bytes.NewReader(body),
	)
	if err != nil {
		return execResp{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return execResp{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return execResp{}, err
	}
	if resp.StatusCode >= 400 {
		return execResp{}, fmt.Errorf("guest exec HTTP %d: %s", resp.StatusCode, raw)
	}
	var out execResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return execResp{}, err
	}
	return out, nil
}

func runCmd(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %v: %w: %s", name, args, err, out)
	}
	return nil
}

func sanitizeID(s string) string {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer("/", "-", ":", "-", "@", "-", " ", "-").Replace(s)
	if s == "" {
		return "x"
	}
	return s
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONFile(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}
