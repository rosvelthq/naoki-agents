package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestorePendingBuildsIncludingLegacyAndFingerprintAliases(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })
	for _, legacy := range []bool{true, false} {
		tag := strings.Repeat("a", 64)
		if !legacy {
			tag = strings.Repeat("b", 64)
		}
		dir := filepath.Join(dataDir, "image-builds", tag)
		writeTestFile(t, filepath.Join(dir, "template.ext4"), "opaque disk", 0o600)
		if _, err := buildOCIImage(bytes.NewReader(make([]byte, 1024)), filepath.Join(dir, "layout"), []string{"/bin/bash"}); err != nil {
			t.Fatal(err)
		}
		if !legacy {
			if err := saveImageBuildMetadata(dir, "sha256:"+tag, "/workspace"); err != nil {
				t.Fatal(err)
			}
		}
	}
	s := &server{imageBuilds: map[string]*pendingImageBuild{}}
	if err := s.restoreImageBuilds(); err != nil {
		t.Fatal(err)
	}
	if len(s.imageBuilds) != 2 {
		t.Fatalf("restored %d", len(s.imageBuilds))
	}
	for _, char := range []string{"a", "b"} {
		tag := strings.Repeat(char, 64)
		p := s.pendingBuild("sha256:" + tag)
		if p == nil || p != s.pendingBuild(tag) || !p.restored {
			t.Fatal("pending build inaccessible")
		}
		if char == "b" && p.workdir != "/workspace" {
			t.Fatal("workdir lost")
		}
		if p.env != nil {
			t.Fatal("persisted secrets")
		}
		s.purgeImageBuild("sha256:" + tag)
		if s.pendingBuild(tag) != nil {
			t.Fatal("alias still present")
		}
		if _, err := os.Stat(filepath.Dir(p.ext4Path)); !os.IsNotExist(err) {
			t.Fatal("artifacts not purged")
		}
	}
}

func TestRestoredBuildAgentUpgradeIsConfinedAndOffOnly(t *testing.T) {
	t.Setenv("NAOKI_DISK_HELPER", "")
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	agent := filepath.Join(dir, "nkpod")
	writeTestFile(t, agent, "trusted-vsock-agent", 0o755)
	writeTestFile(t, filepath.Join(bin, "mount"), `#!/bin/sh
set -eu
[ "$1" = -t ] && [ "$2" = ext4 ] && [ "$4" = nodev,nosuid,noexec ]
mkdir -p "$6/usr/local/bin" "$6/usr/local/lib/naoki"
printf old-agent >"$6/usr/local/bin/nkpod"
printf preserved >"$6/usr/local/lib/naoki/runtime.env"
`, 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	oldUnmount := umountCmd
	t.Cleanup(func() { umountCmd = oldUnmount })
	unmounted := false
	umountCmd = func(path string) ([]byte, error) {
		unmounted = true
		got, err := os.ReadFile(filepath.Join(path, "usr/local/bin/nkpod"))
		if err != nil || string(got) != "trusted-vsock-agent" {
			t.Fatalf("agent=%q %v", got, err)
		}
		got, err = os.ReadFile(filepath.Join(path, "usr/local/lib/naoki/runtime.env"))
		if err != nil || string(got) != "preserved" {
			t.Fatal("boot environment changed")
		}
		return nil, os.RemoveAll(path)
	}
	if err := upgradeLegacyBuildAgent("verification-clone.ext4", agent); err != nil {
		t.Fatal(err)
	}
	if !unmounted {
		t.Fatal("disk left mounted")
	}
	t.Setenv("NAOKI_DISK_HELPER", "1")
	unmounted = false
	if err := upgradeLegacyBuildAgent("verification-clone.ext4", agent); err == nil {
		t.Fatal("ON used host mount")
	}
	if unmounted {
		t.Fatal("ON reached host mount")
	}
}
