package bootstrap

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Session *Session
}

// Session is a running bootstrap environment (long-lived shim for Exec).
// Obtain via [UseCase.Execute]; release with [Session.Close].
type Session struct {
	group          output.EnvironmentsGroup
	env            output.Environment
	execWorkingDir string
	stopGrace      time.Duration // retained for API compat
}

// Environment is the booted workspace environment.
func (s *Session) Environment() output.Environment {
	if s == nil {
		return nil
	}
	return s.env
}

// EnvironmentName is the opaque provider id (dispatcher, diagnostics).
func (s *Session) EnvironmentName() string {
	if s == nil || s.env == nil {
		return ""
	}
	return s.env.Name()
}

// ExecWorkingDir is cwd for posix_shell_steps (POSIX /bin/sh only).
func (s *Session) ExecWorkingDir() string {
	if s == nil {
		return ""
	}
	return s.execWorkingDir
}

// Close stops and removes the environment and releases the session group.
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	if s.group != nil {
		err := s.group.Disconnect()
		s.group = nil
		s.env = nil
		return err
	}
	if s.env != nil {
		err := s.env.Disconnect()
		s.env = nil
		return err
	}
	return nil
}
