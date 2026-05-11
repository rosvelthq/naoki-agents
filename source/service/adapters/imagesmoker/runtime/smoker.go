// Package runtime implements [output.ImageSmoker] on top of any
// [output.ContainerRuntime]. Every primitive the smoker needs —
// create, copy, exec, stop, remove — already lives on the runtime
// port, so the same adapter runs against docker locally, mock in
// tests, and ECS in production once that adapter lands.
//
// Spec: .context/plan/IP-184/20.5-imagesmoker-runtime-adapter.md
package runtime

import (
	"archive/tar"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"naokiagents/service/core/application/usecases/workspace/bootstrap"
	"naokiagents/service/core/application/usecases/workspace/helpers"
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// logTailCap bounds [output.SmokeResult.LogTail]. The port doc commits
// to ~16KiB; we keep that.
const logTailCap = 16 * 1024

// failedSetup / failedSmoke are the two values the adapter writes into
// [output.SmokeResult.Failed]. The smoker does not see the smoke
// entry's canonical name (SmokeInput carries steps only), so it
// reports the phase rather than the entry.
const (
	failedSetup = "SETUP"
	failedSmoke = "SMOKE"
)

// Smoker satisfies [output.ImageSmoker] by orchestrating a single
// container against the supplied [output.ContainerRuntime].
type Smoker struct {
	rt          output.ContainerRuntime
	hostTempDir string
	networkMode output.NetworkMode
}

var _ output.ImageSmoker = (*Smoker)(nil)

// New returns a smoker bound to rt. rt must be non-nil; the bootstrap
// only constructs the smoker when a runtime is wired.
//
// hostTempDir is the parent directory used for per-smoke scratch dirs.
// Empty falls back to os.TempDir(); Docker Desktop bind-mounts host
// temp dirs transparently. ECS or other split-kernel runtimes must
// pass a path visible to both sides.
//
// networkMode controls the smoke container's networking. Defaults to
// [output.NetworkBridge] when empty; SETUP scripts that need network
// (npm install etc.) require bridge.
func New(rt output.ContainerRuntime, hostTempDir string, networkMode output.NetworkMode) *Smoker {
	if networkMode == "" {
		networkMode = output.NetworkBridge
	}
	return &Smoker{rt: rt, hostTempDir: hostTempDir, networkMode: networkMode}
}

// Smoke runs SETUP (when present) followed by the smoke entry steps
// inside one ephemeral container, returning the first non-zero exit
// or success once both phases complete. Cleanup (Stop + Remove + temp
// dir) always runs.
func (s *Smoker) Smoke(ctx context.Context, in output.SmokeInput) (output.SmokeResult, error) {
	pullRef := strings.TrimSpace(in.ImageRef)
	if pullRef == "" {
		pullRef = strings.TrimSpace(in.Digest)
	}
	if pullRef == "" {
		return output.SmokeResult{}, fmt.Errorf("imagesmoker/runtime: image reference is required")
	}
	wsMount := helpers.PlatformWorkspaceMount
	switch wd := strings.TrimSpace(in.WorkDir); {
	case wd == "":
	case wd == wsMount:
	default:
		return output.SmokeResult{}, fmt.Errorf(
			"imagesmoker/runtime: WorkDir %q must be empty or %q (aligned with ticket execution)",
			wd, wsMount,
		)
	}

	rawRef := strings.TrimSpace(in.ImageRef)
	labelDigest := strings.TrimSpace(in.Digest)
	if labelDigest == "" {
		if i := strings.LastIndex(rawRef, "@"); i >= 0 && strings.HasPrefix(rawRef[i+1:], "sha256:") {
			labelDigest = rawRef[i+1:]
		} else {
			labelDigest = pullRef
		}
	}

	if in.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, in.Timeout)
		defer cancel()
	}

	start := time.Now()

	bootUC := bootstrap.NewUseCase(s.rt)
	runUC := posix_shell_steps.NewUseCase(s.rt)

	// Bootstrap with an ephemeral workspace — no host bind mount.
	wsOut, err := bootUC.Execute(ctx, bootstrap.Command{
		Image:          pullRef,
		ReadOnly:       false,
		Env:            mergeEnv(in.ResolvedEnv, in.ResolvedSecrets),
		ResourceLimits: parseResources(in.Runtime),
		NetworkMode:    s.networkMode,
		JobID:          "smoke:" + sanitizeJobID(labelDigest),
		Labels: map[string]string{
			"naoki.phase":  "smoke",
			"naoki.digest": labelDigest,
		},
	})
	if err != nil {
		return output.SmokeResult{}, wrapInfra("bootstrap workspace", err)
	}
	sess := wsOut.Session

	// Cleanup must always run, even on cancellation. Use a fresh
	// background context so a canceled smoke still drops the container.
	defer func() { _ = sess.Close() }()

	// Inject the repo tar into the ephemeral /workspace volume.
	// Stage to a temp dir named "workspace" so tarPath + CopyToContainer
	// lands at the correct container path (/workspace/...).
	if in.RepoTar != nil {
		if err := s.injectRepoTar(ctx, sess.ContainerID(), in.RepoTar); err != nil {
			return output.SmokeResult{}, wrapInfra("inject repo tar", err)
		}
	}

	var logBuf logTail

	// Diagnostic listing of the workdir as the container sees it — gated
	// behind NAOKI_SMOKE_DIAG=1 because the bind-mount + tar-unpack path
	// is now stable and most callers don't need this byte tax on every
	// smoke. Flip the env var to one of 1/true/yes/on to re-enable when
	// debugging "why is /app empty inside the container" again.
	if smokeDiagEnabled() {
		if probe, err := s.rt.Exec(ctx, sess.ContainerID(), []string{"/bin/sh", "-c", "ls -la " + wsMount + " 2>&1 | head -80"}, "/"); err == nil {
			logBuf.WriteString("[diag] " + wsMount + " on smoke start:\n")
			logBuf.WriteString(probe.Stdout)
			logBuf.WriteString(probe.Stderr)
			logBuf.WriteString("[diag] end\n")
		}
	}

	if len(in.Setup) > 0 {
		setupOut, err := runUC.Execute(ctx, posix_shell_steps.Command{
			ContainerID: sess.ContainerID(),
			WorkingDir:  sess.ExecWorkingDir(),
			Steps:       in.Setup,
			Emit: func(so, se string) {
				logBuf.WriteString(so)
				logBuf.WriteString(se)
			},
		})
		if err != nil {
			return output.SmokeResult{}, wrapInfra("exec setup", err)
		}
		if setupOut.ExitCode != 0 {
			return output.SmokeResult{
				ExitCode: setupOut.ExitCode,
				LogTail:  logBuf.String(),
				Failed:   failedSetup,
				Duration: time.Since(start),
			}, nil
		}
	}

	if len(in.Smoke) > 0 {
		smokeOut, err := runUC.Execute(ctx, posix_shell_steps.Command{
			ContainerID: sess.ContainerID(),
			WorkingDir:  sess.ExecWorkingDir(),
			Steps:       in.Smoke,
			Emit: func(so, se string) {
				logBuf.WriteString(so)
				logBuf.WriteString(se)
			},
		})
		if err != nil {
			return output.SmokeResult{}, wrapInfra("exec smoke", err)
		}
		if smokeOut.ExitCode != 0 {
			return output.SmokeResult{
				ExitCode: smokeOut.ExitCode,
				LogTail:  logBuf.String(),
				Failed:   failedSmoke,
				Duration: time.Since(start),
			}, nil
		}
	}

	return output.SmokeResult{
		ExitCode: 0,
		LogTail:  logBuf.String(),
		Duration: time.Since(start),
	}, nil
}

// injectRepoTar unpacks the GitHub-style codeload tarball (strip-first) into
// a staging directory named "workspace", then copies it into the container's
// /workspace volume via CopyTo. The staging dir is removed immediately after.
func (s *Smoker) injectRepoTar(ctx context.Context, containerID string, repoTar io.Reader) error {
	// Use a parent dir whose child is literally named "workspace" so that
	// tarPath(staging) produces entries like "workspace/..." and
	// CopyToContainer to "/" places them at /workspace/... in the container.
	parent, err := os.MkdirTemp(s.hostTempDir, "naoki-smoke-stage-")
	if err != nil {
		return fmt.Errorf("alloc staging dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(parent) }()

	staging := filepath.Join(parent, "workspace")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return fmt.Errorf("mkdir staging: %w", err)
	}
	if err := untarStripFirst(repoTar, staging); err != nil {
		return fmt.Errorf("unpack repo tar: %w", err)
	}
	if err := s.rt.CopyTo(ctx, containerID, staging, helpers.PlatformWorkspaceMount); err != nil {
		return fmt.Errorf("copy to container: %w", err)
	}
	return nil
}

// wrapInfra prefixes the op tag while preserving the cause via %w —
// runtime sentinels (ErrRuntimeUnavailable, ErrImageNotFound) remain
// errors.Is-detectable upstream as crash-class.
func wrapInfra(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("imagesmoker/runtime: %s: %w", op, err)
}

// mergeEnv layers ResolvedSecrets over ResolvedEnv. Secrets win on
// conflict — matches the resolver's last-wins ordering.
func mergeEnv(envs, secrets map[string]string) map[string]string {
	if len(envs) == 0 && len(secrets) == 0 {
		return nil
	}
	out := make(map[string]string, len(envs)+len(secrets))
	for k, v := range envs {
		out[k] = v
	}
	for k, v := range secrets {
		out[k] = v
	}
	return out
}

// parseResources interprets RUNTIME.{CPU,MEMORY} defensively. Parse
// failures fall back to the runtime's defaults rather than aborting
// the smoke run; the NAOKIFILE strings are advisory hints.
func parseResources(rt naokifile.Runtime) output.ResourceLimits {
	var lim output.ResourceLimits
	if cpu, ok := parseCPU(rt.CPU); ok {
		lim.CPUCores = cpu
	}
	if mem, ok := parseMemory(rt.Memory); ok {
		lim.MemoryBytes = mem
	}
	return lim
}

// parseCPU accepts "1", "1.5", or millicpu like "500m".
func parseCPU(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if strings.HasSuffix(s, "m") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "m"), 64)
		if err != nil || n <= 0 {
			return 0, false
		}
		return n / 1000, true
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// parseMemory accepts plain bytes ("1024") or unit-suffixed strings
// like "512Mi", "1Gi", "256M". Decimal units (M, G) use 1000-base;
// binary units (Mi, Gi) use 1024-base.
func parseMemory(s string) (uint64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	multipliers := []struct {
		suffix string
		mult   uint64
	}{
		{"Ki", 1 << 10}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40},
		{"K", 1_000}, {"M", 1_000_000}, {"G", 1_000_000_000}, {"T", 1_000_000_000_000},
	}
	for _, m := range multipliers {
		if strings.HasSuffix(s, m.suffix) {
			n, err := strconv.ParseUint(strings.TrimSuffix(s, m.suffix), 10, 64)
			if err != nil || n == 0 {
				return 0, false
			}
			return n * m.mult, true
		}
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n == 0 {
		return 0, false
	}
	return n, true
}

// sanitizeJobID makes a digest like "sha256:abc..." safe to embed in
// a JobID label. The runtime treats JobID as opaque, but adapters may
// stamp it into network names where ":" is invalid.
func sanitizeJobID(s string) string {
	s = strings.ReplaceAll(s, ":", "-")
	if len(s) > 48 {
		s = s[:48]
	}
	return s
}

// untarStripFirst writes the contents of r into dst, stripping the
// single leading directory that GitHub-style codeload tarballs wrap
// everything in (`owner-repo-sha/...`). If a file lives at the root
// (no leading component), it is written under dst as-is.
func untarStripFirst(r io.Reader, dst string) error {
	if r == nil {
		return nil
	}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := stripFirstComponent(hdr.Name)
		if name == "" {
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		if !strings.HasPrefix(target, filepath.Clean(dst)+string(filepath.Separator)) && target != filepath.Clean(dst) {
			// Defense against tar entries that try to escape dst via
			// "../" — refuse rather than silently relocating.
			return fmt.Errorf("tar entry escapes dest: %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				_ = f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		default:
			// Skip device nodes, fifos, etc. — repo tarballs shouldn't
			// contain them, and we don't want to require root.
		}
	}
}

func stripFirstComponent(p string) string {
	p = strings.TrimPrefix(p, "./")
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return ""
}

// smokeDiagEnabled reports whether NAOKI_SMOKE_DIAG opts in to the
// per-smoke workdir listing. Accepts the usual truthy strings; anything
// else (including empty) keeps the diag off.
func smokeDiagEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("NAOKI_SMOKE_DIAG"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// logTail buffers up to logTailCap bytes, dropping the oldest content
// when full. Adapter-side truncation is what the port asks for.
type logTail struct {
	buf []byte
}

func (l *logTail) WriteString(s string) {
	if s == "" {
		return
	}
	l.buf = append(l.buf, s...)
	if len(l.buf) > logTailCap {
		l.buf = l.buf[len(l.buf)-logTailCap:]
	}
}

func (l *logTail) String() string { return string(l.buf) }
