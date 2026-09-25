// Package localregistry implements [output.ImageBuilder] for development and
// parity testing: Docker builds an image locally, verifies with ephemeral
// containers, pushes to an OCI v2 registry, and returns a digest-backed
// reference from [output.ImageBuilder.Publish].
//
// Requires Docker CLI + daemon. For HTTP registries on localhost, configure
// Docker "insecure-registries" to match your registry host.
//
// Spec: /.cursor/plans/03-builder-local-push.md (docker push path).
package localregistry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// Modern Docker pushes write a multi-platform OCI index by default, so
// registry rejects HEAD/GET on the index digest with
//
//	"OCI index found, but accept header does not support OCI indexes"
//
// unless the Accept header advertises the index media types. We list both
// the index and single-arch manifest media types so we cover whatever
// `docker push` chose to write.
const (
	manifestAccept = "application/vnd.oci.image.index.v1+json, " +
		"application/vnd.docker.distribution.manifest.list.v2+json, " +
		"application/vnd.oci.image.manifest.v1+json, " +
		"application/vnd.docker.distribution.manifest.v2+json"
	localRepo = "naoki-local-build"
)

var _ output.ImageBuilder = (*Builder)(nil)

// Config drives registry URL and repository layout.
type Config struct {
	// RegistryHost is host[:port] without a scheme, e.g. "127.0.0.1:11032".
	// Docker build/push and HTTP digest probes hit this endpoint.
	RegistryHost string
	// AdvertisedHost, when set, replaces RegistryHost inside returned ImageRefs
	// (Exists/Publish). Use when the service's Docker pushes to localhost but
	// pulls happen from another route (e.g. ECS via VPC endpoint).
	AdvertisedHost string
	// RepositoryPrefix is an optional leading path segment (no leading slash),
	// e.g. "naoki/dev". Joined as "<prefix>/naoki-build".
	RepositoryPrefix string
	// PlainHTTP uses http:// for registry API probes.
	PlainHTTP bool
}

// Builder shells out to docker and probes the registry HTTP API.
type Builder struct {
	cfg Config

	mu       sync.Mutex
	byFP     map[string]*pendingBuild
	byDigest map[string]*pendingBuild // same pointer as byFP[value.fp]
}

type pendingBuild struct {
	fp        string
	digest    output.Digest // config id from daemon after Build
	tagSuffix string
	localRef  string
	dir       string
	img       naokifile.Image
}

// New validates cfg.
func New(cfg Config) (*Builder, error) {
	cfg.RegistryHost = normalizeRegistryHost(cfg.RegistryHost)
	if cfg.RegistryHost == "" {
		return nil, errors.New("localregistry: RegistryHost is required")
	}
	cfg.AdvertisedHost = normalizeRegistryHost(cfg.AdvertisedHost)
	return &Builder{cfg: cfg, byFP: make(map[string]*pendingBuild), byDigest: make(map[string]*pendingBuild)}, nil
}

func normalizeRegistryHost(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "https://")
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, "/")
}

func (b *Builder) pushHost() string { return b.cfg.RegistryHost }

func (b *Builder) advertisedHost() string {
	if s := strings.TrimSpace(b.cfg.AdvertisedHost); s != "" {
		return s
	}
	return b.cfg.RegistryHost
}

func (b *Builder) repoPath() string {
	p := strings.Trim(strings.TrimSpace(b.cfg.RepositoryPrefix), "/")
	if p == "" {
		p = "naoki"
	}
	return p + "/naoki-build"
}

func fingerprintTagSuffix(fp string) (string, error) {
	fp = strings.TrimSpace(fp)
	fp = strings.TrimPrefix(strings.ToLower(fp), "sha256:")
	const want = 64
	if len(fp) != want {
		return "", fmt.Errorf("localregistry: fingerprint hex must be %d chars after sha256:, got %d", want, len(fp))
	}
	for _, r := range fp {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
		default:
			return "", errors.New("localregistry: fingerprint must be lowercase hex")
		}
	}
	return fp, nil
}

func registryScheme(cfg Config) string {
	if cfg.PlainHTTP {
		return "http://"
	}
	return "https://"
}

func (b *Builder) manifestURL(host, tag string) string {
	return fmt.Sprintf("%s%s/v2/%s/manifests/%s", registryScheme(b.cfg), host, b.repoPath(), tag)
}

// Exists reports whether the registry already has a manifest for this fingerprint tag.
func (b *Builder) Exists(ctx context.Context, fingerprint string) (output.Digest, string, bool, error) {
	tag, err := fingerprintTagSuffix(fingerprint)
	if err != nil {
		return "", "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, b.manifestURL(b.pushHost(), tag), nil)
	if err != nil {
		return "", "", false, err
	}
	req.Header.Set("Accept", manifestAccept)
	client := &http.Client{Timeout: 15 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return "", "", false, fmt.Errorf("localregistry exists: %w: %w", err, output.ErrInfrastructure)
	}
	defer func() { _ = res.Body.Close() }()

	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return "", "", false, nil
	default:
		return "", "", false, fmt.Errorf("localregistry exists: registry %s: %w", res.Status, output.ErrInfrastructure)
	}

	dgst := strings.TrimSpace(res.Header.Get("Docker-Content-Digest"))
	if dgst == "" || !strings.HasPrefix(dgst, "sha256:") {
		r2, err := http.NewRequestWithContext(ctx, http.MethodGet, b.manifestURL(b.pushHost(), tag), nil)
		if err == nil {
			r2.Header.Set("Accept", manifestAccept)
			if resp, err2 := client.Do(r2); err2 == nil {
				func() {
					defer func() { _ = resp.Body.Close() }()
					_, _ = io.Copy(io.Discard, resp.Body)
					if resp.StatusCode == http.StatusOK {
						dgst = strings.TrimSpace(resp.Header.Get("Docker-Content-Digest"))
					}
				}()
			}
		}
		if dgst == "" || !strings.HasPrefix(dgst, "sha256:") {
			return "", "", false, errors.New("localregistry exists: missing Docker-Content-Digest")
		}
	}
	imgRef := fmt.Sprintf("%s/%s@%s", b.advertisedHost(), b.repoPath(), dgst)
	return output.Digest(dgst), imgRef, true, nil
}

// Build writes a Dockerfile and runs docker build.
func (b *Builder) Build(ctx context.Context, img naokifile.Image, fingerprint string) (output.Digest, error) {
	if fingerprint == "" {
		return "", errors.New("localregistry build: fingerprint required")
	}
	tagSuffix, err := fingerprintTagSuffix(fingerprint)
	if err != nil {
		return "", err
	}

	dir, err := os.MkdirTemp("", "naoki-lr-*")
	if err != nil {
		return "", fmt.Errorf("localregistry build: temp: %w", err)
	}
	if err := writeDockerfile(filepath.Join(dir, "Dockerfile"), dir, img); err != nil {
		_ = rmTree(dir)
		return "", err
	}

	localRef := localRepo + ":" + tagSuffix
	if err := docker(ctx, dir, "build", "-t", localRef, "."); err != nil {
		_ = rmTree(dir)
		return "", fmt.Errorf("localregistry docker build: %w", err)
	}

	sum, err := imageConfigDigest(ctx, localRef)
	if err != nil {
		_ = rmTree(dir)
		return "", fmt.Errorf("localregistry build: inspect image: %w", err)
	}

	p := &pendingBuild{
		fp:        fingerprint,
		digest:    sum,
		tagSuffix: tagSuffix,
		localRef:  localRef,
		dir:       dir,
		img:       img,
	}
	b.mu.Lock()
	if prev := b.byFP[fingerprint]; prev != nil {
		delete(b.byFP, prev.fp)
		delete(b.byDigest, string(prev.digest))
		if prev.dir != "" && prev.dir != dir {
			_ = rmTree(prev.dir)
		}
	}
	b.byFP[fingerprint] = p
	b.byDigest[string(sum)] = p
	b.mu.Unlock()

	return sum, nil
}

// Verify runs VERIFY steps inside a throwaway container from the local tag.
func (b *Builder) Verify(ctx context.Context, d output.Digest, script naokifile.Script) error {
	b.mu.Lock()
	pend := b.byDigest[string(d)]
	b.mu.Unlock()
	if pend == nil {
		return errors.New("localregistry verify: no pending build for digest — call Build first")
	}
	scopes := naokifile.ImageInterpScopes(pend.img.Environment)
	runs, _ := naokifile.FlattenRuns(script, scopes)
	if len(runs) == 0 {
		return nil
	}
	workdirFlags := dockerWorkdir(workDirFromDockerContext(pend.dir))
	for _, run := range runs {
		args := []string{"docker", "run", "--rm"}
		args = append(args, workdirFlags...)
		args = append(args, pend.localRef, "/bin/sh", "-c", run)
		if err := runDockerArgv(ctx, args); err != nil {
			b.purgePending(pend)
			return fmt.Errorf("localregistry verify step: %w", err)
		}
	}
	return nil
}

func dockerWorkdir(wd string) []string {
	if strings.TrimSpace(wd) == "" {
		return nil
	}
	return []string{"-w", wd}
}

// Publish tags the daemon image and pushes it to cfg.RegistryHost.
func (b *Builder) Publish(ctx context.Context, d output.Digest, fingerprint, tagAlias string) (string, error) {
	_ = d
	_ = tagAlias
	if fingerprint == "" {
		return "", errors.New("localregistry publish: fingerprint required")
	}
	tagSuffix, err := fingerprintTagSuffix(fingerprint)
	if err != nil {
		return "", err
	}

	b.mu.Lock()
	pend := b.byFP[fingerprint]
	if pend == nil || pend.localRef == "" {
		b.mu.Unlock()
		return "", errors.New("localregistry publish: no pending image for fingerprint")
	}
	remoteTag := pend.localRef
	b.mu.Unlock()

	dest := fmt.Sprintf("%s/%s:%s", b.cfg.RegistryHost, b.repoPath(), tagSuffix)
	if err := docker(ctx, "", "tag", remoteTag, dest); err != nil {
		b.purgePending(pend)
		return "", fmt.Errorf("localregistry docker tag: %w", err)
	}
	if err := docker(ctx, "", "push", dest); err != nil {
		b.purgePending(pend)
		return "", fmt.Errorf("localregistry docker push: %w", err)
	}

	dgstHead, err := b.fetchManifestDigest(ctx, tagSuffix)
	if err != nil {
		b.purgePending(pend)
		return "", err
	}

	b.purgePending(pend)
	imgRef := fmt.Sprintf("%s/%s@%s", b.advertisedHost(), b.repoPath(), dgstHead)
	return imgRef, nil
}

func (b *Builder) purgePending(p *pendingBuild) {
	if p == nil {
		return
	}
	b.mu.Lock()
	cur := b.byFP[p.fp]
	if cur != p {
		b.mu.Unlock()
		return
	}
	delete(b.byFP, p.fp)
	delete(b.byDigest, string(p.digest))
	dir := p.dir
	b.mu.Unlock()
	if dir != "" {
		_ = rmTree(dir)
	}
}

func (b *Builder) fetchManifestDigest(ctx context.Context, tag string) (string, error) {
	u := b.manifestURL(b.pushHost(), tag)
	client := &http.Client{Timeout: 2 * time.Minute}

	dgst, status, err := b.oneManifestProbe(ctx, client, http.MethodHead, u)
	if err != nil {
		return "", err
	}
	if dgst != "" {
		return dgst, nil
	}
	if status != http.StatusOK {
		dgst2, status2, err := b.oneManifestProbe(ctx, client, http.MethodGet, u)
		if err != nil {
			return "", err
		}
		if status2 != http.StatusOK {
			return "", fmt.Errorf("localregistry digest: registry HEAD %d, GET %d", status, status2)
		}
		if dgst2 != "" {
			return dgst2, nil
		}
	}
	return "", errors.New("localregistry digest: missing Docker-Content-Digest after HEAD and GET")
}

func (b *Builder) oneManifestProbe(ctx context.Context, client *http.Client, method, u string) (dg string, status int, err error) {
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Accept", manifestAccept)
	res, err := client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("localregistry digest: manifest %s: %w", method, err)
	}
	defer func() { _ = res.Body.Close() }()
	if method == http.MethodGet {
		_, _ = io.Copy(io.Discard, res.Body)
	}
	dgst := strings.TrimSpace(res.Header.Get("Docker-Content-Digest"))
	if dgst != "" && !strings.HasPrefix(dgst, "sha256:") {
		dgst = ""
	}
	return dgst, res.StatusCode, nil
}

func docker(ctx context.Context, workDir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = workDir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(string(out))
		}
		if msg != "" {
			return fmt.Errorf("%w (%s)", err, msg)
		}
		return err
	}
	return nil
}

func runDockerArgv(ctx context.Context, argv []string) error {
	if len(argv) < 2 {
		return errors.New("localregistry: empty docker argv")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	_, err := cmd.Output()
	if err != nil && stderr.Len() > 0 {
		return fmt.Errorf("%w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return err
}

func imageConfigDigest(ctx context.Context, ref string) (output.Digest, error) {
	out, err := exec.CommandContext(ctx, "docker", "image", "inspect",
		ref, "--format", `{{printf "%s" .Id}}`).Output()
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(string(out))
	if id == "" {
		return "", errors.New("docker inspect returned empty Id")
	}
	id = strings.TrimPrefix(id, "sha256:")
	if id == "" {
		return "", errors.New("docker inspect Id missing sha prefix")
	}
	return output.Digest("sha256:" + id), nil
}

func rmTree(dir string) error {
	if dir == "" {
		return nil
	}
	return os.RemoveAll(dir)
}

// ensureGitScript runs at image-build time and probes the package
// manager to install git when missing. Covers the major Linux
// distributions naoki users run as bases.
const ensureGitScript = `set -e; if command -v git >/dev/null 2>&1; then exit 0; fi; ` +
	`if command -v apk >/dev/null 2>&1; then apk add --no-cache git; ` +
	`elif command -v apt-get >/dev/null 2>&1; then export DEBIAN_FRONTEND=noninteractive; apt-get update -qq && apt-get install -y -qq --no-install-recommends git && rm -rf /var/lib/apt/lists/*; ` +
	`elif command -v dnf >/dev/null 2>&1; then dnf install -y -q git; ` +
	`elif command -v yum >/dev/null 2>&1; then yum install -y -q git; ` +
	`elif command -v zypper >/dev/null 2>&1; then zypper -n install git; ` +
	`elif command -v pacman >/dev/null 2>&1; then pacman -Sy --noconfirm git; ` +
	`else echo "naoki: no supported package manager (apk/apt-get/dnf/yum/zypper/pacman)" >&2; exit 1; fi`

func writeDockerfile(dockerfilePath, contextDir string, img naokifile.Image) error {
	if strings.TrimSpace(img.Base) == "" {
		return errors.New("localregistry Dockerfile: IMAGE.BASE is required")
	}
	var sb strings.Builder
	sb.WriteString("FROM ")
	sb.WriteString(strings.TrimSpace(img.Base))
	sb.WriteString("\n")
	workDirFile := filepath.Join(contextDir, "WORKDIR.naoki")
	if w := strings.TrimSpace(img.Workdir); w != "" {
		sb.WriteString("WORKDIR ")
		sb.WriteString(w)
		sb.WriteString("\n")
		if err := os.WriteFile(workDirFile, []byte(w), 0o644); err != nil {
			return err
		}
	} else {
		sb.WriteString("WORKDIR /\n")
		_ = os.Remove(workDirFile)
	}
	scopes := naokifile.ImageInterpScopes(img.Environment)
	for _, e := range envPairs(img.Environment.Arguments) {
		sb.WriteString("ARG ")
		sb.WriteString(e.key)
		sb.WriteString("=")
		sb.WriteString(e.val)
		sb.WriteString("\n")
	}
	resolvedVars, _ := naokifile.ResolveVariables(img.Environment, nil)
	for _, e := range envPairs(resolvedVars) {
		sb.WriteString("ENV ")
		sb.WriteString(e.key)
		sb.WriteString("=")
		sb.WriteString(e.val)
		sb.WriteString("\n")
	}
	runs, _ := naokifile.FlattenRuns(img.Build, scopes)
	for i, run := range runs {
		line, err := dockerfileRun(contextDir, i, run)
		if err != nil {
			return err
		}
		sb.WriteString(line)
		sb.WriteString("\n")
	}
	// git is a worker-side runtime dependency (rev-parse, diff, push,
	// agentic-loop git tools). Inject it transparently rather than
	// forcing every NAOKIFILE to declare it. Idempotent: short-circuits
	// when the NAOKIFILE already installed it.
	gitLine, err := dockerfileRun(contextDir, len(runs), ensureGitScript)
	if err != nil {
		return err
	}
	sb.WriteString(gitLine)
	sb.WriteString("\n")
	sb.WriteString("LABEL naoki.fp=\"content-hash\"\n")

	if cmd := stringifyCmd(img.Cmd); cmd != "" {
		sb.WriteString("CMD ")
		sb.WriteString(cmd)
		sb.WriteString("\n")
	}

	return os.WriteFile(dockerfilePath, []byte(sb.String()), 0o644)
}

type envKV struct {
	key, val string
}

func envPairs(m map[string]string) []envKV {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]envKV, 0, len(keys))
	for _, k := range keys {
		out = append(out, envKV{k, m[k]})
	}
	return out
}

func workDirFromDockerContext(dir string) string {
	if dir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(dir, "WORKDIR.naoki"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// dockerfileRun renders one BUILD step as a Dockerfile instruction that hands
// /bin/sh the exact bytes the step had, newlines included.
//
// A single-line step is written inline. A multi-line one is written to a file in
// the build context and COPYed in, because there is no way to express it as one
// RUN line that is safe on every builder:
//
//	"\n" → "\n" (literal)   collapses the script and leaves `\n` text in it:
//	                        /bin/sh reads `set -eux\nmkdir …` as one command
//	"\n" → "\\\n"           Docker's continuation, which joins the lines with
//	                        NOTHING: `set -eux` + `mkdir` becomes `set -euxmkdir`
//	"\n" → ";\\\n"          breaks on any line that legitimately ends in `&`,
//	                        and dockerd is started in the background with one
//	RUN <<'EOT' … EOT       correct under BuildKit and SILENTLY EMPTY under the
//	                        legacy builder, which runs `RUN <<'EOT'` as a command
//	                        with an empty heredoc, skips the body and reports
//	                        success. Measured on docker 29: the step vanishes and
//	                        the build passes.
//
// That last one is why this writes a file. A step that does nothing while the
// build goes green is worse than any build error.
//
// stage and production never render a Dockerfile at all: with
// IMAGE_BUILD_IMPL=microvm the node runs each step as `/bin/sh -c "<step>"` inside
// the build VM. This builder is the only one that has to express those steps as
// Dockerfile lines, which is why it is the only one that could ever have dropped
// one.
func dockerfileRun(contextDir string, index int, s string) (string, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "\n") {
		return "RUN " + s, nil
	}
	name := fmt.Sprintf("naoki-step-%d.sh", index)
	if err := os.WriteFile(filepath.Join(contextDir, name), []byte(s+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("localregistry Dockerfile: write %s: %w", name, err)
	}
	// The script is not deleted afterwards, and both halves of that matter.
	//
	// COPY lands it as root:root, and /tmp is sticky in every mainstream base
	// image, so a non-root USER cannot unlink it: `rm -f` suppresses "no such
	// file" but not EPERM, and the RUN fails. Measured on alpine:3.20 with a
	// USER — the step runs, then the build dies on the cleanup.
	//
	// Deleting it would not have hidden anything either. COPY is its own layer,
	// so a later rm only writes a whiteout and the file stays in the published
	// blob. That is the same exposure a single-line step already has, since its
	// text sits in the image history.
	//
	// sh -e is not added: the step says what it wants.
	return fmt.Sprintf("COPY %s /tmp/%s\nRUN sh /tmp/%s", name, name, name), nil
}

func stringifyCmd(cmd []string) string {
	if len(cmd) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("[")
	for i, c := range cmd {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(`"`)
		b.WriteString(strings.ReplaceAll(strings.ReplaceAll(c, `\`, `\\`), `"`, `\"`))
		b.WriteString(`"`)
	}
	b.WriteString("]")
	return b.String()
}
