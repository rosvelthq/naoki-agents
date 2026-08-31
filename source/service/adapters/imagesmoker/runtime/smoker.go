// Package runtime implements [output.ImageSmoker] on top of any
// [output.EnvironmentsProvider]. Every primitive the smoker needs —
// create, copy, exec, stop, remove — already lives on the runtime
// port, so the same adapter runs against docker locally, mock in
// tests, and ECS in production once that adapter lands.
//
// Spec: .context/plan/IP-184/20.5-imagesmoker-runtime-adapter.md
package runtime

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/bootstrap"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	helpers "naokiagents/service/core/application/usecases/workspace/library"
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

// Smoker satisfies [output.ImageSmoker] via [output.EnvironmentsProvider].
type Smoker struct {
	provider    output.EnvironmentsProvider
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
func New(provider output.EnvironmentsProvider, hostTempDir string, networkMode output.NetworkMode) *Smoker {
	if networkMode == "" {
		networkMode = output.NetworkBridge
	}
	return &Smoker{provider: provider, hostTempDir: hostTempDir, networkMode: networkMode}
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

	bootUC := bootstrap.NewUseCase(s.provider)
	runUC := shellsteps.NewUseCase()

	// Bootstrap with an ephemeral workspace — no host bind mount.
	wsOut, err := bootUC.Execute(ctx, bootstrap.Command{
		Image:          pullRef,
		ReadOnly:       false,
		Env:            mergeEnv(in.ResolvedEnv, in.ResolvedSecrets),
		ResourceLimits: resourceLimitsFromEnvironment(in.Scheduler),
		NetworkMode:    s.networkMode,
		// JobID is embedded in Docker network/container names (<prefix><jobID>-<key>).
		// Prefix defaults to njob-; presentation layers may override ResourceNamePrefix.
		// Colons are invalid — use a hyphenated prefix, not "smoke:".
		JobID: "smoke-" + sanitizeJobID(labelDigest),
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

	// Populate /workspace: prefer a direct archive download inside the
	// environment (production). RepoTar inject remains for unit tests /
	// offline paths that already have a stream.
	switch {
	case strings.TrimSpace(in.RepoArchiveURL) != "":
		if err := fetchRepoArchive(ctx, sess.Environment(), helpers.PlatformWorkspaceMount, in.RepoArchiveURL); err != nil {
			return output.SmokeResult{}, wrapInfra("fetch repo archive", err)
		}
	case in.RepoTar != nil:
		if err := s.injectRepoTar(ctx, sess.Environment(), in.RepoTar); err != nil {
			return output.SmokeResult{}, wrapInfra("inject repo tar", err)
		}
	}

	var logBuf logTail

	// Diagnostic listing of the workdir as the container sees it — gated
	// behind INTERNAL__SMOKE__DIAG=1 because the bind-mount + tar-unpack path
	// is now stable and most callers don't need this byte tax on every
	// smoke. Flip the env var to one of 1/true/yes/on to re-enable when
	// debugging "why is /app empty inside the container" again.
	if smokeDiagEnabled() {
		if probe, err := sess.Environment().Exec(ctx, []string{"/bin/sh", "-c", "ls -la " + wsMount + " 2>&1 | head -80"}, "/"); err == nil {
			logBuf.WriteString("[diag] " + wsMount + " on smoke start:\n")
			logBuf.WriteString(probe.Stdout)
			logBuf.WriteString(probe.Stderr)
			logBuf.WriteString("[diag] end\n")
		}
	}

	if len(in.Setup) > 0 {
		setupOut, err := runUC.Execute(ctx, shellsteps.Command{
			Environment: sess.Environment(),
			WorkingDir:  sess.ExecWorkingDir(),
			Script:      in.Setup,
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
		smokeOut, err := runUC.Execute(ctx, shellsteps.Command{
			Environment: sess.Environment(),
			WorkingDir:  sess.ExecWorkingDir(),
			Script:      in.Smoke,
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

// fetchRepoArchive downloads a gzipped-tar snapshot (no .git) into mount
// inside the environment. One Exec: curl|tar. The URL is a short-lived
// provider redirect target (GitHub archive) — never logged by callers.
func fetchRepoArchive(ctx context.Context, env output.Environment, mount, archiveURL string) error {
	archiveURL = strings.TrimSpace(archiveURL)
	if archiveURL == "" {
		return fmt.Errorf("empty archive url")
	}
	if mount == "" {
		mount = helpers.PlatformWorkspaceMount
	}
	// Prefer curl (IMAGE.VERIFY already requires it on stage images); fall
	// back to wget. strip-components=1 drops the GitHub leading owner-repo-sha/ dir.
	script := fmt.Sprintf(
		`set -e
mount=%s
url=%s
mkdir -p "$mount"
tmp=$(mktemp)
if command -v curl >/dev/null 2>&1; then
  curl -fsSL --max-time 600 -o "$tmp" "$url"
elif command -v wget >/dev/null 2>&1; then
  wget -q -T 600 -O "$tmp" "$url"
else
  echo "fetch repo archive: need curl or wget" >&2
  exit 127
fi
tar -xzf "$tmp" --strip-components=1 -C "$mount"
rm -f "$tmp"
`,
		shellSingleQuote(mount),
		shellSingleQuote(archiveURL),
	)
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", script}, "/")
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		detail := strings.TrimSpace(res.Stderr + "\n" + res.Stdout)
		if len(detail) > 512 {
			detail = detail[len(detail)-512:]
		}
		return fmt.Errorf("fetch archive exit %d: %s", res.ExitCode, detail)
	}
	return nil
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// injectRepoTar unpacks the repo tarball into staging, archives + gzips it,
// and streams it into the container /workspace volume via Exec (no host copy).
//
// The payload is gzipped and chunked near the execution-broker command-size
// ceiling so aws-lambda (one ECS Exec / SSM session per chunk) finishes inside
// the default 30m smoke budget. Plain 48KiB uncompressed chunks timed out on
// stage (see inject deadline on NAOKIFILE_EVALUATION).
func (s *Smoker) injectRepoTar(ctx context.Context, env output.Environment, repoTar io.Reader) error {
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
	archive, err := tarDir(staging)
	if err != nil {
		return fmt.Errorf("archive staging: %w", err)
	}
	compressed, err := gzipBytes(archive)
	if err != nil {
		return fmt.Errorf("gzip staging: %w", err)
	}
	mount := helpers.PlatformWorkspaceMount
	if err := writeBase64Tar(ctx, env, mount, compressed); err != nil {
		return err
	}
	return nil
}

// executionBrokerMaxCommandBytes mirrors naoki-platform
// infrastructure/lambda/provisioner/execution_broker.py MAX_COMMAND_BYTES:
// sum(len(arg) for arg in command) must stay ≤ this value.
const executionBrokerMaxCommandBytes = 128 * 1024

// maxSmokeTarChunk is the largest binary slice whose `sh -c` base64 write
// still fits under [executionBrokerMaxCommandBytes].
var maxSmokeTarChunk = maxChunkForBrokerLimit(executionBrokerMaxCommandBytes)

func maxChunkForBrokerLimit(limit int) int {
	const path = "/workspace/.naoki-inject.tar.gz"
	lo, hi := 0, limit
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if injectCommandArgBytes(path, mid, false) <= limit &&
			injectCommandArgBytes(path, mid, true) <= limit {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo > 3 {
		lo -= lo % 3 // tidy base64 groups
	}
	if lo < 48*1024 {
		// Should not happen with the 128KiB broker budget; keep a floor so a
		// mistaken limit still makes progress.
		return 48 * 1024
	}
	return lo
}

func injectCommandArgBytes(path string, chunkLen int, truncate bool) int {
	// Match encoding length without allocating the payload.
	b64Len := ((chunkLen + 2) / 3) * 4
	script := injectChunkScript(path, strings.Repeat("A", b64Len), truncate)
	return len("/bin/sh") + len("-c") + len(script)
}

func injectChunkScript(path, b64 string, truncate bool) string {
	if truncate {
		return fmt.Sprintf("printf '%%s' '%s' | base64 -d > '%s'", b64, path)
	}
	return fmt.Sprintf("printf '%%s' '%s' | base64 -d >> '%s'", b64, path)
}

func gzipBytes(p []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(p); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeBase64Tar(ctx context.Context, env output.Environment, mount string, archive []byte) error {
	mkdir := fmt.Sprintf("mkdir -p %s", mount)
	if res, err := env.Exec(ctx, []string{"/bin/sh", "-c", mkdir}, "/"); err != nil {
		return fmt.Errorf("mkdir workspace: %w", err)
	} else if res.ExitCode != 0 {
		return fmt.Errorf("mkdir workspace exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	tarPath := mount + "/.naoki-inject.tar.gz"
	if err := writeBytesChunked(ctx, env, tarPath, archive); err != nil {
		return err
	}
	extract := fmt.Sprintf("tar -xzf '%s' -C '%s' && rm -f '%s'", tarPath, mount, tarPath)
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", extract}, "/")
	if err != nil {
		return fmt.Errorf("extract tar: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("extract tar exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func writeBytesChunked(ctx context.Context, env output.Environment, path string, data []byte) error {
	if len(data) <= maxSmokeTarChunk {
		return writeBase64Chunk(ctx, env, path, data, true)
	}
	if err := writeBase64Chunk(ctx, env, path, data[:0], true); err != nil {
		return err
	}
	for off := 0; off < len(data); off += maxSmokeTarChunk {
		end := off + maxSmokeTarChunk
		if end > len(data) {
			end = len(data)
		}
		if err := writeBase64Chunk(ctx, env, path, data[off:end], false); err != nil {
			return err
		}
	}
	return nil
}

func writeBase64Chunk(ctx context.Context, env output.Environment, path string, chunk []byte, truncate bool) error {
	enc := base64.StdEncoding.EncodeToString(chunk)
	script := injectChunkScript(path, enc, truncate)
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", script}, "/")
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("write chunk exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func tarDir(root string) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	err := filepath.Walk(root, func(p string, fi os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		hdr, err := tar.FileInfoHeader(fi, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			if _, err := io.Copy(tw, f); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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

// mergeEnv layers ResolvedSecrets over ResolvedEnv. Sensitive values win on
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

func resourceLimitsFromEnvironment(env naokifile.Environment) output.ResourceLimits {
	lim := env.ResolvedLimits()
	return output.ResourceLimits{
		CPUCores:    lim.CPUCores,
		MemoryBytes: lim.MemoryBytes,
	}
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

// smokeDiagEnabled reports whether INTERNAL__SMOKE__DIAG opts in to the
// per-smoke workdir listing. Accepts the usual truthy strings; anything
// else (including empty) keeps the diag off.
func smokeDiagEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("INTERNAL__SMOKE__DIAG"))) {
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
