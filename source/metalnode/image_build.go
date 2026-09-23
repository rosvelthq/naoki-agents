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

	"naokiagents/services/ecosystem"
)

const (
	imageBuildEnvName    = "build"
	defaultBuildMemMiB   = 8192 // supabase local stack is heavy
	defaultBuildVCPU     = 2
	defaultBuildRootfsMB = 32768 // 4GiB templates fill up pulling supabase images
	localImageBuildRepo  = "naoki-microvm-build"
)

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
	Base               string            `json:"base"`
	Workdir            string            `json:"workdir,omitempty"`
	Env                map[string]string `json:"env,omitempty"`
	Steps              []string          `json:"steps"`
	Cmd                []string          `json:"cmd,omitempty"` // IMAGE.CMD — stamped into exported OCI Config.Cmd
	MemoryMiB          int               `json:"memoryMiB,omitempty"`
	CPU                int               `json:"cpu,omitempty"`
	StepTimeoutMinutes int               `json:"stepTimeoutMinutes,omitempty"` // default 10; supabase start needs more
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

	buildTimeout := 30 * time.Minute
	if req.StepTimeoutMinutes > 0 {
		// Allow long steps (supabase start) without the handler cutting the request first.
		n := len(req.Steps) + 2 // ensureGit + buffer
		if n < 1 {
			n = 1
		}
		need := time.Duration(req.StepTimeoutMinutes*n)*time.Minute + 15*time.Minute
		if need > buildTimeout {
			buildTimeout = need
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), buildTimeout)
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

	p, _, err := s.lockProjectForCreate(projectID)
	if err != nil {
		return imageBuildResponse{}, err
	}
	defer p.opMu.Unlock()

	fail := func(err error) (imageBuildResponse, error) {
		_ = s.destroyProjectLocked(projectID, p)
		return imageBuildResponse{}, err
	}

	if err := ensureJobBridge(ctx, p); err != nil {
		return fail(fmt.Errorf("bridge: %w", err))
	}

	env := ecosystem.WireUnitSpec{
		Name:         imageBuildEnvName,
		Image:        strings.TrimSpace(req.Base),
		CPU:          vcpu,
		Memory:       memMiB * 1024 * 1024,
		Env:          req.Env,
		Ports:        []ecosystem.WirePort{{Port: 8022}},
		RootfsSizeMB: rootfsMB,
	}
	if _, err := s.bootEnv(ctx, p, env); err != nil {
		return fail(fmt.Errorf("boot base: %w", err))
	}
	if err := refreshJobDNS(ctx, p); err != nil {
		return fail(fmt.Errorf("dns: %w", err))
	}
	configureJobHosts(ctx, p)

	p.mu.RLock()
	v := p.vms[imageBuildEnvName]
	p.mu.RUnlock()
	if v == nil {
		return fail(errors.New("build vm missing after boot"))
	}

	// Dockerfile WORKDIR creates the path; mirror that before chdir for BUILD steps.
	// IMAGE.BUILD has no repo checkout — /workspace/repo (etc.) must still exist.
	if workdir != "/" {
		mkdirCtx, mkdirCancel := context.WithTimeout(ctx, 2*time.Minute)
		result, err := podExec(mkdirCtx, v.podIP, ecosystem.WirePodExecRequest{
			Argv:           []string{"/bin/sh", "-c", "mkdir -p -- " + shellQuote(workdir)},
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
		timeout := 10 * time.Minute
		if req.StepTimeoutMinutes > 0 {
			timeout = time.Duration(req.StepTimeoutMinutes) * time.Minute
		}
		stepCtx, cancel := context.WithTimeout(ctx, timeout)
		result, err := podExec(stepCtx, v.podIP, attachBootEnv(ecosystem.WireExecRequest{
			Argv:           []string{"/bin/sh", "-c", step},
			WorkDir:        workdir,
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
			// Cap noise but keep the tail: build failures can dump multi-MB logs.
			if len(msg) > 8000 {
				msg = "…\n" + msg[len(msg)-8000:]
			}
			return fail(fmt.Errorf("build step %d exit %d: %s", i, result.ExitCode, msg))
		}
	}

	// Persist filesystem before we kill Firecracker and mount the disk.
	syncCtx, syncCancel := context.WithTimeout(ctx, 2*time.Minute)
	_, _ = podExec(syncCtx, v.podIP, ecosystem.WirePodExecRequest{
		Argv:           []string{"/bin/sh", "-c", "sync; sync"},
		TimeoutSeconds: 60,
	})
	syncCancel()

	rootfs := v.rootfs
	_ = stopFirecracker(v.fcPID)
	v.fcPID = 0
	// Give the kernel time to release the loop/disk after Firecracker exits.
	time.Sleep(2 * time.Second)

	localRef := localImageBuildRepo + ":" + tag
	cmdJSON := `["/bin/bash"]`
	if len(req.Cmd) > 0 {
		encoded, err := json.Marshal(req.Cmd)
		if err != nil {
			return fail(fmt.Errorf("encode IMAGE.CMD: %w", err))
		}
		cmdJSON = string(encoded)
	}
	if err := runScript(ctx, filepath.Join(s.scripts, "export-rootfs-to-oci.sh"), rootfs, localRef, cmdJSON); err != nil {
		return fail(fmt.Errorf("export rootfs: %w", err))
	}

	digest, err := dockerImageID(ctx, localRef)
	if err != nil {
		return fail(err)
	}

	_ = s.destroyProjectLocked(projectID, p)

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
	// Prefer a RepoDigest that matches this named ref's registry/repo.
	// Never fall back to docker Image.Id — that is a local config digest and is
	// not pullable via registry@sha256:… (smoke can mask it via local inspect).
	wantPrefix := ""
	if i := strings.LastIndex(ref, ":"); i > 0 && !strings.Contains(ref[i:], "/") {
		// ref is host/repo:tag — RepoDigests look like host/repo@sha256:…
		wantPrefix = ref[:i] + "@"
	}
	var first string
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
			}
		}
		out, err := dockerOutput(ctx, "image", "inspect", ref, "--format", `{{range .RepoDigests}}{{println .}}{{end}}`)
		if err != nil {
			return "", fmt.Errorf("inspect after push: %w", err)
		}
		first = ""
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			i := strings.LastIndex(line, "@")
			if i < 0 {
				continue
			}
			d := line[i+1:]
			if !strings.HasPrefix(d, "sha256:") || len(d) != len("sha256:")+64 {
				continue
			}
			if wantPrefix != "" && strings.HasPrefix(line, wantPrefix) {
				return d, nil
			}
			if first == "" {
				first = d
			}
		}
		if first != "" && wantPrefix == "" {
			return first, nil
		}
		if first != "" && wantPrefix != "" {
			// Tagged push sometimes records RepoDigests under a different host
			// alias; accept any registry digest rather than inventing Image.Id.
			return first, nil
		}
	}
	return "", fmt.Errorf("inspect after push: empty RepoDigests for %s (refusing local Image.Id)", ref)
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
