package main

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// OWN-12: each legacy agent artifact owns its freshness/build/publish lease.
// Readers see the prior complete file until a unique temporary is renamed.
// ensure-kernel.sh uses the same per-artifact .build.lock convention.
func acquireArtifactBuild(ctx context.Context, dest string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return lockFileUntil(ctx, dest+".build.lock")
}

func artifactTemp(dest string) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(dest), "."+filepath.Base(dest)+"-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	// Go's cached-output copy preserves existing permissions. Deployment agent
	// binaries must remain executable even when building into a private temp.
	if err := os.Chmod(name, 0755); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}
