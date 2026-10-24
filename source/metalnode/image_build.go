package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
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
	diskBackend string
	hadEnv      bool
	builtAt     time.Time
	active      int
	retired     bool
	diskBytes   uint64
	restored    bool
	fp          string
	ext4Path    string
	layoutDir   string
	digest      string
	cmd         []string
	workdir     string
	env         map[string]string
	// VERIFY runs with the BUILD's resources, as Docker ran it in the same
	// container shape. Zero (restored records) falls back to the defaults.
	memMiB int
	vcpu   int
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
		n := len(req.Steps) + 2 // ensureGit + buffer (always >= 2)
		need := time.Duration(req.StepTimeoutMinutes*n)*time.Minute + 15*time.Minute
		if need > buildTimeout {
			buildTimeout = need
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), buildTimeout)
	defer cancel()

	resp, err := s.materializeImageBuild(ctx, fp, req)
	if err != nil {
		var admission *admissionError
		if errors.As(err, &admission) {
			writeErr(w, http.StatusServiceUnavailable, ecosystem.CodeExhausted, admission.Error())
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleImageVerify(w http.ResponseWriter, r *http.Request) {
	fp := strings.TrimSpace(r.PathValue("fingerprint"))
	phaseCtx := r.Context()
	if tag, err := fingerprintTag(fp); err == nil {
		phaseCtx = withPhases(phaseCtx, "verify", tag[:16])
	}
	defer startPhase(phaseCtx, "total")()
	var req imageVerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	pend := s.acquirePendingBuild(fp)
	if pend == nil || pend.ext4Path == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no pending build for fingerprint"})
		return
	}
	defer s.releasePendingBuild(pend, false)
	if pend.restored && pend.hadEnv {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "restored build lost boot environment; rebuild required"})
		return
	}
	workdir := strings.TrimSpace(req.Workdir)
	if workdir == "" {
		workdir = pend.workdir
	}
	ctx, cancel := context.WithTimeout(phaseCtx, 15*time.Minute)
	defer cancel()
	if err := runImageVerifySteps(ctx, req.Steps, verifyParallelFromEnv(), func(ctx context.Context, step string, index int) error {
		return s.verifyImageBuildStep(ctx, pend, workdir, step, index)
	}); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) handleImagePublish(w http.ResponseWriter, r *http.Request) {
	fp := strings.TrimSpace(r.PathValue("fingerprint"))
	phaseCtx := r.Context()
	if tag, err := fingerprintTag(fp); err == nil {
		phaseCtx = withPhases(phaseCtx, "publish", tag[:16])
	}
	defer startPhase(phaseCtx, "total")()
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
	pend := s.acquirePendingBuild(fp)
	if pend == nil || pend.layoutDir == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no pending build for fingerprint"})
		return
	}

	published := false
	defer func() { s.releasePendingBuild(pend, published) }()

	ctx, cancel := context.WithTimeout(phaseCtx, 20*time.Minute)
	defer cancel()

	dest := fmt.Sprintf("%s/%s:%s", host, repo, tag)
	pushDone := startPhase(ctx, "push")
	digest, err := pushOCIImage(ctx, pend.layoutDir, dest)
	pushDone()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": fmt.Sprintf("push image: %v", err)})
		return
	}
	dgst := digest.String()
	adv := strings.TrimSpace(req.AdvertisedHost)
	if adv == "" {
		adv = host
	}
	imageRef := fmt.Sprintf("%s/%s@%s", adv, repo, dgst)
	published = true
	writeJSON(w, http.StatusOK, imagePublishResponse{ImageRef: imageRef, Digest: dgst})
}

func (s *server) materializeImageBuild(ctx context.Context, fp string, req imageBuildRequest) (imageBuildResponse, error) {
	tag, err := fingerprintTag(fp)
	if err != nil {
		return imageBuildResponse{}, err
	}
	ctx = withGuestResolveCache(withPhases(ctx, "build", tag[:16]))
	defer startPhase(ctx, "total")()
	admissionDone := startPhase(ctx, "admission-reserve")
	defer admissionDone()
	if err := s.startImageBuild(tag); err != nil {
		return imageBuildResponse{}, err
	}
	defer s.finishImageBuild(tag)
	projectID := "ib-" + tag[:16]
	staleDone := startPhase(ctx, "destroy-stale")
	_ = s.destroyProject(context.Background(), projectID)
	staleDone()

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
	p.buildLimited = true

	fail := func(err error) (imageBuildResponse, error) {
		done := startPhase(ctx, "destroy")
		_ = s.destroyProjectLocked(projectID, p)
		done()
		return imageBuildResponse{}, err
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
	if err := s.reserveResources(p, []ecosystem.WireUnitSpec{env}, ctx); err != nil {
		return fail(err)
	}
	admissionDone()
	defer s.releaseResources(p)
	if err := ensureJobBridge(ctx, p); err != nil {
		return fail(fmt.Errorf("bridge: %w", err))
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
		result, err := podExec(mkdirCtx, v, ecosystem.WirePodExecRequest{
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
		phaseName := fmt.Sprintf("step-%d-exec", i)
		if i == len(req.Steps) {
			phaseName = "git-ensure"
		}
		stepDone := startPhase(ctx, phaseName)
		stepCtx, cancel := context.WithTimeout(ctx, timeout)
		result, err := podExec(stepCtx, v, attachBootEnv(ecosystem.WireExecRequest{
			Argv:           []string{"/bin/sh", "-c", step},
			WorkDir:        workdir,
			TimeoutSeconds: int(timeout.Seconds()),
		}, v.env))
		cancel()
		stepDone()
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

	rootfs := v.rootfs
	if v.diskBackend == guestDisksBackend {
		// The disk checks and the export cap below measure the root's host
		// allocation. Writes from the last steps (git-ensure installs git on
		// minimal bases) are still in the guest page cache until synced, so an
		// unsynced root looks smaller and its export overruns the cap. A guest
		// that refuses to sync only shrinks its own cap.
		syncDone := startPhase(ctx, "guest-sync")
		syncCtx, syncCancel := context.WithTimeout(ctx, 2*time.Minute)
		_, _ = podExec(syncCtx, v, ecosystem.WirePodExecRequest{
			Argv:           []string{"/bin/sh", "-c", "sync"},
			TimeoutSeconds: 60,
		})
		syncCancel()
		syncDone()
	}
	if v.diskBackend != guestDisksBackend {
		// Persist filesystem before we kill Firecracker and mount the disk.
		quiesceDone := startPhase(ctx, "export-quiesce")
		syncCtx, syncCancel := context.WithTimeout(ctx, 2*time.Minute)
		_, _ = podExec(syncCtx, v, ecosystem.WirePodExecRequest{
			Argv:           []string{"/bin/sh", "-c", "sync; sync"},
			TimeoutSeconds: 60,
		})
		syncCancel()
		quiesceDone()

		stopDone := startPhase(ctx, "vm-stop")
		defer stopDone()
		if diskHelperEnabled() {
			if err := stopDiskHelper(v.fcPID); err != nil {
				return fail(fmt.Errorf("stop build VM: %w", err))
			}
		} else {
			_ = stopFirecracker(v.fcPID)
		}
		v.fcPID = 0
		// Give the kernel time to release the loop/disk after Firecracker exits.
		time.Sleep(2 * time.Second)
		stopDone()
	}
	disks, err := buildVMDisks(v)
	if err != nil {
		return fail(err)
	}
	if err := checkBuildDisksForBackend(v.diskBackend, disks...); err != nil {
		return fail(err)
	}

	cmd := append([]string(nil), req.Cmd...)
	if len(cmd) == 0 {
		cmd = []string{"/bin/bash"}
	}
	cmdJSON, err := json.Marshal(cmd)
	if err != nil {
		return fail(fmt.Errorf("encode IMAGE.CMD: %w", err))
	}

	if err := s.reserveBuildOutput(p, rootfs); err != nil {
		return fail(err)
	}

	buildsDir := filepath.Join(dataDir, "image-builds")
	if err := os.MkdirAll(buildsDir, 0o755); err != nil {
		return fail(fmt.Errorf("create image builds dir: %w", err))
	}
	stagingDir, err := os.MkdirTemp(buildsDir, "."+sanitizeID(tag)+"-")
	if err != nil {
		return fail(fmt.Errorf("create image build staging dir: %w", err))
	}
	keepStaging := false
	defer func() {
		if !keepStaging {
			_ = os.RemoveAll(stagingDir)
		}
	}()
	ext4Path := filepath.Join(stagingDir, "template.ext4")
	layoutDir := filepath.Join(stagingDir, "layout")
	var digest string
	if v.diskBackend == guestDisksBackend {
		digest, err = s.exportGuestImage(ctx, p, v, rootfs, layoutDir, cmd)
		if err != nil {
			return fail(fmt.Errorf("guest export: %w", err))
		}
		stopDone := startPhase(ctx, "vm-stop")
		err = stopFirecracker(v.fcPID)
		stopDone()
		if err != nil {
			return fail(err)
		}
		v.fcPID = 0
		if err := s.validateGuestExport(p, rootfs, layoutDir); err != nil {
			return fail(err)
		}
		// The only retained disk is a sparse verify-only photo of the clean RO root.
		photoDone := startPhase(ctx, "build-root-photo")
		err = keepStoppedGuestRoot(rootfs, ext4Path)
		photoDone()
		if err != nil {
			return fail(err)
		}
		config := exportedGuestConfig(v.ociSpec, cmd)
		if err := writeJSONFile(ext4Path+".oci.json", guestStartSpec(config)); err != nil {
			return fail(err)
		}
	} else {
		photoDone := startPhase(ctx, "build-root-photo")
		err = cloneRootfsForVM(rootfs, ext4Path)
		photoDone()
		if err != nil {
			return fail(fmt.Errorf("keep built rootfs: %w", err))
		}
		exportDone := startPhase(ctx, "export")
		digest, err = exportRootfsToOCI(ctx, filepath.Join(s.scripts, "export-rootfs-to-oci.sh"), ext4Path, layoutDir, string(cmdJSON))
		exportDone()
		if err != nil {
			return fail(fmt.Errorf("export rootfs: %w", err))
		}
	}
	builtAt := time.Now().UTC()
	if err := saveImageBuildMetadataRecord(stagingDir, imageBuildMetadata{Version: 1, Fingerprint: fp, Workdir: workdir, BuiltAt: builtAt, DiskBackend: v.diskBackend, HadEnv: len(req.Env) > 0}); err != nil {
		return fail(err)
	}
	destroyDone := startPhase(ctx, "destroy")
	_ = s.destroyProjectLocked(projectID, p)
	destroyDone()
	s.mu.Lock()
	defer s.mu.Unlock()
	finalDir := filepath.Join(buildsDir, sanitizeID(tag))
	if err := os.RemoveAll(finalDir); err != nil {
		return imageBuildResponse{}, fmt.Errorf("replace image build: %w", err)
	}
	if old := s.pendingBuildLocked(fp); old != nil {
		for key, entry := range s.imageBuilds {
			if entry == old {
				delete(s.imageBuilds, key)
			}
		}
	}
	if err := os.Rename(stagingDir, finalDir); err != nil {
		return imageBuildResponse{}, fmt.Errorf("install image build: %w", err)
	}
	keepStaging = true
	ext4Path = filepath.Join(finalDir, "template.ext4")
	layoutDir = filepath.Join(finalDir, "layout")

	if s.imageBuilds == nil {
		s.imageBuilds = make(map[string]*pendingImageBuild)
	}
	delete(s.reservations, p) // transfer the retained disks to the pending record atomically
	s.imageBuilds[tag] = &pendingImageBuild{
		diskBackend: v.diskBackend, hadEnv: len(req.Env) > 0,
		builtAt:   builtAt,
		diskBytes: directoryAllocatedBytes(finalDir),
		fp:        fp,
		ext4Path:  ext4Path,
		layoutDir: layoutDir,
		digest:    digest,
		cmd:       cmd,
		workdir:   workdir,
		env:       req.Env,
		memMiB:    memMiB,
		vcpu:      vcpu,
	}

	return imageBuildResponse{Digest: digest}, nil
}

func (s *server) purgeImageBuild(fp string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if pend := s.pendingBuildLocked(fp); pend != nil {
		s.removeImageBuildLocked(pend)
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

// Tests run unprivileged and cannot create root-owned photos.
var verifyPhotoShareable = readOnlyJailResource

// Photos kept before overlay verify are root 0600: clone those as before.
func verifyUsesOverlay(backend, photo string) bool {
	if backend != guestDisksBackend {
		return false
	}
	info, err := os.Lstat(photo)
	return err == nil && info.Mode().IsRegular() && verifyPhotoShareable(info)
}

func (s *server) verifyImageBuildStep(ctx context.Context, pend *pendingImageBuild, workdir, step string, index int) error {
	if pend.restored {
		if pend.hadEnv {
			return fmt.Errorf("restored build lost boot environment; rebuild required")
		}
		step = restoredBuildStep(step)
	}
	tag, err := fingerprintTag(pend.fp)
	if err != nil {
		return err
	}
	ctx = context.WithValue(ctx, phaseKey{}, phaseScope{op: "verify", id: tag[:16], prefix: fmt.Sprintf("step-%d-", index)})
	defer startPhase(ctx, "total")()
	admissionDone := startPhase(ctx, "admission-reserve")
	defer admissionDone()
	projectID := fmt.Sprintf("iv-%s-%d-%d", tag[:12], time.Now().UnixNano(), index)
	p, _, err := s.lockProjectForCreate(projectID)
	if err != nil {
		return err
	}
	defer p.opMu.Unlock()
	defer func() {
		done := startPhase(ctx, "destroy")
		_ = s.destroyProjectLocked(projectID, p)
		done()
	}()

	env := ecosystem.WireUnitSpec{
		Name:           imageBuildEnvName,
		RootfsTemplate: pend.ext4Path,
		CPU:            cmp.Or(pend.vcpu, defaultBuildVCPU),
		Memory:         cmp.Or(pend.memMiB, defaultBuildMemMiB) * 1024 * 1024,
		Ports:          []ecosystem.WirePort{{Port: 8022}},
		// Reapply the BUILD environment to the verification VM.
		Env: pend.env,
	}
	backend := pend.diskBackend
	if backend == "" {
		backend = legacyDisksBackend
	}
	overlay := verifyUsesOverlay(backend, pend.ext4Path)
	if err := s.reserveResourcesWithOverlay(p, []ecosystem.WireUnitSpec{env}, ctx, overlay); err != nil {
		return err
	}
	admissionDone()
	defer s.releaseResources(p)
	if err := ensureJobBridge(ctx, p); err != nil {
		return fmt.Errorf("bridge: %w", err)
	}
	if _, err := s.bootEnvWithOverlay(ctx, p, env, pend.restored, backend, overlay); err != nil {
		return fmt.Errorf("boot image: %w", err)
	}
	if err := refreshJobDNS(ctx, p); err != nil {
		return fmt.Errorf("dns: %w", err)
	}
	configureJobHosts(ctx, p)

	p.mu.RLock()
	v := p.vms[imageBuildEnvName]
	p.mu.RUnlock()
	if v == nil {
		return errors.New("verify vm missing after boot")
	}
	// IMAGE.WORKDIR (e.g. /workspace/repo) is created at BUILD time on the job
	// bridge mount, not on the rootfs, so the verify VM — a clone of the rootfs —
	// does not have it. Without this, chdir into it fails and surfaces as the
	// misleading "fork/exec /bin/sh: no such file or directory". Docker's `-w`
	// creates the workdir; mirror that, like the BUILD path already does.
	if workdir != "" && workdir != "/" {
		mkdirCtx, mkdirCancel := context.WithTimeout(ctx, 2*time.Minute)
		mk, err := podExec(mkdirCtx, v, ecosystem.WirePodExecRequest{
			Argv:           []string{"/bin/sh", "-c", "mkdir -p -- " + shellQuote(workdir)},
			TimeoutSeconds: 60,
		})
		mkdirCancel()
		if err != nil {
			return fmt.Errorf("workdir mkdir: %w", err)
		}
		if mk.ExitCode != 0 {
			msg := strings.TrimSpace(mk.Stderr)
			if msg == "" {
				msg = strings.TrimSpace(mk.Stdout)
			}
			return fmt.Errorf("workdir mkdir exit %d: %s", mk.ExitCode, msg)
		}
	}
	execDone := startPhase(ctx, "exec")
	result, err := podExec(ctx, v, attachBootEnv(ecosystem.WireExecRequest{
		Argv:           []string{"/bin/sh", "-c", step},
		WorkDir:        workdir,
		TimeoutSeconds: int((15 * time.Minute).Seconds()),
	}, v.env))
	execDone()
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		msg := strings.TrimSpace(strings.TrimSpace(result.Stderr) + "\n" + strings.TrimSpace(result.Stdout))
		if msg == "" {
			msg = result.Error
		}
		return fmt.Errorf("exit %d: %s", result.ExitCode, msg)
	}
	return nil
}

func exportRootfsToOCI(ctx context.Context, script, rootfs, layoutDir, cmdJSON string) (string, error) {
	if diskHelperEnabled() {
		return diskExportRootfs(ctx, rootfs, layoutDir, cmdJSON)
	}
	nknodeBin, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find nknode binary: %w", err)
	}
	cmd := diskToolCommand(ctx, "bash", script, rootfs, layoutDir, cmdJSON)
	cmd.Env = append(os.Environ(), "NAOKI_NKNODE_BIN="+nknodeBin)
	stdout, stderr := tailBuffer{limit: 8 << 10}, tailBuffer{limit: 8 << 10}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		output := append(stderr.data, stdout.data...)
		return "", fmt.Errorf("%s: %w: %s", script, err, trimRunOutput(output, 8<<10))
	}
	digest := strings.TrimSpace(string(stdout.data))
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 || strings.ContainsAny(digest, " \t\r\n") {
		return "", fmt.Errorf("%s: invalid config digest %q", script, digest)
	}
	return digest, nil
}

// shellQuote wraps s for /bin/sh single-quoted use.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
