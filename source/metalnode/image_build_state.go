package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"
)

// Environment values remain in guest tmpfs. Persist only their presence so a
// restored build cannot silently verify without its required environment.
type imageBuildMetadata struct {
	DiskBackend string    `json:"diskBackend,omitempty"`
	HadEnv      bool      `json:"hadEnv,omitempty"`
	BuiltAt     time.Time `json:"builtAt,omitempty"`
	Version     int       `json:"version"`
	Fingerprint string    `json:"fingerprint"`
	Workdir     string    `json:"workdir"`
}

func saveImageBuildMetadata(dir, fp, workdir string) error {
	return saveImageBuildMetadataAt(dir, fp, workdir, time.Now().UTC())
}

func saveImageBuildMetadataAt(dir, fp, workdir string, builtAt time.Time) error {
	return saveImageBuildMetadataRecord(dir, imageBuildMetadata{Version: 1, Fingerprint: fp, Workdir: workdir, BuiltAt: builtAt})
}

func saveImageBuildMetadataRecord(dir string, metadata imageBuildMetadata) error {
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "pending.json")
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (s *server) pendingBuild(fp string) *pendingImageBuild {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pendingBuildLocked(fp)
}

func (s *server) pendingBuildLocked(fp string) *pendingImageBuild {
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
		metadata := imageBuildMetadata{Version: 1, Fingerprint: tag}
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
		if metadata.BuiltAt.IsZero() {
			// Legacy builds receive the original artifact mtime, never a fresh TTL
			// on restart. Persist it before admitting any verify or publish.
			info, err := os.Stat(disk)
			if err != nil {
				return err
			}
			metadata.BuiltAt = info.ModTime().UTC()
			if err := saveImageBuildMetadataRecord(path, metadata); err != nil {
				return err
			}
		}
		if !time.Now().Before(metadata.BuiltAt.Add(pendingBuildTTL())) {
			lock := templateLock(disk)
			if lock.TryLock() {
				unused := !templateInUse(disk)
				var removeErr error
				if unused {
					removeErr = os.RemoveAll(path)
				}
				lock.Unlock()
				if removeErr != nil {
					return removeErr
				}
				if unused {
					continue
				}
			}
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

		if metadata.Workdir == "" {
			metadata.Workdir = config.Config.WorkingDir
		}
		if s.imageBuilds == nil {
			s.imageBuilds = make(map[string]*pendingImageBuild)
		}
		s.imageBuilds[tag] = &pendingImageBuild{diskBackend: metadata.DiskBackend, hadEnv: metadata.HadEnv, builtAt: metadata.BuiltAt, diskBytes: directoryAllocatedBytes(path), fp: metadata.Fingerprint, ext4Path: disk, layoutDir: filepath.Join(path, "layout"), digest: digest.String(), cmd: config.Config.Cmd, workdir: metadata.Workdir, restored: true}
	}
	return nil
}

func restoredBuildStep(step string) string {
	// Execute only inside the workload VM, using the environment delivered to
	// tmpfs for this boot. Retained build disks do not carry boot secrets.
	return fmt.Sprintf("if [ -f /run/naoki/runtime.env ]; then set -a; . /run/naoki/runtime.env; set +a; fi\n%s", step)
}

// Pending disks/layouts remain physical usage even while no VM is running.
// Record allocated blocks; statfs includes these bytes in admission as well.
func directoryAllocatedBytes(dir string) uint64 {
	var total uint64
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type().IsRegular() {
			allocated, err := allocatedFileBytes(path)
			if err != nil {
				return err
			}
			total = addResource(total, allocated)
		}
		return nil
	})
	if err != nil {
		log.Printf("pending image allocation measurement unavailable")
		return 0
	}
	return total
}
