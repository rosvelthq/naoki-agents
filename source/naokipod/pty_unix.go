//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/creack/pty"
)

func defaultTerminalWorkDir() string { return "/workspace" }

func resolveNativeShell(getenv func(string) string) (detectedShell, error) {
	return resolveUnixShell(getenv, os.ReadFile, os.Stat, exec.LookPath)
}

func resolveUnixShell(
	getenv func(string) string,
	readFile func(string) ([]byte, error),
	stat func(string) (os.FileInfo, error),
	lookPath func(string) (string, error),
) (detectedShell, error) {
	if override := strings.TrimSpace(getenv(terminalShellOverride)); override != "" {
		path, err := resolveUnixCandidate(override, stat, lookPath)
		if !isKnownShell(override) {
			return detectedShell{}, fmt.Errorf("%s %q is not a known shell", terminalShellOverride, override)
		}
		if err != nil {
			return detectedShell{}, fmt.Errorf("%s shell %q is not executable: %w", terminalShellOverride, override, err)
		}
		return detectedShell{Path: path, Why: "set by " + terminalShellOverride}, nil
	}
	if passwd, err := readFile("/etc/passwd"); err == nil {
		for _, line := range strings.Split(string(passwd), "\n") {
			fields := strings.Split(line, ":")
			if len(fields) < 7 || fields[0] != "root" {
				continue
			}
			shell := strings.TrimSpace(fields[6])
			if isKnownShell(shell) {
				if path, err := resolveUnixCandidate(shell, stat, lookPath); err == nil {
					return detectedShell{Path: path, Why: "root login shell from /etc/passwd"}, nil
				}
			}
		}
	}
	if configured := strings.TrimSpace(getenv("SHELL")); configured != "" && isKnownShell(configured) {
		if path, err := resolveUnixCandidate(configured, stat, lookPath); err == nil {
			return detectedShell{Path: path, Why: "set by $SHELL"}, nil
		}
	}
	for _, candidate := range []string{"bash", "sh"} {
		if shell, err := lookPath(candidate); err == nil {
			return detectedShell{Path: shell, Why: candidate + " fallback"}, nil
		}
	}
	return detectedShell{}, errors.New("no executable known shell found")
}

func resolveUnixCandidate(shell string, stat func(string) (os.FileInfo, error), lookPath func(string) (string, error)) (string, error) {
	if strings.ContainsRune(shell, '/') {
		info, err := stat(shell)
		if err != nil {
			return "", err
		}
		if info.IsDir() || info.Mode().Perm()&0o111 == 0 {
			return "", errors.New("not executable")
		}
		return shell, nil
	}
	return lookPath(shell)
}

type unixPTY struct {
	file *os.File
	cmd  *exec.Cmd
	once sync.Once
	err  error
}

func startNativePTY(shell detectedShell, cwd string, env []string, columns, rows uint16) (terminalPTY, error) {
	cmd := exec.Command(shell.Path, interactiveShellArgs(shell.Path)...)
	cmd.Args[0] = "-" + filepath.Base(shell.Path)
	cmd.Dir = cwd
	cmd.Env = env
	file, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: columns, Rows: rows})
	if err != nil {
		return nil, fmt.Errorf("start terminal shell: %w", err)
	}
	return &unixPTY{file: file, cmd: cmd}, nil
}

func (p *unixPTY) Read(buffer []byte) (int, error)  { return p.file.Read(buffer) }
func (p *unixPTY) Write(buffer []byte) (int, error) { return p.file.Write(buffer) }
func (p *unixPTY) Resize(columns, rows uint16) error {
	return pty.Setsize(p.file, &pty.Winsize{Cols: columns, Rows: rows})
}
func (p *unixPTY) Close() error {
	p.once.Do(func() {
		if p.cmd.Process != nil {
			if err := syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
				p.err = err
			}
		}
		if err := p.file.Close(); p.err == nil && err != nil {
			p.err = err
		}
		if p.cmd.Process != nil {
			_, _ = p.cmd.Process.Wait()
		}
	})
	return p.err
}
