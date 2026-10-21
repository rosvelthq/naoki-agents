package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

// No environment values: those already live in the private ext4. New metadata
// records the workdir omitted by the legacy export's OCI config.
type imageBuildMetadata struct {
	Version     int    `json:"version"`
	Fingerprint string `json:"fingerprint"`
	Workdir     string `json:"workdir"`
}

func saveImageBuildMetadata(dir, fp, workdir string) error {
	raw, err := json.Marshal(imageBuildMetadata{1, fp, workdir})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "pending.json"), raw, 0o600)
}

func (s *server) pendingBuild(fp string) *pendingImageBuild {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.imageBuilds[fp]; p != nil {
		return p
	}
	tag, err := fingerprintTag(fp)
	if err != nil {
		return nil
	}
	if p := s.imageBuilds[tag]; p != nil {
		return p
	}
	return s.imageBuilds["sha256:"+tag]
}

func (s *server) restoreImageBuilds() error {
	dir := filepath.Join(dataDir, "image-builds")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		tag, err := fingerprintTag(entry.Name())
		if err != nil || !entry.IsDir() || tag != entry.Name() {
			continue
		}
		path := filepath.Join(dir, tag)
		disk := filepath.Join(path, "template.ext4")
		if info, err := os.Lstat(disk); err != nil || !info.Mode().IsRegular() {
			continue
		}
		img, err := singleOCILayoutImage(filepath.Join(path, "layout"))
		if err != nil {
			log.Printf("pending image %s: %v", tag, err)
			continue
		}
		digest, err := img.ConfigName()
		if err != nil {
			continue
		}
		config, err := img.ConfigFile()
		if err != nil {
			continue
		}
		metadata := imageBuildMetadata{1, tag, config.Config.WorkingDir}
		raw, err := os.ReadFile(filepath.Join(path, "pending.json"))
		if err == nil {
			if len(raw) > int(diskMaxMetadata) || json.Unmarshal(raw, &metadata) != nil || metadata.Version != 1 {
				log.Printf("pending image %s: invalid metadata", tag)
				continue
			}
			key, err := fingerprintTag(metadata.Fingerprint)
			if err != nil || key != tag {
				continue
			}
		} else if !os.IsNotExist(err) {
			return err
		} else {
			log.Printf("pending image %s: legacy build restored; verify should supply workdir", tag)
		}
		s.imageBuilds[metadata.Fingerprint] = &pendingImageBuild{fp: metadata.Fingerprint, ext4Path: disk, layoutDir: filepath.Join(path, "layout"), digest: digest.String(), cmd: config.Config.Cmd, workdir: metadata.Workdir, restored: true}
	}
	return nil
}

func restoredBuildStep(step string) string {
	// Execute only inside the workload VM. Reuse the disk's boot environment after
	// daemon restart without exposing those variables to state.json or the host.
	return fmt.Sprintf("if [ -f /usr/local/lib/naoki/runtime.env ]; then set -a; . /usr/local/lib/naoki/runtime.env; set +a; fi\n%s", step)
}
