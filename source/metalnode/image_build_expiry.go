package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"
)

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
	if err != nil || s.building[tag] {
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
	p.active++
	return p
}

func (s *server) releasePendingBuild(p *pendingImageBuild, published bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.active--
	p.retired = p.retired || published
	if p.active == 0 && (p.retired || !time.Now().Before(p.builtAt.Add(pendingBuildTTL()))) {
		s.removeImageBuildLocked(p)
	}
}

func (s *server) startImageBuild(tag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pendingBuildLocked(tag)
	if s.building[tag] || (p != nil && (p.active > 0 || templateInUse(p.ext4Path))) {
		return exhausted("image build in use")
	}
	if s.building == nil {
		s.building = make(map[string]bool)
	}
	s.building[tag] = true
	return nil
}

func (s *server) finishImageBuild(tag string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.building, tag)
}
