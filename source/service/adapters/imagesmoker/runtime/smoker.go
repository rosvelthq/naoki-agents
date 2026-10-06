// Package runtime implements [output.ImageSmoker] on top of any
// the Ecosystems service. Every primitive the smoker needs —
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
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	envlib "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/integrationrefs"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/bootstrap"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	helpers "naokiagents/service/core/application/usecases/workspace/library"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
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
	failedRun   = "RUN"
)

const defaultRunProbeTimeout = 4 * time.Minute

var (
	runProbeInterval = 2 * time.Second
	runLoopbackGrace = 20 * time.Second
)

var errArchiveFetcherMissing = errors.New("image has neither curl nor wget")

// Smoker satisfies [output.ImageSmoker] over the Ecosystems service.
type Smoker struct {
	provider    bootstrap.Provisioner
	hostTempDir string
	networkMode ecosystem.NetMode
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
// bridge when empty; SETUP scripts that need network
// (npm install etc.) require bridge.
func New(provider bootstrap.Provisioner, hostTempDir string, networkMode ecosystem.NetMode) *Smoker {
	if networkMode == "" {
		networkMode = ecosystem.NetBridge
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
	runtimeEnv := mergeEnv(in.ResolvedEnv, in.ResolvedSecrets)
	if len(in.Run) > 0 {
		if in.Port <= 0 {
			return output.SmokeResult{}, fmt.Errorf("imagesmoker/runtime: RUN requires a primary port")
		}
		if runtimeEnv == nil {
			runtimeEnv = map[string]string{}
		}
		runtimeEnv["PORT"] = strconv.Itoa(in.Port)
	}
	wsOut, err := bootUC.Execute(ctx, bootstrap.Command{
		Image:          pullRef,
		ReadOnly:       false,
		Env:            runtimeEnv,
		ResourceLimits: envlib.LimitsFromNaokifile(in.Scheduler),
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

	var logBuf logTail

	// Populate /workspace: prefer a direct archive download inside the
	// environment (production). RepoTar inject remains for unit tests /
	// offline paths that already have a stream.
	switch {
	case strings.TrimSpace(in.RepoArchiveURL) != "":
		if err := fetchRepoArchive(ctx, sess.Pod(), helpers.PlatformWorkspaceMount, in.RepoArchiveURL); err != nil {
			if errors.Is(err, errArchiveFetcherMissing) {
				message := "the image needs curl or wget to fetch the repository: add it to IMAGE.BUILD"
				logBuf.WriteString(message)
				return output.SmokeResult{
					ExitCode:      127,
					LogTail:       logBuf.String(),
					Failed:        failedSetup,
					FailedCommand: "fetch repository archive",
					Message:       message,
					Duration:      time.Since(start),
				}, nil
			}
			return output.SmokeResult{}, wrapInfra("fetch repo archive", err)
		}
	case in.RepoTar != nil:
		if err := s.injectRepoTar(ctx, sess.Pod(), in.RepoTar); err != nil {
			return output.SmokeResult{}, wrapInfra("inject repo tar", err)
		}
	}

	// Diagnostic listing of the workdir as the container sees it — gated
	// behind INTERNAL__SMOKE__DIAG=1 because the bind-mount + tar-unpack path
	// is now stable and most callers don't need this byte tax on every
	// smoke. Flip the env var to one of 1/true/yes/on to re-enable when
	// debugging "why is /app empty inside the container" again.
	if smokeDiagEnabled() {
		if probe, err := sess.Pod().Exec(ctx, []string{"/bin/sh", "-c", "ls -la " + wsMount + " 2>&1 | head -80"}, "/"); err == nil {
			logBuf.WriteString("[diag] " + wsMount + " on smoke start:\n")
			logBuf.WriteString(probe.Stdout)
			logBuf.WriteString(probe.Stderr)
			logBuf.WriteString("[diag] end\n")
		}
	}

	if len(in.Setup) > 0 {
		setupOut, err := runUC.Execute(ctx, shellsteps.Command{
			Pod:        sess.Pod(),
			WorkingDir: sess.ExecWorkingDir(),
			Script:     in.Setup,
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
				ExitCode:      setupOut.ExitCode,
				LogTail:       logBuf.String(),
				Failed:        failedSetup,
				FailedStep:    setupOut.FailedStep,
				FailedCommand: setupOut.FailedCommand,
				Duration:      time.Since(start),
			}, nil
		}
	}

	if len(in.Smoke) > 0 {
		smokeOut, err := runUC.Execute(ctx, shellsteps.Command{
			Pod:        sess.Pod(),
			WorkingDir: sess.ExecWorkingDir(),
			Script:     in.Smoke,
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
				ExitCode:      smokeOut.ExitCode,
				LogTail:       logBuf.String(),
				Failed:        failedSmoke,
				FailedStep:    smokeOut.FailedStep,
				FailedCommand: smokeOut.FailedCommand,
				Duration:      time.Since(start),
			}, nil
		}
	}

	if len(in.Run) > 0 {
		res, err := smokeRun(ctx, sess.Pod(), sess.ExecWorkingDir(), in.Run, in.Port, in.RunProbeTimeout, start, &logBuf)
		if err != nil {
			return output.SmokeResult{}, wrapInfra("probe run", err)
		}
		if res.Failed != "" {
			return res, nil
		}
	}

	return output.SmokeResult{
		ExitCode: 0,
		LogTail:  logBuf.String(),
		Duration: time.Since(start),
	}, nil
}

func smokeRun(
	ctx context.Context,
	env unit.Executor,
	workdir string,
	run naokifile.Script,
	port int,
	timeout time.Duration,
	smokeStart time.Time,
	logBuf *logTail,
) (output.SmokeResult, error) {
	if timeout <= 0 {
		timeout = defaultRunProbeTimeout
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	body := strings.Join(naokifile.RunsSequential(run), "\n")
	if flattened, err := integrationrefs.Flatten(body); err == nil {
		body = flattened
	}
	body = envlib.FlattenNkiSugar(body)
	launch := runLaunchScript(body)
	res, err := env.Exec(probeCtx, []string{"/bin/sh", "-c", launch}, workdir)
	if err != nil {
		return output.SmokeResult{}, err
	}
	if res.ExitCode != 0 {
		return output.SmokeResult{}, fmt.Errorf("start RUN exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	defer stopSmokeRun(env)

	runStart := time.Now()
	var loopbackSince time.Time
	for {
		stateRes, probeErr := env.Exec(probeCtx, []string{"/bin/sh", "-c", envlib.ListeningState(port)}, "/")
		if probeErr != nil && probeCtx.Err() == nil {
			return output.SmokeResult{}, probeErr
		}
		state := strings.TrimSpace(stateRes.Stdout)
		if state == "wildcard" {
			return output.SmokeResult{}, nil
		}

		status, statusErr := runProcessStatus(probeCtx, env)
		if statusErr != nil && probeCtx.Err() == nil {
			return output.SmokeResult{}, statusErr
		}
		if strings.HasPrefix(status, "exited:") {
			code, _ := strconv.Atoi(strings.TrimPrefix(status, "exited:"))
			message := fmt.Sprintf("RUN exited with code %d before listening on port %d", code, port)
			appendRunLog(probeCtx, env, logBuf)
			return runFailure(code, body, message, smokeStart, logBuf), nil
		}

		now := time.Now()
		if state == "loopback" {
			if loopbackSince.IsZero() {
				loopbackSince = now
			}
			if now.Sub(loopbackSince) >= runLoopbackGrace {
				message := fmt.Sprintf("the app listens on 127.0.0.1:%d only; bind it to 0.0.0.0 (for example --host 0.0.0.0)", port)
				appendRunLog(probeCtx, env, logBuf)
				return runFailure(1, body, message, smokeStart, logBuf), nil
			}
		} else {
			loopbackSince = time.Time{}
		}

		select {
		case <-probeCtx.Done():
			if err := ctx.Err(); err != nil {
				return output.SmokeResult{}, err
			}
			ports := listeningPorts(env)
			message := fmt.Sprintf("nothing listened on port %d after %ds; listening ports: %s", port, int(time.Since(runStart).Seconds()), ports)
			appendRunLog(context.Background(), env, logBuf)
			return runFailure(1, body, message, smokeStart, logBuf), nil
		case <-time.After(runProbeInterval):
		}
	}
}

func runLaunchScript(body string) string {
	return fmt.Sprintf(`rm -f /tmp/naoki-smoke-run.exit /tmp/naoki-smoke-run.pid
: > /tmp/naoki-smoke-run.log
printf '%%s\n' %s > /tmp/naoki-smoke-run.sh
printf '%%s\n' %s > /tmp/naoki-smoke-runner.sh
setsid /bin/sh /tmp/naoki-smoke-runner.sh >/tmp/naoki-smoke-run.log 2>&1 </dev/null &
printf '%%s\n' "$!" > /tmp/naoki-smoke-run.pid
`, shellSingleQuote(body), shellSingleQuote("/bin/sh /tmp/naoki-smoke-run.sh\ncode=$?\nprintf '%s\\n' \"$code\" > /tmp/naoki-smoke-run.exit\nexit \"$code\""))
}

func runProcessStatus(ctx context.Context, env unit.Executor) (string, error) {
	const script = `if [ -r /tmp/naoki-smoke-run.exit ]; then
  code=
  IFS= read -r code < /tmp/naoki-smoke-run.exit || true
  printf 'exited:%s\n' "${code:-1}"
elif [ -r /tmp/naoki-smoke-run.pid ]; then
  pid=
  IFS= read -r pid < /tmp/naoki-smoke-run.pid || true
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then printf 'running\n'; else printf 'exited:1\n'; fi
else
  printf 'exited:1\n'
fi`
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", script}, "/")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Stdout), nil
}

func runFailure(code int, command, message string, start time.Time, logBuf *logTail) output.SmokeResult {
	// A RUN that exits 0 (echo, true) still failed: nothing is serving. Callers
	// read ExitCode 0 as a pass, so never report 0 for a failure.
	if code == 0 {
		code = 1
	}
	return output.SmokeResult{
		ExitCode:      code,
		LogTail:       logBuf.String(),
		Failed:        failedRun,
		FailedCommand: truncateRunCommand(command),
		Message:       message,
		Duration:      time.Since(start),
	}
}

func truncateRunCommand(command string) string {
	const maxRunes = 300
	runes := []rune(command)
	if len(runes) <= maxRunes {
		return command
	}
	return string(runes[:maxRunes-1]) + "…"
}

func appendRunLog(ctx context.Context, env unit.Executor, logBuf *logTail) {
	const script = `file=/tmp/naoki-smoke-run.log
[ -r "$file" ] || exit 0
last_lines=
line_count=0
newline='
'
while IFS= read -r line || [ -n "$line" ]; do
  if [ -z "$last_lines" ]; then last_lines=$line; else last_lines="$last_lines$newline$line"; fi
  line_count=$((line_count + 1))
  if [ "$line_count" -gt 60 ]; then
    last_lines=${last_lines#*"$newline"}
    line_count=$((line_count - 1))
  fi
done < "$file"
printf '%s\n' "$last_lines"`
	logCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if res, err := env.Exec(logCtx, []string{"/bin/sh", "-c", script}, "/"); err == nil {
		logBuf.WriteString(res.Stdout)
		logBuf.WriteString(res.Stderr)
	}
}

func listeningPorts(env unit.Executor) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", envlib.ListeningPorts()}, "/")
	if err != nil {
		return "unknown"
	}
	ports := strings.TrimSpace(res.Stdout)
	if ports == "" {
		return "none"
	}
	return ports
}

func stopSmokeRun(env unit.Executor) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const script = `pid=
if [ -r /tmp/naoki-smoke-run.pid ]; then IFS= read -r pid < /tmp/naoki-smoke-run.pid || true; fi
if [ -n "$pid" ]; then
  kill -TERM "-$pid" 2>/dev/null || true
  kill -KILL "-$pid" 2>/dev/null || true
fi`
	_, _ = env.Exec(ctx, []string{"/bin/sh", "-c", script}, "/")
}

// fetchRepoArchive downloads a gzipped-tar snapshot (no .git) into mount
// inside the environment. One Exec: curl|tar. The URL is a short-lived
// provider redirect target (GitHub archive) — never logged by callers.
func fetchRepoArchive(ctx context.Context, env unit.Executor, mount, archiveURL string) error {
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
		if res.ExitCode == 127 && strings.Contains(detail, "need curl or wget") {
			return fmt.Errorf("%w: %s", errArchiveFetcherMissing, detail)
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
// ceiling so a driver that opens one session per chunk finishes inside
// the default 30m smoke budget. Plain 48KiB uncompressed chunks timed out on
// stage (see inject deadline on NAOKIFILE_EVALUATION).
func (s *Smoker) injectRepoTar(ctx context.Context, env unit.Executor, repoTar io.Reader) error {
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

func writeBase64Tar(ctx context.Context, env unit.Executor, mount string, archive []byte) error {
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

func writeBytesChunked(ctx context.Context, env unit.Executor, path string, data []byte) error {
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

func writeBase64Chunk(ctx context.Context, env unit.Executor, path string, chunk []byte, truncate bool) error {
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
