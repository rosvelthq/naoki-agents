package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// pendingArtifactLease owns one fingerprint's photo through rebuild/install
// (OWN-06). Verify/publish and direct/overlay boots read the same templateLock;
// retirement only tries its exclusive side while holding s.mu.
type pendingArtifactLease struct{ lock *sync.RWMutex }

// A verify operation may lend its already acquired reader to its child boots,
// even if a concurrent publish has since retired the photo for new readers.
type pendingArtifactReaderKey struct{}

func pendingBuildTTL() time.Duration {
	ttl, err := time.ParseDuration(os.Getenv("NAOKI_NODE_PENDING_BUILD_TTL"))
	if err != nil || ttl <= 0 {
		return 6 * time.Hour
	}
	return ttl
}

func (s *server) expireImageBuildsLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.expireImageBuilds(now)
		}
	}
}

func (s *server) expireImageBuilds(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.imageBuilds {
		if p.active == 0 && (p.retired || !now.Before(p.builtAt.Add(pendingBuildTTL()))) {
			s.removeImageBuildLocked(p)
		}
	}
}

// Removal and acquiring a verify/publish reference use the same lock. Holding
// it across removal also prevents deleting a replacement with the same tag.
func (s *server) removeImageBuildLocked(p *pendingImageBuild) {
	// OWN-06: retire only under the photo's exclusive lease. TryLock preserves
	// boot's templateLock -> s.mu order; a busy reader defers retirement.
	p.retired = true
	lock := templateLock(p.ext4Path)
	if !lock.TryLock() {
		return
	}
	defer lock.Unlock()
	if p.active > 0 || templateInUse(p.ext4Path) {
		p.retired = true
		return
	}
	if p.ext4Path != "" {
		if err := os.RemoveAll(filepath.Dir(p.ext4Path)); err != nil {
			log.Printf("pending image cleanup failed: %v", err)
			p.retired = true
			return
		}
	}
	for key, entry := range s.imageBuilds {
		if entry == p {
			delete(s.imageBuilds, key)
		}
	}
}

func (s *server) acquirePendingBuild(fp string) *pendingImageBuild {
	s.mu.Lock()
	defer s.mu.Unlock()
	tag, err := fingerprintTag(fp)
	if err != nil || s.building[tag] != nil {
		return nil
	}
	p := s.pendingBuildLocked(fp)
	if p == nil || p.retired {
		return nil
	}
	if p.active == 0 && !time.Now().Before(p.builtAt.Add(pendingBuildTTL())) {
		s.removeImageBuildLocked(p)
		return nil
	}
	lock := templateLock(p.ext4Path)
	if !lock.TryRLock() {
		return nil
	}
	p.active++
	return p
}

func (s *server) releasePendingBuild(p *pendingImageBuild, published bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	templateLock(p.ext4Path).RUnlock()
	p.active--
	p.retired = p.retired || published
	if p.active == 0 && (p.retired || !time.Now().Before(p.builtAt.Add(pendingBuildTTL()))) {
		s.removeImageBuildLocked(p)
	}
}

func (s *server) startImageBuild(tag string) error {
	var err error
	tag, err = fingerprintTag(tag)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pendingBuildLocked(tag)
	if s.building[tag] != nil || (p != nil && (p.active > 0 || templateInUse(p.ext4Path))) {
		return exhausted("image build in use")
	}
	if s.building == nil {
		s.building = make(map[string]*pendingArtifactLease)
	}
	path := filepath.Join(dataDir, "image-builds", tag, "template.ext4")
	if p != nil {
		path = p.ext4Path
	}
	lock := templateLock(path)
	if !lock.TryLock() {
		return exhausted("image build in use")
	}
	if templateInUse(path) {
		lock.Unlock()
		return exhausted("image build in use")
	}
	s.building[tag] = &pendingArtifactLease{lock: lock}
	return nil
}

func (s *server) finishImageBuild(tag string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tag, _ = fingerprintTag(tag)
	if lease := s.building[tag]; lease != nil {
		lease.lock.Unlock()
	}
	delete(s.building, tag)
}

// Called under a template read lease, before retaining a direct/overlay boot.
func (s *server) pendingTemplateReadable(ctx context.Context, path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.imageBuilds {
		if filepath.Clean(p.ext4Path) == filepath.Clean(path) && p.retired {
			if ctx.Value(pendingArtifactReaderKey{}) == p && p.active > 0 {
				return nil
			}
			return exhausted("image build retired")
		}
	}
	return nil
}

// Caller holds s.mu and startImageBuild's exclusive per-fingerprint lease.
// Recheck retained readers at the actual replacement, not just build admission.
func (s *server) installPendingBuildLocked(tag, stagingDir, finalDir string) error {
	if s.building[tag] == nil {
		return exhausted("image build lease required")
	}
	old := s.pendingBuildLocked(tag)
	if old != nil && (old.active > 0 || templateInUse(old.ext4Path)) {
		return exhausted("image build in use")
	}
	if err := os.RemoveAll(finalDir); err != nil {
		return fmt.Errorf("replace image build: %w", err)
	}
	if err := os.Rename(stagingDir, finalDir); err != nil {
		return fmt.Errorf("install image build: %w", err)
	}
	if old != nil {
		for key, entry := range s.imageBuilds {
			if entry == old {
				delete(s.imageBuilds, key)
			}
		}
	}
	return nil
}
