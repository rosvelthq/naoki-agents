package docker

import (
	"errors"
	"strings"

	dockererr "github.com/docker/docker/errdefs"
	"naokiagents/service/core/ports/output"
)

// translateError maps a Docker SDK error to a port-level sentinel where the
// mapping is unambiguous. Errors that don't fit a sentinel are returned
// as-is so callers see the original message.
func translateError(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	switch {
	case dockererr.IsNotFound(err):
		// Could be image-not-found or container-not-found; the message is
		// the only reliable signal between them.
		if strings.Contains(msg, "no such image") || strings.Contains(msg, "manifest unknown") {
			return errors.Join(output.ErrImageNotFound, err)
		}
		return errors.Join(output.ErrEnvironmentNotFound, err)
	case dockererr.IsUnavailable(err), dockererr.IsSystem(err):
		return errors.Join(output.ErrRuntimeUnavailable, err)
	case strings.Contains(msg, "is not running"), strings.Contains(msg, "is not started"):
		// A container that died between Start and Exec is an infrastructure
		// failure for the in-flight job — surface as runtime-unavailable so
		// the worker pool's IsCrashClass retries instead of terminal-failing.
		return errors.Join(output.ErrRuntimeUnavailable, err)
	default:
		return err
	}
}
