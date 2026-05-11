// Package ecs is an [output.ImageBuilder] adapter aligned with the ECS
// runtime pivot. The actual build engine (CodeBuild / Kaniko-on-Fargate
// / a registry build API) is deferred to a follow-up: this package
// intentionally avoids any local Docker coupling.
//
// v1 is a deterministic in-memory shell so the worker pipeline can land
// and be exercised end-to-end. The Build/Verify/Publish methods record
// state in a process-local cache; Exists consults that cache. Replacing
// the cache with a real registry/CodeBuild client is a focused diff.
//
// Spec: .context/plan/IP-184/09-agentic-repo-evaluation-worker.md.
package ecs

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

var _ output.ImageBuilder = (*Builder)(nil)

type cachedEntry struct {
	digest   output.Digest
	imageRef string
}

// Builder is the in-memory ECS-aligned [output.ImageBuilder] shell.
//
// Concurrency: safe for use from multiple goroutines.
type Builder struct {
	mu      sync.RWMutex
	known   map[string]cachedEntry   // fingerprint ← Publish
	pending map[string]output.Digest // fingerprint → digest, populated by Build (pre-publish)
}

// NewBuilder returns an empty Builder. No external dependencies — the
// real ECS adapter will take an AWS config / S3 client / CodeBuild
// project name here.
func NewBuilder() *Builder {
	return &Builder{
		known:   map[string]cachedEntry{},
		pending: map[string]output.Digest{},
	}
}

func (b *Builder) Exists(_ context.Context, fingerprint string) (output.Digest, string, bool, error) {
	if fingerprint == "" {
		return "", "", false, errors.New("fingerprint is required")
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	ent, ok := b.known[fingerprint]
	if !ok {
		return "", "", false, nil
	}
	return ent.digest, ent.imageRef, true, nil
}

func (b *Builder) Build(_ context.Context, _ naokifile.Image, fingerprint string) (output.Digest, error) {
	if fingerprint == "" {
		return "", errors.New("fingerprint is required")
	}
	d := digestFromFingerprint(fingerprint)
	b.mu.Lock()
	b.pending[fingerprint] = d
	b.mu.Unlock()
	return d, nil
}

func (b *Builder) Verify(_ context.Context, d output.Digest, _ []naokifile.Step) error {
	if d == "" {
		return errors.New("digest is required")
	}
	return nil
}

func (b *Builder) Publish(_ context.Context, d output.Digest, fingerprint string, _ string) (string, error) {
	if d == "" || fingerprint == "" {
		return "", errors.New("digest and fingerprint are required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// In-memory stub — real backends return registry@digest after push.
	ref := ""
	b.known[fingerprint] = cachedEntry{digest: d, imageRef: ref}
	delete(b.pending, fingerprint)
	return ref, nil
}

// digestFromFingerprint produces a stable, well-formed OCI digest from
// a fingerprint string. Real backends return the registry-reported
// digest; this stub computes one so callers can roundtrip through the
// interface deterministically.
func digestFromFingerprint(fp string) output.Digest {
	sum := sha256.Sum256([]byte("naoki-stub:" + fp))
	return output.Digest(fmt.Sprintf("sha256:%x", sum))
}
