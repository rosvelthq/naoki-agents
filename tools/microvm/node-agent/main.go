// node-agent boots Firecracker microVMs for the Naoki microvm environments adapter.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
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
	guestAgentP = 9090
	dataDir     = "/var/lib/naoki"
)

type server struct {
	mu       sync.Mutex
	projects map[string]*project
	scripts  string
}

type project struct {
	jobID         string
	vms           map[string]*vm
	status        string
	statusEnvs    []envResp
	bridge        string
	gateway       string
	subnetOctet   int
	nextGuestHost int
	dnsmasqPID    int
}

type vm struct {
	name           string
	tap            string
	guestIP        string
	fcPID          int
	rootfs         string
	image          string
	containerPorts []int
	publishedPorts []int
	forwards       []*exec.Cmd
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
	Name           string `json:"name"`
	Host           string `json:"host"`
	Ports          []int  `json:"ports"`
	ContainerPorts []int  `json:"containerPorts,omitempty"`
	PublishedHost  string `json:"publishedHost,omitempty"`
	PublishedPorts []int  `json:"publishedPorts,omitempty"`
	Endpoint       string `json:"endpoint"`
	Status         string `json:"status"`
	Error          string `json:"error,omitempty"`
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
	initNetworkConfig()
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

	if err := ensureJobBridge(ctx, p); err != nil {
		_ = s.destroyProject(context.Background(), projectID)
		writeJSON(w, http.StatusAccepted, projectResp{
			ProjectID: projectID,
			Namespace: projectID + ".naoki.local",
			Status:    "failed",
			Error:     err.Error(),
		})
		return
	}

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
	if status == "running" {
		if err := refreshJobDNS(ctx, p); err != nil {
			status = "failed"
			for i := range responses {
				if responses[i].Status == "running" {
					responses[i].Status = "failed"
					responses[i].Error = err.Error()
				}
			}
		} else {
			configureGuestResolvers(ctx, p)
		}
	}
	if status == "failed" {
		for _, resp := range responses {
			if msg := strings.TrimSpace(resp.Error); msg != "" {
				p.status = status
				p.statusEnvs = responses
				writeJSON(w, http.StatusAccepted, projectResp{
					ProjectID:    projectID,
					Namespace:    projectID + ".naoki.local",
					Status:       status,
					Error:        msg,
					Environments: responses,
				})
				_ = s.destroyProject(context.Background(), projectID)
				return
			}
		}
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
		envs = append(envs, vmEnvResp(name, v))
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

	tap := tapName(p.jobID, name)
	guestIP := p.allocGuestIP()
	if err := attachTapToBridge(ctx, tap, p.bridge); err != nil {
		return envResp{}, fmt.Errorf("network: %w", err)
	}

	vmDir := filepath.Join(dataDir, "vms", sanitizeID(p.jobID), sanitizeID(name))
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		_ = teardownTap(tap)
		return envResp{}, err
	}
	fcSock := filepath.Join(vmDir, "firecracker.sock")
	cfgPath := filepath.Join(vmDir, "config.json")
	bootArgs := fmt.Sprintf(
		"console=ttyS0 reboot=k panic=1 pci=off init=/sbin/init ip=%s::%s:255.255.255.0",
		guestIP,
		p.gateway,
	)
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
				"guest_mac":     guestMAC(p.jobID, name),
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

	containerPorts := containerPortsFromReq(env)
	publishedPorts := make([]int, 0, len(containerPorts))
	forwards := make([]*exec.Cmd, 0, len(containerPorts))
	for _, containerPort := range containerPorts {
		hostPort, err := allocateHostPort()
		if err != nil {
			for i, hp := range publishedPorts {
				stopPortForward(hp, forwards[i])
			}
			_ = stopFirecracker(pid)
			_ = teardownTap(tap)
			return envResp{}, fmt.Errorf("publish port: %w", err)
		}
		fwd, err := startPortForward(hostPort, guestIP, containerPort)
		if err != nil {
			releaseHostPort(hostPort)
			for i, hp := range publishedPorts {
				stopPortForward(hp, forwards[i])
			}
			_ = stopFirecracker(pid)
			_ = teardownTap(tap)
			return envResp{}, fmt.Errorf("publish port %d: %w", containerPort, err)
		}
		publishedPorts = append(publishedPorts, hostPort)
		forwards = append(forwards, fwd)
	}
	vm := &vm{
		name:           name,
		tap:            tap,
		guestIP:        guestIP,
		fcPID:          pid,
		rootfs:         rootfs,
		image:          image,
		containerPorts: containerPorts,
		publishedPorts: publishedPorts,
		forwards:       forwards,
	}
	p.vms[name] = vm
	return vmEnvResp(name, vm), nil
}

func containerPortsFromReq(env envReq) []int {
	ports := make([]int, 0, len(env.Ports))
	for _, p := range env.Ports {
		if p.Port > 0 {
			ports = append(ports, p.Port)
		}
	}
	if len(ports) == 0 {
		ports = []int{8022}
	}
	return ports
}

func vmEnvResp(name string, v *vm) envResp {
	resp := envResp{
		Name:           name,
		Host:           v.guestIP,
		Ports:          append([]int(nil), v.containerPorts...),
		ContainerPorts: append([]int(nil), v.containerPorts...),
		PublishedHost:  publishHost,
		PublishedPorts: append([]int(nil), v.publishedPorts...),
		Status:         "running",
	}
	if len(v.publishedPorts) > 0 {
		resp.Endpoint = fmt.Sprintf("%s:%d", publishHost, v.publishedPorts[0])
	} else if len(v.containerPorts) > 0 {
		resp.Endpoint = fmt.Sprintf("%s:%d", v.guestIP, v.containerPorts[0])
	}
	return resp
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
	stopJobDNS(p)
	for _, v := range p.vms {
		_ = stopFirecracker(v.fcPID)
		teardownVMNetwork(v)
	}
	teardownJobBridge(p.bridge)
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

func tapName(jobID, envName string) string {
	sum := sha256.Sum256([]byte(jobID + ":" + envName))
	name := fmt.Sprintf("nt%x", sum[:4])
	if len(name) > 15 {
		name = name[:15]
	}
	return name
}

func guestMAC(jobID, envName string) string {
	sum := sha256.Sum256([]byte(jobID + ":" + envName))
	return fmt.Sprintf("AA:FC:%02X:%02X:%02X:%02X", sum[0], sum[1], sum[2], sum[3])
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
