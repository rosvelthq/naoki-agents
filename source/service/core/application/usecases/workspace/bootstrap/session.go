package bootstrap

import (
	"context"
	"time"

	"naokiagents/service/core/ports/output"
)

// Session is a running bootstrap container (long-lived shim for Exec). Obtain via [UseCase.Execute]; release with [Session.Close].
type Session struct {
	rt             output.ContainerRuntime
	containerID    string
	execWorkingDir string
	stopGrace      time.Duration
}

// ContainerID is the opaque runtime id (dispatcher, diagnostics).
func (s *Session) ContainerID() string {
	if s == nil {
		return ""
	}
	return s.containerID
}

// ExecWorkingDir is cwd for posix_shell_steps (POSIX /bin/sh only).
func (s *Session) ExecWorkingDir() string {
	if s == nil {
		return ""
	}
	return s.execWorkingDir
}

// Close stops and removes the container.
func (s *Session) Close() error {
	if s == nil || s.containerID == "" {
		return nil
	}
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = s.rt.Stop(cleanupCtx, s.containerID, s.stopGrace)
	_ = s.rt.Remove(cleanupCtx, s.containerID)
	s.containerID = ""
	return nil
}
