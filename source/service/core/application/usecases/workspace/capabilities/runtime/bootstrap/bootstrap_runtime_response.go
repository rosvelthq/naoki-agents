package bootstrap

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output/pod"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Session *Session
}

// Session is a running bootstrap environment (long-lived shim for Exec).
// Obtain via [UseCase.Execute]; release with [Session.Close].
type Session struct {
	group          pod.Ecosystem
	env            pod.Pod
	execWorkingDir string
	stopGrace      time.Duration // retained for API compat
}

// Pod is the booted workspace unit.
func (s *Session) Pod() pod.Pod {
	if s == nil {
		return nil
	}
	return s.env
}

// PodRef is the opaque Operator runtime id (Exec/ReachableAddr/CopyPath,
// persisted ContainerRef). Prefer this over PodKey for provider-facing ids.
func (s *Session) PodRef() string {
	if s == nil || s.env == nil {
		return ""
	}
	return s.env.Ref()
}

// PodKey is the primary service name inside the Ecosystem (Boot/Get key).
// It is not a runtime/container id; use PodRef for that.
func (s *Session) PodKey() string {
	if s == nil || s.env == nil {
		return ""
	}
	return s.env.Key()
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
