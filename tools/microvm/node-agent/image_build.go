package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	imageBuildEnvName   = "build"
	defaultBuildMemMiB   = 8192 // supabase local stack is heavy
	defaultBuildVCPU     = 2
	defaultBuildRootfsMB = 32768 // 4GiB templates fill up pulling supabase images
	localImageBuildRepo  = "naoki-microvm-build"
)

// ensureDockerDaemonScript starts dockerd inside the build microVM. IMAGE.BUILD boots
// from the pristine BASE template (no docker yet); apt install docker.io does not
// enable docker.service when the unit appears after pod-runtime template stamping.
const ensureDockerDaemonScript = `set -e
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
if ! command -v docker >/dev/null 2>&1 && ! command -v dockerd >/dev/null 2>&1; then
  exit 0
fi
if [ -x /usr/local/lib/naoki/pod-prep.sh ]; then
  /usr/local/lib/naoki/pod-prep.sh
fi
if command -v systemctl >/dev/null 2>&1; then
  for unit in /lib/systemd/system/docker.service /usr/lib/systemd/system/docker.service /etc/systemd/system/docker.service; do
    if [ -f "$unit" ]; then
      systemctl enable docker.service 2>/dev/null || true
      systemctl start docker.service 2>/dev/null || true
      break
    fi
  done
fi
i=0
while [ "$i" -lt 30 ]; do
  if docker info >/dev/null 2>&1; then
    exit 0
  fi
  i=$((i + 1))
  sleep 1
done
echo "naoki: docker daemon not ready after install" >&2
exit 1
`

// ensureGitScript matches localregistry/codebuild: inject git for worker tools.
const ensureGitScript = `set -e; if command -v git >/dev/null 2>&1; then exit 0; fi; ` +
	`if command -v apk >/dev/null 2>&1; then apk add --no-cache git; ` +
	`elif command -v apt-get >/dev/null 2>&1; then export DEBIAN_FRONTEND=noninteractive; apt-get update -qq && apt-get install -y -qq --no-install-recommends git && rm -rf /var/lib/apt/lists/*; ` +
	`elif command -v dnf >/dev/null 2>&1; then dnf install -y -q git; ` +
	`elif command -v yum >/dev/null 2>&1; then yum install -y -q git; ` +
	`elif command -v zypper >/dev/null 2>&1; then zypper -n install git; ` +
	`elif command -v pacman >/dev/null 2>&1; then pacman -Sy --noconfirm git; ` +
	`else echo "naoki: no supported package manager" >&2; exit 1; fi`

type pendingImageBuild struct {
	fp       string
	localRef string
	digest   string
	workdir  string
}

type imageBuildRequest struct {
	Base      string            `json:"base"`
	Workdir   string            `json:"workdir,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Steps     []string          `json:"steps"`
	MemoryMiB int               `json:"memoryMiB,omitempty"`
	CPU       int               `json:"cpu,omitempty"`
}

type imageBuildResponse struct {
	Digest   string `json:"digest"`
	LocalRef string `json:"localRef,omitempty"`
}

type imageVerifyRequest struct {
	Steps   []string `json:"steps"`
	Workdir string   `json:"workdir,omitempty"`
}

type imagePublishRequest struct {
	RegistryHost   string `json:"registryHost"`
	AdvertisedHost string `json:"advertisedHost,omitempty"`
	Repository     string `json:"repository"`
	Tag            string `json:"tag"`
}

type imagePublishResponse struct {
	ImageRef string `json:"imageRef"`
	Digest   string `json:"digest,omitempty"`
}

func (s *server) handleImageBuild(w http.ResponseWriter, r *http.Request) {
	fp := strings.TrimSpace(r.PathValue("fingerprint"))
	if fp == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "fingerprint required"})
		return
	}
	var req imageBuildRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(req.Base) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "base required"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()

	resp, err := s.materializeImageBuild(ctx, fp, req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleImageVerify(w http.ResponseWriter, r *http.Request) {
	fp := strings.TrimSpace(r.PathValue("fingerprint"))
	var req imageVerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	pend := s.imageBuilds[fp]
	s.mu.Unlock()
	if pend == nil || pend.localRef == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no pending build for fingerprint"})
		return
	}
	workdir := strings.TrimSpace(req.Workdir)
	if workdir == "" {
		workdir = pend.workdir
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	for i, step := range req.Steps {
		step = strings.TrimSpace(step)
		if step == "" {
			continue
		}
		args := []string{"run", "--rm"}
		if workdir != "" {
			args = append(args, "-w", workdir)
		}
		args = append(args, pend.localRef, "/bin/sh", "-c", step)
		if err := dockerRun(ctx, args...); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{
				"error": fmt.Sprintf("verify step %d: %v", i, err),
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) handleImagePublish(w http.ResponseWriter, r *http.Request) {
	fp := strings.TrimSpace(r.PathValue("fingerprint"))
	var req imagePublishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	host := strings.TrimSpace(req.RegistryHost)
	repo := strings.Trim(strings.TrimSpace(req.Repository), "/")
	tag := strings.TrimSpace(req.Tag)
	if host == "" || repo == "" || tag == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "registryHost, repository, and tag required"})
		return
	}
	s.mu.Lock()
	pend := s.imageBuilds[fp]
	s.mu.Unlock()
	if pend == nil || pend.localRef == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no pending build for fingerprint"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
	defer cancel()

	dest := fmt.Sprintf("%s/%s:%s", host, repo, tag)
	if err := dockerRun(ctx, "tag", pend.localRef, dest); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": fmt.Sprintf("docker tag: %v", err)})
		return
	}
	if err := dockerRun(ctx, "push", dest); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": fmt.Sprintf("docker push: %v", err)})
		return
	}
	dgst, err := dockerRepoDigest(ctx, dest)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	adv := strings.TrimSpace(req.AdvertisedHost)
	if adv == "" {
		adv = host
	}
	imageRef := fmt.Sprintf("%s/%s@%s", adv, repo, dgst)
	s.purgeImageBuild(fp)
	writeJSON(w, http.StatusOK, imagePublishResponse{ImageRef: imageRef, Digest: dgst})
}

func (s *server) materializeImageBuild(ctx context.Context, fp string, req imageBuildRequest) (imageBuildResponse, error) {
	tag, err := fingerprintTag(fp)
	if err != nil {
		return imageBuildResponse{}, err
	}
	projectID := "ib-" + tag[:16]
	_ = s.destroyProject(context.Background(), projectID)

	memMiB := req.MemoryMiB
	if memMiB <= 0 {
		memMiB = defaultBuildMemMiB
	}
	vcpu := req.CPU
	if vcpu <= 0 {
		vcpu = defaultBuildVCPU
	}
	rootfsMB := defaultBuildRootfsMB
	if v := strings.TrimSpace(os.Getenv("NAOKI_IMAGE_BUILD_ROOTFS_MB")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			rootfsMB = n
		}
	}
	workdir := strings.TrimSpace(req.Workdir)
	if workdir == "" {
		workdir = "/"
	}

	s.mu.Lock()
	if _, exists := s.projects[projectID]; exists {
		s.mu.Unlock()
		_ = s.destroyProject(context.Background(), projectID)
		s.mu.Lock()
	}
	p := &project{jobID: projectID, vms: make(map[string]*vm)}
	s.projects[projectID] = p
	s.mu.Unlock()

	fail := func(err error) (imageBuildResponse, error) {
		_ = s.destroyProject(context.Background(), projectID)
		return imageBuildResponse{}, err
	}

	if err := ensureJobBridge(ctx, p); err != nil {
		return fail(fmt.Errorf("bridge: %w", err))
	}

	env := envReq{
		Name:         imageBuildEnvName,
		Image:        strings.TrimSpace(req.Base),
		CPU:          vcpu,
		Memory:       memMiB * 1024 * 1024,
		Env:          req.Env,
		Ports:        []portReq{{Port: 8022}},
		RootfsSizeMB: rootfsMB,
	}
	if _, err := s.bootEnv(ctx, p, env); err != nil {
		return fail(fmt.Errorf("boot base: %w", err))
	}
	if err := refreshJobDNS(ctx, p); err != nil {
		return fail(fmt.Errorf("dns: %w", err))
	}
	configureGuestResolvers(ctx, p)

	s.mu.Lock()
	v := p.vms[imageBuildEnvName]
	s.mu.Unlock()
	if v == nil {
		return fail(errors.New("build vm missing after boot"))
	}

	// Dockerfile WORKDIR creates the path; mirror that before chdir for BUILD steps.
	// IMAGE.BUILD has no repo checkout — /workspace/repo (etc.) must still exist.
	if workdir != "/" {
		mkdirCtx, mkdirCancel := context.WithTimeout(ctx, 2*time.Minute)
		result, err := guestExec(mkdirCtx, v.guestIP, execReq{
			Command:        []string{"/bin/sh", "-c", "mkdir -p -- " + shellQuote(workdir)},
			TimeoutSeconds: 60,
		})
		mkdirCancel()
		if err != nil {
			return fail(fmt.Errorf("workdir mkdir: %w", err))
		}
		if result.ExitCode != 0 {
			msg := strings.TrimSpace(result.Stderr)
			if msg == "" {
				msg = strings.TrimSpace(result.Stdout)
			}
			return fail(fmt.Errorf("workdir mkdir exit %d: %s", result.ExitCode, msg))
		}
	}

	steps := append([]string{}, req.Steps...)
	steps = append(steps, ensureGitScript)
	for i, step := range steps {
		step = strings.TrimSpace(step)
		if step == "" {
			continue
		}
		if err := ensureBuildGuestDocker(ctx, v, workdir); err != nil {
			return fail(fmt.Errorf("build step %d: %w", i, err))
		}
		timeout := 10 * time.Minute
		stepCtx, cancel := context.WithTimeout(ctx, timeout)
		result, err := guestExec(stepCtx, v.guestIP, attachBootEnv(execReq{
			Command:        []string{"/bin/sh", "-c", step},
			Workdir:        workdir,
			TimeoutSeconds: int(timeout.Seconds()),
		}, v.env))
		cancel()
		if err != nil {
			return fail(fmt.Errorf("build step %d: %w", i, err))
		}
		if result.ExitCode != 0 {
			msg := strings.TrimSpace(strings.TrimSpace(result.Stderr) + "\n" + strings.TrimSpace(result.Stdout))
			if msg == "" {
				msg = result.Error
			}
			// Cap noise but keep the tail (docker/supabase put the real error last).
			if len(msg) > 8000 {
				msg = "…\n" + msg[len(msg)-8000:]
			}
			return fail(fmt.Errorf("build step %d exit %d: %s", i, result.ExitCode, msg))
		}
	}

	// Persist filesystem before we kill Firecracker and mount the disk.
	syncCtx, syncCancel := context.WithTimeout(ctx, 2*time.Minute)
	_, _ = guestExec(syncCtx, v.guestIP, execReq{
		Command:        []string{"/bin/sh", "-c", "sync; sync"},
		TimeoutSeconds: 60,
	})
	syncCancel()

	rootfs := v.rootfs
	_ = stopFirecracker(v.fcPID)
	v.fcPID = 0
	// Give the kernel time to release the loop/disk after Firecracker exits.
	time.Sleep(2 * time.Second)

	localRef := localImageBuildRepo + ":" + tag
	if err := runScript(ctx, filepath.Join(s.scripts, "export-rootfs-to-oci.sh"), rootfs, localRef); err != nil {
		return fail(fmt.Errorf("export rootfs: %w", err))
	}

	digest, err := dockerImageID(ctx, localRef)
	if err != nil {
		return fail(err)
	}

	_ = s.destroyProject(context.Background(), projectID)

	s.mu.Lock()
	if prev := s.imageBuilds[fp]; prev != nil && prev.localRef != "" && prev.localRef != localRef {
		_ = dockerRun(context.Background(), "rmi", "-f", prev.localRef)
	}
	s.imageBuilds[fp] = &pendingImageBuild{
		fp:       fp,
		localRef: localRef,
		digest:   digest,
		workdir:  workdir,
	}
	s.mu.Unlock()

	return imageBuildResponse{Digest: digest, LocalRef: localRef}, nil
}

func ensureBuildGuestDocker(ctx context.Context, v *vm, workdir string) error {
	if v == nil || strings.TrimSpace(v.guestIP) == "" {
		return errors.New("build vm guest ip missing")
	}
	execCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	result, err := guestExec(execCtx, v.guestIP, attachBootEnv(execReq{
		Command:        []string{"/bin/sh", "-c", ensureDockerDaemonScript},
		Workdir:        workdir,
		TimeoutSeconds: 120,
	}, v.env))
	if err != nil {
		return fmt.Errorf("ensure docker: %w", err)
	}
	if result.ExitCode != 0 {
		msg := strings.TrimSpace(strings.TrimSpace(result.Stderr) + "\n" + strings.TrimSpace(result.Stdout))
		if msg == "" {
			msg = result.Error
		}
		return fmt.Errorf("ensure docker exit %d: %s", result.ExitCode, msg)
	}
	return nil
}

func (s *server) purgeImageBuild(fp string) {
	s.mu.Lock()
	pend := s.imageBuilds[fp]
	delete(s.imageBuilds, fp)
	s.mu.Unlock()
	if pend != nil && pend.localRef != "" {
		_ = dockerRun(context.Background(), "rmi", "-f", pend.localRef)
	}
}

func fingerprintTag(fp string) (string, error) {
	fp = strings.TrimSpace(fp)
	fp = strings.TrimPrefix(strings.ToLower(fp), "sha256:")
	if len(fp) != 64 {
		return "", fmt.Errorf("fingerprint hex must be 64 chars, got %d", len(fp))
	}
	for _, r := range fp {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
		default:
			return "", errors.New("fingerprint must be lowercase hex")
		}
	}
	return fp, nil
}

func dockerRun(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "docker", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if !dockerInfoOK() {
			cmd = exec.CommandContext(ctx, "sudo", append([]string{"docker"}, args...)...)
			out, err = cmd.CombinedOutput()
		}
	}
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func dockerInfoOK() bool {
	return exec.Command("docker", "info").Run() == nil
}

func dockerImageID(ctx context.Context, ref string) (string, error) {
	out, err := dockerOutput(ctx, "image", "inspect", ref, "--format", `{{.Id}}`)
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(out)
	id = strings.TrimPrefix(id, "sha256:")
	if id == "" {
		return "", errors.New("docker inspect returned empty Id")
	}
	return "sha256:" + id, nil
}

func dockerRepoDigest(ctx context.Context, ref string) (string, error) {
	out, err := dockerOutput(ctx, "image", "inspect", ref, "--format", `{{range .RepoDigests}}{{println .}}{{end}}`)
	if err != nil {
		return "", fmt.Errorf("inspect after push: %w", err)
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.LastIndex(line, "@"); i >= 0 {
			d := line[i+1:]
			if strings.HasPrefix(d, "sha256:") && len(d) == len("sha256:")+64 {
				return d, nil
			}
		}
	}
	// Fallback: config id is not a registry manifest digest, but better than failing the spike.
	return dockerImageID(ctx, ref)
}

func dockerOutput(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	out, err := cmd.CombinedOutput()
	if err != nil && !dockerInfoOK() {
		cmd = exec.CommandContext(ctx, "sudo", append([]string{"docker"}, args...)...)
		out, err = cmd.CombinedOutput()
	}
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// shellQuote wraps s for /bin/sh single-quoted use.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}