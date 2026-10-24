package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"naokiagents/services/ecosystem"
)

const (
	defaultWorkspaceMount = "/workspace"
	defaultEphemeralMB    = 2048
)

// resolveEphemeralMounts returns writable ephemeral mounts for this VM.
// Naoki always needs an empty /workspace volume (Docker anonymous volume
// equivalent). Callers may send more; /workspace is ensured if missing.
func resolveEphemeralMounts(in []ecosystem.WireMount) []ecosystem.WireMount {
	out := make([]ecosystem.WireMount, 0, len(in)+1)
	seen := map[string]bool{}
	for _, m := range in {
		path := strings.TrimSpace(m.Path)
		if path == "" || !m.Ephemeral || m.ReadOnly {
			continue
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, ecosystem.WireMount{Path: path, Ephemeral: true})
	}
	if !seen[defaultWorkspaceMount] {
		out = append([]ecosystem.WireMount{{Path: defaultWorkspaceMount, Ephemeral: true}}, out...)
	}
	return out
}

func ephemeralSizeMB() int {
	if v := strings.TrimSpace(os.Getenv("NAOKI_EPHEMERAL_MOUNT_SIZE_MB")); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil && n > 0 {
			return n
		}
	}
	return defaultEphemeralMB
}

// createEmptyExt4 builds a blank ext4 image used as an ephemeral Pod volume.
func createEmptyExt4(path string, sizeMB int) error {
	if diskHelperEnabled() {
		return diskEmptyRootfs(path, sizeMB)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	_ = os.Remove(path)
	if sizeMB <= 0 {
		sizeMB = defaultEphemeralMB
	}
	cmd := diskCommand("truncate", "-s", fmt.Sprintf("%dM", sizeMB), path)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("truncate: %w: %s", err, out)
	}
	cmd = diskCommand("mkfs.ext4", "-F", "-q", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("mkfs.ext4: %w: %s", err, out)
	}
	return nil
}

// mountEphemeralInPod attaches /dev/vdX (index 1+) over mount paths so image
// seed content under those paths is hidden — same contract as Docker volumes.
func mountEphemeralInPod(ctx context.Context, v *vm, mounts []ecosystem.WireMount) error {
	if v.diskBackend == guestDisksBackend {
		return nil
	}
	for i, m := range mounts {
		dev := fmt.Sprintf("/dev/vd%c", 'b'+i) // vdb, vdc, …
		script := fmt.Sprintf(
			`set -e
mkdir -p %q
if mountpoint -q %q 2>/dev/null; then exit 0; fi
# Wait briefly for virtio block to appear.
for _ in 1 2 3 4 5 6 7 8 9 10; do
  [ -b %q ] && break
  sleep 0.2
done
[ -b %q ] || { echo "missing block device %s" >&2; exit 1; }
if [ -x /usr/local/lib/naoki/mount-ext4 ]; then
  /usr/local/lib/naoki/mount-ext4 %q %q
elif command -v mount >/dev/null 2>&1; then
  mount -t ext4 %q %q
else
  echo "no mount helper in image (need util-linux mount or naoki mount-ext4)" >&2
  exit 127
fi
# Fresh ext4 has lost+found; git clone into the mount path requires empty dir.
rm -rf %q/lost+found
`,
			m.Path, m.Path, dev, dev, dev, dev, m.Path, dev, m.Path, m.Path,
		)
		res, err := podExec(ctx, v, ecosystem.WirePodExecRequest{
			Argv:           []string{"/bin/sh", "-c", script},
			TimeoutSeconds: 60,
		})
		if err != nil {
			return fmt.Errorf("mount %s on %s: %w", dev, m.Path, err)
		}
		if res.ExitCode != 0 {
			return fmt.Errorf("mount %s on %s exit %d: %s",
				dev, m.Path, res.ExitCode, strings.TrimSpace(res.Stderr+res.Stdout))
		}
	}
	return nil
}
