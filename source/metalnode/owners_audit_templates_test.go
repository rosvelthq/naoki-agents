package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ownersPending(t *testing.T) (*server, *pendingImageBuild) {
	t.Helper()
	ownersSandbox(t)
	tag := strings.Repeat("a", 64)
	path := filepath.Join(dataDir, "image-builds", tag, "template.ext4")
	ownersWrite(t, path, "immutable photo")
	p := &pendingImageBuild{fp: tag, ext4Path: path, builtAt: time.Now()}
	s := limitsServer()
	s.imageBuilds[tag] = p
	return s, p
}

func TestOwnersPendingExpiryIgnoresTemplateReader(t *testing.T) {
	s, p := ownersPending(t)
	// bootEnv's RootfsTemplate path has acquired RLock but has not yet called
	// retainTemplate. The API accepts this path without acquirePendingBuild.
	lock := templateLock(p.ext4Path)
	lock.RLock()
	defer lock.RUnlock()
	s.expireImageBuilds(p.builtAt.Add(pendingBuildTTL()))
	if _, err := os.Stat(p.ext4Path); os.IsNotExist(err) {
		t.Fatal("OWN-06: expiry deleted the pending photo while a template boot held its read lock")
	} else if err != nil {
		t.Fatal(err)
	}
}

func TestOwnersPendingRebuildAllowsLateTemplateLease(t *testing.T) {
	s, p := ownersPending(t)
	if err := s.startImageBuild(p.fp); err != nil {
		t.Fatal(err)
	}
	defer s.finishImageBuild(p.fp)
	// A direct template boot ignores building[tag]. It can obtain a lease
	// after the only in-use check and before materialize replaces finalDir.
	lock := templateLock(p.ext4Path)
	if !lock.TryRLock() {
		t.Log("rebuild excludes a new template reader")
		return
	}
	retainTemplate(p.ext4Path)
	lock.RUnlock()
	defer releaseTemplate(p.ext4Path)
	if templateInUse(p.ext4Path) {
		t.Fatal("OWN-06: rebuild owns building[tag] while a new direct template boot owns the same photo; final replacement does not recheck that lease")
	}
}

func TestOwnersPendingVerifyPublishExpiryHolds(t *testing.T) {
	s, p := ownersPending(t)
	a, b := s.acquirePendingBuild(p.fp), s.acquirePendingBuild("sha256:"+p.fp)
	if a != p || b != p {
		t.Fatal("fingerprint aliases did not acquire the same pending build")
	}
	s.expireImageBuilds(p.builtAt.Add(pendingBuildTTL()))
	if err := s.startImageBuild(p.fp); err == nil {
		t.Fatal("rebuild admitted while readers were active")
	}
	s.releasePendingBuild(a, true)
	if _, err := os.Stat(p.ext4Path); err != nil {
		t.Fatal("publish removed a photo still in verification", err)
	}
	s.releasePendingBuild(b, false)
	if _, err := os.Stat(p.ext4Path); !os.IsNotExist(err) {
		t.Fatal("retired build survived its final reader", err)
	}
	t.Log("holds: verify/publish aliases, expiry, retirement, and rebuild exclusion share s.mu and active references")
}

func TestOwnersTemplateEvictionLeaseHolds(t *testing.T) {
	ownersSandbox(t)
	t.Setenv("NAOKI_ROOTFS_TEMPLATE_MAX_COUNT", "1")
	busy, keep := filepath.Join(templatesDir(), "busy.ext4"), filepath.Join(templatesDir(), "keep.ext4")
	ownersWrite(t, busy, "busy")
	ownersWrite(t, keep, "keep")
	lock := templateLock(busy)
	lock.RLock()
	if err := enforceTemplateCacheBudget(keep); err != nil {
		lock.RUnlock()
		t.Fatal(err)
	}
	retainTemplate(busy)
	lock.RUnlock()
	defer releaseTemplate(busy)
	touchTemplateLRU(busy)
	if err := enforceTemplateCacheBudget(keep); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(busy); err != nil {
		t.Fatal(err)
	}
	t.Log("holds: template lock covers clone-to-retain handoff; refcount protects the published VM after unlocking, including LRU touches")
}

func TestOwnersPendingInstallRechecksRetainedPhoto(t *testing.T) {
	s, p := ownersPending(t)
	lock := templateLock(p.ext4Path)
	lock.RLock()
	if err := s.startImageBuild(p.fp); err == nil {
		t.Fatal("build admitted while direct boot holds read lease")
	}
	lock.RUnlock()
	if err := s.startImageBuild(p.fp); err != nil {
		t.Fatal(err)
	}
	defer s.finishImageBuild(p.fp)
	staging := filepath.Join(dataDir, "image-builds", ".replacement")
	ownersWrite(t, filepath.Join(staging, "template.ext4"), "replacement photo")
	// Even a retained reference introduced outside the normal handoff must be
	// caught at the install seam before the old directory is removed.
	retainTemplate(p.ext4Path)
	s.mu.Lock()
	err := s.installPendingBuildLocked(p.fp, staging, filepath.Dir(p.ext4Path))
	s.mu.Unlock()
	releaseTemplate(p.ext4Path)
	if err == nil {
		t.Fatal("install ignored retained photo")
	}
	raw, err := os.ReadFile(p.ext4Path)
	if err != nil || string(raw) != "immutable photo" {
		t.Fatalf("old photo=%q err=%v", raw, err)
	}
	s.mu.Lock()
	err = s.installPendingBuildLocked(p.fp, staging, filepath.Dir(p.ext4Path))
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(p.ext4Path)
	if err != nil || string(raw) != "replacement photo" {
		t.Fatalf("installed photo=%q err=%v", raw, err)
	}
}

func TestOwnersPendingRetiredPhotoRejectsNewDirectReaders(t *testing.T) {
	s, p := ownersPending(t)
	lock := templateLock(p.ext4Path)
	lock.RLock()
	retainTemplate(p.ext4Path)
	lock.RUnlock()
	defer releaseTemplate(p.ext4Path)
	s.expireImageBuilds(p.builtAt.Add(pendingBuildTTL()))
	lock.RLock()
	err := s.pendingTemplateReadable(context.Background(), p.ext4Path)
	lock.RUnlock()
	if err == nil {
		t.Fatal("retired photo admitted another direct boot")
	}
	if _, err := os.Stat(p.ext4Path); err != nil {
		t.Fatal("retirement removed retained photo", err)
	}
}

func TestOwnersPendingExistingVerifySurvivesPublication(t *testing.T) {
	s, p := ownersPending(t)
	for range 2 {
		if s.acquirePendingBuild(p.fp) != p {
			t.Fatal("missing reader")
		}
	}
	s.releasePendingBuild(p, true)
	ctx := context.WithValue(context.Background(), pendingArtifactReaderKey{}, p)
	lock := templateLock(p.ext4Path)
	lock.RLock()
	err := s.pendingTemplateReadable(ctx, p.ext4Path)
	lock.RUnlock()
	if err != nil {
		t.Fatal("publication invalidated existing verify lease", err)
	}
	s.releasePendingBuild(p, false)
	if _, err := os.Stat(p.ext4Path); !os.IsNotExist(err) {
		t.Fatal("final reader did not retire photo", err)
	}
}
