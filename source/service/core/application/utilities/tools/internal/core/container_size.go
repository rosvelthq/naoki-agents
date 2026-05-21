package core

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"naokiagents/service/core/ports/output"
)

// ContainerPathBytes returns the byte size of one file in the container.
func ContainerPathBytes(ctx context.Context, rt output.ContainerRuntime, containerID, absPath string) (int64, error) {
	res, err := rt.Exec(ctx, containerID, []string{"wc", "-c", absPath}, WorkspacePath)
	if err != nil {
		return 0, fmt.Errorf("wc -c: %w", err)
	}
	if res.ExitCode != 0 {
		return 0, fmt.Errorf("wc -c exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return parseSizeField(res.Stdout)
}

// ContainerTreeBytes returns the total byte size of a file or directory tree.
func ContainerTreeBytes(ctx context.Context, rt output.ContainerRuntime, containerID, absPath string) (int64, error) {
	res, err := rt.Exec(ctx, containerID, []string{"du", "-sb", absPath}, WorkspacePath)
	if err != nil {
		return 0, fmt.Errorf("du -sb: %w", err)
	}
	if res.ExitCode != 0 {
		return 0, fmt.Errorf("du -sb exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return parseSizeField(res.Stdout)
}

func parseSizeField(stdout string) (int64, error) {
	fields := strings.Fields(strings.TrimSpace(stdout))
	if len(fields) == 0 {
		return 0, fmt.Errorf("empty size output")
	}
	n, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse size %q: %w", fields[0], err)
	}
	return n, nil
}
