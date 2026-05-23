package internal

import (
	"errors"
	"strings"
)

// ErrRepositoryInaccessible marks failures where the repo source cannot be
// reached (missing on GitHub, bad link, clone failure). These jobs should
// terminate UNWORKABLE — retrying will not create the repository.
var ErrRepositoryInaccessible = errors.New("naokifileagent: repository inaccessible")

// IsUnworkable reports whether err is a permanent repository-access failure.
func IsUnworkable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrRepositoryInaccessible) {
		return true
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "naokifileagent: clone exit"):
		return true
	case strings.Contains(msg, "naokifileagent: repo ") && strings.Contains(msg, " not found"):
		return true
	case strings.Contains(msg, "repository not found"):
		return true
	case strings.Contains(msg, "fatal: repository"):
		return true
	case strings.Contains(msg, "could not read from remote repository"):
		return true
	default:
		return false
	}
}
