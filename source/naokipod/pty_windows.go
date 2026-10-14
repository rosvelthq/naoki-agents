//go:build windows

package main

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"

	"github.com/UserExistsError/conpty"
)

func defaultTerminalWorkDir() string { return `C:\workspace` }

func resolveNativeShell(getenv func(string) string) (detectedShell, error) {
	return resolveWindowsShell(getenv, exec.LookPath)
}

func resolveWindowsShell(getenv func(string) string, lookPath func(string) (string, error)) (detectedShell, error) {
	if override := strings.TrimSpace(getenv(terminalShellOverride)); override != "" {
		if !isKnownShell(override) {
			return detectedShell{}, fmt.Errorf("%s %q is not a known shell", terminalShellOverride, override)
		}
		path, err := lookPath(override)
		if err != nil {
			return detectedShell{}, fmt.Errorf("%s shell %q is not executable: %w", terminalShellOverride, override, err)
		}
		return detectedShell{Path: path, Why: "set by " + terminalShellOverride}, nil
	}
	for _, candidate := range []string{"pwsh.exe", "powershell.exe"} {
		if shell, err := lookPath(candidate); err == nil {
			return detectedShell{Path: shell, Why: shellBase(candidate) + " fallback"}, nil
		}
	}
	if comspec := strings.TrimSpace(getenv("ComSpec")); comspec != "" && isKnownShell(comspec) {
		if shell, err := lookPath(comspec); err == nil {
			return detectedShell{Path: shell, Why: "set by %ComSpec%"}, nil
		}
	}
	if shell, err := lookPath("cmd.exe"); err == nil {
		return detectedShell{Path: shell, Why: "cmd fallback"}, nil
	}
	return detectedShell{}, errors.New("pwsh.exe, powershell.exe, and cmd.exe were not found")
}

type windowsPTY struct{ pty *conpty.ConPty }

func startNativePTY(shell detectedShell, cwd string, env []string, columns, rows uint16) (terminalPTY, error) {
	commandLine := syscall.EscapeArg(shell.Path)
	for _, arg := range interactiveShellArgs(shell.Path) {
		commandLine += " " + syscall.EscapeArg(arg)
	}
	console, err := conpty.Start(commandLine,
		conpty.ConPtyDimensions(int(columns), int(rows)),
		conpty.ConPtyWorkDir(cwd),
		conpty.ConPtyEnv(env),
	)
	if err != nil {
		return nil, err
	}
	return &windowsPTY{pty: console}, nil
}

func (p *windowsPTY) Read(buffer []byte) (int, error)  { return p.pty.Read(buffer) }
func (p *windowsPTY) Write(buffer []byte) (int, error) { return p.pty.Write(buffer) }
func (p *windowsPTY) Resize(columns, rows uint16) error {
	return p.pty.Resize(int(columns), int(rows))
}
func (p *windowsPTY) Close() error { return p.pty.Close() }
