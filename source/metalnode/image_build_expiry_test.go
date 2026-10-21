package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func pendingFixture(t *testing.T, s *server, tag string, builtAt time.Time) *pendingImageBuild {
	t.Helper()
	dir := filepath.Join(dataDir, "image-builds", tag)
	disk := filepath.Join(dir, "template.ext4")
	writeTestFile(t, disk, "disk", 0600)
	p := &pendingImageBuild{fp: tag, ext4Path: disk, layoutDir: filepath.Join(dir, "layout"), builtAt: builtAt, diskBytes: 100}
	s.imageBuilds[tag] = p
	return p
}

func assertBuildRemoved(t *testing.T, s *server, p *pendingImageBuild) {
	t.Helper()
	if s.pendingBuild(p.fp) != nil {
		t.Fatal("pending state retained")
	}
	if _, err := os.Stat(filepath.Dir(p.ext4Path)); !os.IsNotExist(err) {
		t.Fatalf("disks retained: %v", err)
	}
}

func TestPendingBuildExpiryIdleAndInFlight(t *testing.T) {
	isolateLimits(t)
	t.Setenv("NAOKI_NODE_PENDING_BUILD_TTL", "1h")
	for _, operation := range []string{"idle", "verify", "publish"} {
		t.Run(operation, func(t *testing.T) {
			s := limitsServer()
			now := time.Now()
			p := pendingFixture(t, s, strings.Repeat("a", 64), now.Add(-30*time.Minute))
			if operation != "idle" {
				if s.acquirePendingBuild(p.fp) != p {
					t.Fatal("cannot acquire")
				}
				// Cross the deadline while a real verify/publish reference is held.
				p.builtAt = now.Add(-2 * time.Hour)
			}
			s.expireImageBuilds(now.Add(time.Hour))
			if operation == "idle" {
				assertBuildRemoved(t, s, p)
				return
			}
			if s.pendingBuild(p.fp) != p {
				t.Fatal("in-flight operation expired")
			}
			if _, err := os.Stat(p.ext4Path); err != nil {
				t.Fatal(err)
			}
			s.releasePendingBuild(p, false)
			assertBuildRemoved(t, s, p)
		})
	}
}

func TestPendingBuildPublishWaitsForOtherReferences(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	p := pendingFixture(t, s, strings.Repeat("b", 64), time.Now())
	for range 2 {
		if s.acquirePendingBuild("sha256:"+p.fp) != p {
			t.Fatal("alias reference missing")
		}
	}
	s.releasePendingBuild(p, true)
	if s.acquirePendingBuild(p.fp) != nil {
		t.Fatal("published build still admits work")
	}
	if _, err := os.Stat(p.ext4Path); err != nil {
		t.Fatal("published build deleted during verify")
	}
	s.releasePendingBuild(p, false)
	assertBuildRemoved(t, s, p)
}

func TestPendingBuildCannotReplaceInFlightOrBuildTwice(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	tag := strings.Repeat("a", 64)
	p := pendingFixture(t, s, tag, time.Now())
	if s.acquirePendingBuild(tag) != p {
		t.Fatal("acquire")
	}
	if s.startImageBuild(tag) == nil {
		t.Fatal("build replaced active verify")
	}
	s.releasePendingBuild(p, false)
	if err := s.startImageBuild(tag); err != nil {
		t.Fatal(err)
	}
	if s.startImageBuild(tag) == nil {
		t.Fatal("duplicate concurrent build")
	}
	if s.acquirePendingBuild(tag) != nil {
		t.Fatal("verify admitted during rebuild")
	}
	s.finishImageBuild(tag)
	if s.acquirePendingBuild(tag) != p {
		t.Fatal("build busy flag leaked")
	}
	s.releasePendingBuild(p, false)
}

func TestPendingBuildRestoreThenExpire(t *testing.T) {
	isolateLimits(t)
	t.Setenv("NAOKI_NODE_PENDING_BUILD_TTL", "1h")
	now := time.Now().UTC()
	for _, legacy := range []bool{false, true} {
		t.Run(map[bool]string{false: "metadata", true: "legacy"}[legacy], func(t *testing.T) {
			s := limitsServer()
			tag := strings.Repeat("c", 64)
			if legacy {
				tag = strings.Repeat("d", 64)
			}
			p := pendingFixture(t, s, tag, now.Add(-30*time.Minute))
			dir := filepath.Dir(p.ext4Path)
			if _, err := buildOCIImage(bytes.NewReader(make([]byte, 1024)), p.layoutDir, []string{"sh"}); err != nil {
				t.Fatal(err)
			}
			if legacy {
				if err := os.Chtimes(p.ext4Path, p.builtAt, p.builtAt); err != nil {
					t.Fatal(err)
				}
			} else if err := saveImageBuildMetadataAt(dir, tag, "/", p.builtAt); err != nil {
				t.Fatal(err)
			}
			restored := limitsServer()
			if err := restored.restoreImageBuilds(); err != nil {
				t.Fatal(err)
			}
			got := restored.pendingBuild(tag)
			if got == nil || got.builtAt.Sub(p.builtAt).Abs() > time.Millisecond {
				t.Fatal("restart renewed TTL")
			}
			// Legacy migration must persist the old timestamp for subsequent restarts.
			raw, err := os.ReadFile(filepath.Join(dir, "pending.json"))
			if err != nil {
				t.Fatal(err)
			}
			var meta imageBuildMetadata
			if err := json.Unmarshal(raw, &meta); err != nil || meta.BuiltAt.IsZero() {
				t.Fatalf("metadata=%s %v", raw, err)
			}
			restored.expireImageBuilds(now.Add(31 * time.Minute))
			assertBuildRemoved(t, restored, got)
		})
	}
}

func TestPendingBuildRestoreAlreadyExpired(t *testing.T) {
	isolateLimits(t)
	for _, legacy := range []bool{false, true} {
		t.Run(map[bool]string{false: "metadata", true: "legacy"}[legacy], func(t *testing.T) {
			s := limitsServer()
			tag := strings.Repeat("e", 64)
			p := pendingFixture(t, s, tag, time.Now().Add(-7*time.Hour))
			if _, err := buildOCIImage(bytes.NewReader(make([]byte, 1024)), p.layoutDir, nil); err != nil {
				t.Fatal(err)
			}
			if legacy {
				if err := os.Chtimes(p.ext4Path, p.builtAt, p.builtAt); err != nil {
					t.Fatal(err)
				}
			} else if err := saveImageBuildMetadataAt(filepath.Dir(p.ext4Path), tag, "/", p.builtAt); err != nil {
				t.Fatal(err)
			}
			s = limitsServer()
			if err := s.restoreImageBuilds(); err != nil {
				t.Fatal(err)
			}
			assertBuildRemoved(t, s, p)
		})
	}
}

func TestExpiredPendingBuildHandlersAndConcurrentExpiry(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	tag := strings.Repeat("f", 64)
	for _, op := range []string{"verify", "publish"} {
		p := pendingFixture(t, s, tag, time.Now().Add(-7*time.Hour))
		body := `{"steps":[]}`
		if op == "publish" {
			body = `{"registryHost":"registry","repository":"test","tag":"test"}`
		}
		rec := httptest.NewRecorder()
		s.routes().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/image-builds/"+tag+"/"+op, strings.NewReader(body)))
		if rec.Code != 404 {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
		}
		assertBuildRemoved(t, s, p)
	}
	p := pendingFixture(t, s, tag, time.Now())
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if p := s.acquirePendingBuild(tag); p != nil {
				s.expireImageBuilds(time.Now().Add(7 * time.Hour))
				s.releasePendingBuild(p, false)
			}
		}()
	}
	wg.Wait()
	s.expireImageBuilds(time.Now().Add(7 * time.Hour))
	assertBuildRemoved(t, s, p)
}
