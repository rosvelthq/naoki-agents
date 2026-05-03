package tools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

func init() {
	register("read_file", readFile)
	register("write_file", writeFile)
	register("apply_patch", applyPatch)
	register("list_dir", listDir)
}

type readFileArgs struct {
	Path string `json:"path"`
}

func readFile(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (Result, error) {
	var a readFileArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	abs, err := resolveWorkspacePath(a.Path)
	if err != nil {
		return feedback("%v", err)
	}
	res, err := rt.Exec(ctx, containerID, []string{"cat", "--", abs}, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("read_file %q: %w", abs, err)
	}
	if res.ExitCode != 0 {
		return feedback("read_file: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return Result{Content: res.Stdout}, nil
}

type writeFileArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// writeFile uses base64 + sh to round-trip arbitrary bytes through the
// runtime's argv-only Exec interface. The shell only ever sees the
// path, the literal `base64` invocation, and the encoded payload — no
// content interpolation, so there is no escape vector from the
// model-supplied bytes.
func writeFile(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (Result, error) {
	var a writeFileArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	abs, err := resolveWorkspacePath(a.Path)
	if err != nil {
		return feedback("%v", err)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(a.Content))
	const script = `set -e
mkdir -p "$(dirname "$1")"
printf %s "$2" | base64 -d > "$1"
wc -c < "$1"`
	res, err := rt.Exec(ctx, containerID, []string{"sh", "-c", script, "sh", abs, encoded}, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("write_file %q: %w", abs, err)
	}
	if res.ExitCode != 0 {
		return feedback("write_file: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	bytesWritten := strings.TrimSpace(res.Stdout)
	out, _ := json.Marshal(map[string]string{"bytes_written": bytesWritten})
	return Result{Content: string(out)}, nil
}

type applyPatchArgs struct {
	Diff string `json:"diff"`
}

func applyPatch(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (Result, error) {
	var a applyPatchArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	if strings.TrimSpace(a.Diff) == "" {
		return feedback("apply_patch: empty diff")
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(a.Diff))
	// Apply in WorkspacePath via `patch -p1`. Capture both the patch
	// summary (stdout) and rejects (stderr); on success, follow up with
	// a count of files changed by parsing the summary.
	const script = `set -e
echo "$1" | base64 -d | patch -p1 -d "$2"`
	res, err := rt.Exec(ctx, containerID, []string{"sh", "-c", script, "sh", encoded, WorkspacePath}, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("apply_patch: %w", err)
	}
	if res.ExitCode != 0 {
		return feedback("apply_patch: exit %d\nstdout:\n%s\nstderr:\n%s",
			res.ExitCode, strings.TrimSpace(res.Stdout), strings.TrimSpace(res.Stderr))
	}
	changed := countPatchedFiles(res.Stdout)
	out, _ := json.Marshal(map[string]int{"files_changed": changed})
	return Result{Content: string(out)}, nil
}

func countPatchedFiles(s string) int {
	n := 0
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(line, "patching file ") {
			n++
		}
	}
	return n
}

type listDirArgs struct {
	Path      string `json:"path"`
	Recursive bool   `json:"recursive"`
}

const listDirCap = 1000

func listDir(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (Result, error) {
	var a listDirArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	abs, err := resolveWorkspacePath(a.Path)
	if err != nil {
		return feedback("%v", err)
	}
	args := []string{"find", abs}
	if !a.Recursive {
		args = append(args, "-maxdepth", "1")
	}
	args = append(args, "-printf", "%y\t%p\n")
	res, err := rt.Exec(ctx, containerID, args, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("list_dir %q: %w", abs, err)
	}
	if res.ExitCode != 0 {
		return feedback("list_dir: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	lines := strings.Split(strings.TrimRight(res.Stdout, "\n"), "\n")
	if len(lines) > listDirCap {
		lines = append(lines[:listDirCap], fmt.Sprintf("... (%d more entries omitted)", len(lines)-listDirCap))
	}
	return Result{Content: strings.Join(lines, "\n")}, nil
}
