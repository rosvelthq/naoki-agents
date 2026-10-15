package core

import (
	"context"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"naokiagents/service/core/application/unit"
)

// maxShellPayload is the largest raw payload encoded into a single sh -c
// invocation (base64 expands ~4/3; stay under typical ARG_MAX).
const maxShellPayload = 48 * 1024

// EnvPathBytes returns the byte size of one file in the environment.
func EnvPathBytes(ctx context.Context, env unit.Executor, absPath string) (int64, error) {
	res, err := env.Exec(ctx, []string{"wc", "-c", absPath}, WorkspacePath)
	if err != nil {
		return 0, fmt.Errorf("wc -c: %w", err)
	}
	if res.ExitCode != 0 {
		return 0, fmt.Errorf("wc -c exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return parseSizeField(res.Stdout)
}

// EnvTreeBytes returns the total byte size of a file or directory tree.
func EnvTreeBytes(ctx context.Context, env unit.Executor, absPath string) (int64, error) {
	res, err := env.Exec(ctx, []string{"du", "-sb", absPath}, WorkspacePath)
	if err != nil {
		return 0, fmt.Errorf("du -sb: %w", err)
	}
	if res.ExitCode != 0 {
		return 0, fmt.Errorf("du -sb exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return parseSizeField(res.Stdout)
}

// EnvReadFile reads a file from the environment via cat.
func EnvReadFile(ctx context.Context, env unit.Executor, absPath string) ([]byte, error) {
	res, err := env.Exec(ctx, []string{"cat", absPath}, WorkspacePath)
	if err != nil {
		return nil, fmt.Errorf("cat: %w", err)
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("cat exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return []byte(res.Stdout), nil
}

// EnvWriteFile writes content to absPath using base64 decode inside the environment.
func EnvWriteFile(ctx context.Context, env unit.Executor, absPath, content string) error {
	return EnvWriteBytes(ctx, env, absPath, []byte(content))
}

// EnvWriteBytes writes raw bytes to absPath, chunking when the payload is large.
func EnvWriteBytes(ctx context.Context, env unit.Executor, absPath string, data []byte) error {
	res, err := env.Exec(ctx, []string{"mkdir", "-p", filepath.Dir(absPath)}, WorkspacePath)
	if err != nil {
		return fmt.Errorf("create parent directories: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("create parent directories exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	if len(data) <= maxShellPayload {
		return envWriteChunk(ctx, env, absPath, data, true)
	}
	if err := envWriteChunk(ctx, env, absPath, data[:0], true); err != nil {
		return err
	}
	for off := 0; off < len(data); off += maxShellPayload {
		end := off + maxShellPayload
		if end > len(data) {
			end = len(data)
		}
		if err := envWriteChunk(ctx, env, absPath, data[off:end], false); err != nil {
			return err
		}
	}
	return nil
}

func envWriteChunk(ctx context.Context, env unit.Executor, absPath string, chunk []byte, truncate bool) error {
	enc := base64.StdEncoding.EncodeToString(chunk)
	var script string
	if truncate {
		script = fmt.Sprintf("printf '%%s' '%s' | base64 -d > '%s'", enc, shellSingleQuote(absPath))
	} else {
		script = fmt.Sprintf("printf '%%s' '%s' | base64 -d >> '%s'", enc, shellSingleQuote(absPath))
	}
	res, err := env.Exec(ctx, []string{"sh", "-c", script}, WorkspacePath)
	if err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("write file exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

// EnvWriteTemp stages content at absPath (under workspace) for one-shot use.
func EnvWriteTemp(ctx context.Context, env unit.Executor, absPath, content string) error {
	return EnvWriteFile(ctx, env, absPath, content)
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

func shellSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", "'\\''")
}
