package docker

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"naokiagents/services/ecosystem"
)

func (r *Runtime) Terminal(ctx context.Context, id string, opts ecosystem.TerminalOptions) (ecosystem.TerminalSession, error) {
	shell, err := r.containerShell(ctx, id)
	if err != nil {
		return nil, err
	}
	workdir := strings.TrimSpace(opts.WorkDir)
	if workdir == "" {
		workdir = "/workspace"
	}
	created, err := r.cli.ContainerExecCreate(ctx, id, container.ExecOptions{
		Cmd:          append([]string{shell.Path}, interactiveShellArgs(shell.Path)...),
		WorkingDir:   workdir,
		Env:          []string{"TERM=xterm-256color"},
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          true,
	})
	if err != nil {
		return nil, translateError(err)
	}
	attached, err := r.cli.ContainerExecAttach(ctx, created.ID, container.ExecAttachOptions{Tty: true})
	if err != nil {
		return nil, translateError(err)
	}
	slog.Info("container terminal opened", "container_id", id, "shell", shell.Path, "why", shell.Why)
	session := &dockerTerminal{runtime: r, execID: created.ID, attached: attached}
	if opts.Columns > 0 && opts.Rows > 0 {
		if err := session.Resize(ctx, opts.Columns, opts.Rows); err != nil {
			_ = session.Close()
			return nil, err
		}
	}
	return session, nil
}

type detectedShell struct {
	Path string
	Why  string
}

func (r *Runtime) containerShell(ctx context.Context, id string) (detectedShell, error) {
	env := r.containerEnvironment(ctx, id)
	if override := strings.TrimSpace(env["NAOKI_SHELL"]); override != "" {
		if !isKnownShell(override) {
			return detectedShell{}, errors.New("NAOKI_SHELL points to an unknown shell")
		}
		if !r.commandWorks(ctx, id, override) {
			return detectedShell{}, errors.New("NAOKI_SHELL does not point to an executable shell")
		}
		return detectedShell{Path: override, Why: "set by NAOKI_SHELL"}, nil
	}
	if passwd, err := r.containerPasswd(ctx, id); err == nil {
		for _, line := range strings.Split(passwd, "\n") {
			fields := strings.Split(line, ":")
			if len(fields) >= 7 && fields[0] == "root" {
				if shell := strings.TrimSpace(fields[6]); isKnownShell(shell) && r.commandWorks(ctx, id, shell) {
					return detectedShell{Path: shell, Why: "root login shell from /etc/passwd"}, nil
				}
			}
		}
	}
	if shell := strings.TrimSpace(env["SHELL"]); isKnownShell(shell) && r.commandWorks(ctx, id, shell) {
		return detectedShell{Path: shell, Why: "set by $SHELL"}, nil
	}
	for _, shell := range []string{"bash", "sh"} {
		if r.commandWorks(ctx, id, shell) {
			return detectedShell{Path: shell, Why: shell + " fallback"}, nil
		}
	}
	return detectedShell{}, errors.New("container has no executable known shell")
}

func (r *Runtime) containerEnvironment(ctx context.Context, id string) map[string]string {
	values := make(map[string]string)
	inspected, err := r.cli.ContainerInspect(ctx, id)
	if err != nil || inspected.Config == nil {
		return values
	}
	for _, entry := range inspected.Config.Env {
		if key, value, ok := strings.Cut(entry, "="); ok {
			values[key] = value
		}
	}
	return values
}

func (r *Runtime) containerPasswd(ctx context.Context, id string) (string, error) {
	archive, _, err := r.cli.CopyFromContainer(ctx, id, "/etc/passwd")
	if err != nil {
		return "", translateError(err)
	}
	defer archive.Close()
	reader := tar.NewReader(archive)
	if _, err := reader.Next(); err != nil {
		return "", err
	}
	contents, err := io.ReadAll(io.LimitReader(reader, 1<<20))
	if err != nil {
		return "", err
	}
	return string(contents), nil
}

func (r *Runtime) commandWorks(ctx context.Context, id, command string) bool {
	args := []string{"-c", "exit 0"}
	switch shellBase(command) {
	case "cmd":
		args = []string{"/C", "exit 0"}
	case "pwsh", "powershell":
		args = []string{"-NoProfile", "-Command", "exit 0"}
	}
	result, err := r.Exec(ctx, id, append([]string{command}, args...), "/")
	return err == nil && result.ExitCode == 0
}

// Copied from github.com/my-rv/godo/internal/execshell. That package is
// internal; keeping the same allowlist prevents arbitrary executables from
// being treated as shells when NAOKI_SHELL is set.
func shellBase(shell string) string {
	if i := strings.LastIndexAny(shell, `/\`); i >= 0 {
		shell = shell[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(shell), ".exe")
}

func isKnownShell(shell string) bool {
	switch shellBase(shell) {
	case "sh", "bash", "zsh", "dash", "ksh", "ash", "fish", "nu", "cmd", "pwsh", "powershell":
		return true
	default:
		return false
	}
}

func interactiveShellArgs(shell string) []string {
	switch shellBase(shell) {
	case "pwsh", "powershell":
		return []string{"-NoLogo"}
	default:
		return nil
	}
}

type dockerTerminal struct {
	runtime  *Runtime
	execID   string
	attached types.HijackedResponse
	once     sync.Once
}

func (s *dockerTerminal) Read(buffer []byte) (int, error) { return s.attached.Reader.Read(buffer) }
func (s *dockerTerminal) Write(buffer []byte) (int, error) {
	return s.attached.Conn.Write(buffer)
}
func (s *dockerTerminal) Resize(ctx context.Context, columns, rows uint16) error {
	return s.runtime.cli.ContainerExecResize(ctx, s.execID, container.ResizeOptions{Width: uint(columns), Height: uint(rows)})
}
func (s *dockerTerminal) Close() error {
	s.once.Do(func() { s.attached.Close() })
	return nil
}

var _ io.ReadWriteCloser = (*dockerTerminal)(nil)
