// Package microvm implements [output.ImageBuilder] by booting a microVM from
// IMAGE.BASE on the nknode, running IMAGE.BUILD steps inside the Pod,
// capturing the rootfs to OCI, and pushing from the Node (Lima/OVH).
//
// This is the generalist path: build is the same lifecycle as an environment,
// not a preferential CodeBuild/DinD pipeline.
//
// # Digests (vs CodeBuild/Fargate)
//
// CodeBuild pushes inside Build and returns ECR's manifest digest immediately,
// so Build and Publish share one registry identity.
//
// MicroVM Build returns the node-local Docker Image.Id (config digest) only as
// an in-memory key for Verify/Publish. After push, Publish must persist the
// registry manifest digest (ECR DescribeImages / RepoDigests) — never Image.Id.
// Those two sha256 values are different OCI objects and usually diverge; that is
// expected. Equality is not a failure signal. Reject only when a registry
// digest is missing after push (or when a non-ECR ImageRef still carries the
// build-local Id).
package microvm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

const manifestAccept = "application/vnd.oci.image.index.v1+json, " +
	"application/vnd.docker.distribution.manifest.list.v2+json, " +
	"application/vnd.oci.image.manifest.v1+json, " +
	"application/vnd.docker.distribution.manifest.v2+json"

var _ output.ImageBuilder = (*Builder)(nil)

// Config wires nknode + registry layout.
type Config struct {
	NodeURL string
	// NodeToken authenticates node requests only; empty leaves the header absent.
	NodeToken string
	// RegistryHost is probed by Exists for plain HTTP registries.
	RegistryHost string
	// PushRegistryHost is where the Node pushes (may differ, e.g. host.lima.internal).
	PushRegistryHost string
	// AdvertisedHost is embedded in Publish imageRef (node pull route).
	AdvertisedHost string
	// Repository is the full registry repository path, e.g. "naoki-stage/environments".
	// When empty, falls back to RepositoryPrefix + "/naoki-build".
	Repository       string
	RepositoryPrefix string
	PlainHTTP        bool
	// UseECR enables DescribeImages for Exists (stage ECR requires auth).
	UseECR         bool
	RequestTimeout time.Duration
}

// Builder calls nknode image-build endpoints; Exists hits the registry HTTP API
// or ECR DescribeImages when UseECR is set.
type Builder struct {
	cfg   Config
	http  *http.Client
	ecr   ecrAPI
	mu    sync.Mutex
	byFP  map[string]output.Digest
	byDig map[string]string // digest → fingerprint
}

// New validates cfg.
func New(cfg Config) (*Builder, error) {
	cfg.NodeURL = strings.TrimRight(strings.TrimSpace(cfg.NodeURL), "/")
	if cfg.NodeURL == "" {
		return nil, errors.New("microvm imagebuilder: NodeURL is required")
	}
	cfg.RegistryHost = normalizeHost(cfg.RegistryHost)
	if cfg.RegistryHost == "" {
		return nil, errors.New("microvm imagebuilder: RegistryHost is required")
	}
	cfg.PushRegistryHost = normalizeHost(cfg.PushRegistryHost)
	if cfg.PushRegistryHost == "" {
		cfg.PushRegistryHost = cfg.RegistryHost
	}
	cfg.AdvertisedHost = normalizeHost(cfg.AdvertisedHost)
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 15 * time.Second
	}
	return &Builder{
		cfg:   cfg,
		http:  &http.Client{Timeout: cfg.RequestTimeout},
		byFP:  make(map[string]output.Digest),
		byDig: make(map[string]string),
	}, nil
}

func normalizeHost(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "https://")
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, "/")
}

func (b *Builder) advertisedHost() string {
	if s := b.cfg.AdvertisedHost; s != "" {
		return s
	}
	return b.cfg.PushRegistryHost
}

func (b *Builder) repoPath() string {
	if r := strings.Trim(strings.TrimSpace(b.cfg.Repository), "/"); r != "" {
		return r
	}
	p := strings.Trim(strings.TrimSpace(b.cfg.RepositoryPrefix), "/")
	if p == "" {
		p = "naoki"
	}
	return p + "/naoki-build"
}

// fingerprintTag returns the registry tag (naoki-<hex>), matching CodeBuild.
func fingerprintTag(fp string) (string, error) {
	fp = strings.TrimSpace(fp)
	fp = strings.TrimPrefix(strings.ToLower(fp), "sha256:")
	if len(fp) != 64 {
		return "", fmt.Errorf("microvm imagebuilder: fingerprint hex must be 64 chars, got %d", len(fp))
	}
	for _, r := range fp {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
		default:
			return "", errors.New("microvm imagebuilder: fingerprint must be lowercase hex")
		}
	}
	return "naoki-" + fp, nil
}

// fingerprintPath is the nknode path key (full sha256:… or hex).
func fingerprintPath(fp string) string {
	return strings.TrimSpace(fp)
}

func (b *Builder) scheme() string {
	if b.cfg.PlainHTTP {
		return "http://"
	}
	return "https://"
}

func (b *Builder) manifestURL(host, tag string) string {
	return fmt.Sprintf("%s%s/v2/%s/manifests/%s", b.scheme(), host, b.repoPath(), tag)
}

// Exists reports whether the registry already has this fingerprint tag.
func (b *Builder) Exists(ctx context.Context, fingerprint string) (output.Digest, string, bool, error) {
	if b.cfg.UseECR {
		return b.existsECR(ctx, fingerprint)
	}
	tag, err := fingerprintTag(fingerprint)
	if err != nil {
		return "", "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, b.manifestURL(b.cfg.RegistryHost, tag), nil)
	if err != nil {
		return "", "", false, err
	}
	req.Header.Set("Accept", manifestAccept)
	client := &http.Client{Timeout: 15 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return "", "", false, fmt.Errorf("microvm imagebuilder exists: %w: %w", err, output.ErrInfrastructure)
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return "", "", false, nil
	default:
		return "", "", false, fmt.Errorf("microvm imagebuilder exists: registry %s: %w", res.Status, output.ErrInfrastructure)
	}
	dgst := strings.TrimSpace(res.Header.Get("Docker-Content-Digest"))
	if dgst == "" || !strings.HasPrefix(dgst, "sha256:") {
		r2, err := http.NewRequestWithContext(ctx, http.MethodGet, b.manifestURL(b.cfg.RegistryHost, tag), nil)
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
			return "", "", false, errors.New("microvm imagebuilder exists: missing Docker-Content-Digest")
		}
	}
	imgRef := fmt.Sprintf("%s/%s@%s", b.advertisedHost(), b.repoPath(), dgst)
	return output.Digest(dgst), imgRef, true, nil
}

// Build boots IMAGE.BASE as a microVM, runs BUILD steps in-guest, captures rootfs.
func (b *Builder) Build(ctx context.Context, img naokifile.Image, fingerprint string) (output.Digest, error) {
	if _, err := fingerprintTag(fingerprint); err != nil {
		return "", err
	}
	if strings.TrimSpace(img.Base) == "" {
		return "", errors.New("microvm imagebuilder build: IMAGE.BASE is required")
	}
	scopes := naokifile.ImageInterpScopes(img.Environment)
	runs, _ := naokifile.FlattenRuns(img.Build, scopes)
	envMap := map[string]string{}
	resolved, _ := naokifile.ResolveVariables(img.Environment, nil)
	for k, v := range resolved {
		envMap[k] = v
	}
	for k, v := range img.Environment.Arguments {
		if _, ok := envMap[k]; !ok {
			envMap[k] = v
		}
	}

	body := map[string]any{
		"base":    strings.TrimSpace(img.Base),
		"workdir": strings.TrimSpace(img.Workdir),
		"env":     envMap,
		"steps":   runs,
	}
	if len(img.Cmd) > 0 {
		body["cmd"] = img.Cmd
	}
	var resp struct {
		Digest string `json:"digest"`
		Error  string `json:"error"`
	}
	if err := b.postJSON(ctx, "/v1/image-builds/"+url.PathEscape(fingerprint)+"/build", body, 35*time.Minute, &resp); err != nil {
		return "", fmt.Errorf("microvm imagebuilder build: %w", err)
	}
	if resp.Digest == "" {
		return "", errors.New("microvm imagebuilder build: empty digest")
	}
	d := output.Digest(resp.Digest)
	b.mu.Lock()
	b.byFP[fingerprint] = d
	b.byDig[string(d)] = fingerprint
	b.mu.Unlock()
	return d, nil
}

// Verify runs VERIFY steps against the pending Node-local image.
func (b *Builder) Verify(ctx context.Context, d output.Digest, script naokifile.Script) error {
	b.mu.Lock()
	fp := b.byDig[string(d)]
	b.mu.Unlock()
	if fp == "" {
		return errors.New("microvm imagebuilder verify: no pending build for digest — call Build first")
	}
	runs, _ := naokifile.FlattenRuns(script, nil)
	if len(runs) == 0 {
		return nil
	}
	body := map[string]any{"steps": runs}
	var resp struct {
		Status string `json:"status"`
		Error  string `json:"error"`
	}
	if err := b.postJSON(ctx, "/v1/image-builds/"+url.PathEscape(fp)+"/verify", body, 20*time.Minute, &resp); err != nil {
		return fmt.Errorf("microvm imagebuilder verify: %w", err)
	}
	return nil
}

// Publish pushes the pending Node image to the configured registry.
func (b *Builder) Publish(ctx context.Context, d output.Digest, fingerprint, tag string) (string, error) {
	_ = tag
	tagSuffix, err := fingerprintTag(fingerprint)
	if err != nil {
		return "", err
	}
	body := map[string]any{
		"registryHost":   b.cfg.PushRegistryHost,
		"advertisedHost": b.advertisedHost(),
		"repository":     b.repoPath(),
		"tag":            tagSuffix,
	}
	var resp struct {
		ImageRef string `json:"imageRef"`
		Digest   string `json:"digest"`
		Error    string `json:"error"`
	}
	if err := b.postJSON(ctx, "/v1/image-builds/"+url.PathEscape(fingerprint)+"/publish", body, 25*time.Minute, &resp); err != nil {
		return "", fmt.Errorf("microvm imagebuilder publish: %w", err)
	}
	if resp.ImageRef == "" {
		return "", errors.New("microvm imagebuilder publish: empty imageRef")
	}

	imageRef := resp.ImageRef
	// Prefer the registry manifest digest. d is Build()'s local Image.Id key only —
	// do not treat ed == d as an error (see package doc).
	if b.cfg.UseECR {
		ed, eref, found, err := b.existsECR(ctx, fingerprint)
		if err != nil {
			return "", fmt.Errorf("microvm imagebuilder publish: ecr confirm: %w", err)
		}
		if !found || eref == "" || ed == "" {
			return "", errors.New("microvm imagebuilder publish: ecr tag missing after push")
		}
		imageRef = eref
	} else {
		dig := digestFromImageRef(imageRef)
		if dig == "" {
			return "", errors.New("microvm imagebuilder publish: node returned a ref with no digest")
		}
		// Confirm with the registry instead of inferring from d.
		//
		// The old test was `dig == string(d)` — read the digest as a fallback to
		// the build-local Image.Id whenever the two matched. On a daemon backed by
		// the containerd image store they match by construction: there the image
		// Id IS the manifest digest, not the config digest, so a correct answer
		// was refused. Measured on docker 29 with the containerd snapshotter, and
		// it contradicted this function's own comment two lines up.
		//
		// A HEAD against the tag settles it: either the registry serves that
		// manifest or the push did not land, and that is the question the guard
		// was reaching for.
		ed, _, found, err := b.Exists(ctx, fingerprint)
		if err != nil {
			return "", fmt.Errorf("microvm imagebuilder publish: registry confirm: %w", err)
		}
		if !found || string(ed) != dig {
			return "", fmt.Errorf(
				"microvm imagebuilder publish: registry does not serve %s after push (found=%v, registry digest %q)",
				dig, found, ed)
		}
	}

	b.mu.Lock()
	delete(b.byFP, fingerprint)
	delete(b.byDig, string(d))
	b.mu.Unlock()
	return imageRef, nil
}

func digestFromImageRef(imageRef string) string {
	i := strings.LastIndex(strings.TrimSpace(imageRef), "@")
	if i < 0 {
		return ""
	}
	d := strings.TrimSpace(imageRef[i+1:])
	if !strings.HasPrefix(d, "sha256:") || len(d) != len("sha256:")+64 {
		return ""
	}
	return d
}

func (b *Builder) postJSON(ctx context.Context, path string, body any, timeout time.Duration, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.cfg.NodeURL+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if b.cfg.NodeToken != "" {
		req.Header.Set("Authorization", "Bearer "+b.cfg.NodeToken)
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: %v", output.ErrRuntimeUnavailable, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		msg := strings.TrimSpace(string(payload))
		if msg == "" {
			msg = resp.Status
		}
		// Try decode {"error":"..."}
		var er struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(payload, &er) == nil && er.Error != "" {
			msg = er.Error
		}
		return fmt.Errorf("nknode HTTP %d: %s", resp.StatusCode, msg)
	}
	if out != nil && len(payload) > 0 {
		if err := json.Unmarshal(payload, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}
