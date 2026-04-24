package kata

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"naokiagents/service/core/ports/output"
)

// requireCgroupsV2 returns nil when the process is in a cgroups v2 unified
// hierarchy (see /proc/self/cgroup "0::" prefix). On non-Linux hosts this is a
// no-op: callers often dial a remote Linux containerd (e.g. forwarded socket).
func requireCgroupsV2() error {
	if runtime.GOOS != "linux" {
		return nil
	}
	b, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return fmt.Errorf("%w: read /proc/self/cgroup: %v", output.ErrRuntimeUnavailable, err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if strings.HasPrefix(line, "0::") {
			return nil
		}
	}
	return fmt.Errorf("%w: cgroups v2 unified hierarchy required (expected 0:: entry in /proc/self/cgroup)", output.ErrRuntimeUnavailable)
}
