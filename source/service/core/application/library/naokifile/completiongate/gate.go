// Package completiongate decides whether ticket execution may call done when
// .naoki/NAOKIFILE changed in the workspace branch.
package completiongate

import (
	"strings"

	"naokiagents/service/core/domain/naokifile"
)

const RelativePath = ".naoki/NAOKIFILE"

// Verification records pipeline outcomes pinned to one document hash.
type Verification struct {
	DocumentHash   string
	Validated      bool
	BuildPassed    bool
	HasCheckScript bool
	SmokePassed    bool
}

// Status summarizes completion-gate state for one workspace.
type Status struct {
	NaokifileChanged bool
	Passed           bool
	Reason           string
}

// DiffIncludesNaokifile reports whether any changed path touches the NAOKIFILE file.
func DiffIncludesNaokifile(paths []string) bool {
	for _, p := range paths {
		clean := strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
		if clean == RelativePath || strings.HasSuffix(clean, "/"+RelativePath) {
			return true
		}
	}
	return false
}

// GatesPassed reports whether validation/build/smoke requirements are satisfied
// for the pinned document hash when NAOKIFILE changed.
func GatesPassed(v Verification) (passed bool, reason string) {
	if strings.TrimSpace(v.DocumentHash) == "" {
		return false, "document hash is required when NAOKIFILE changed"
	}
	if !v.Validated {
		return false, "validate_workspace_naokifile must succeed for the current content hash"
	}
	if !v.BuildPassed {
		return false, "test_workspace_naokifile BUILD must succeed for the current content hash"
	}
	// SMOKE is only required when the platform can actually run it. It cannot
	// today, and a gate that demands an unrunnable step is not a safeguard — it
	// is a trap: the agent would be told to do something no tool can do, and the
	// ticket could never close. Requiring it returns the moment SMOKE ships.
	if v.HasCheckScript && naokifile.IsImplemented(naokifile.OperationSmoke) && !v.SmokePassed {
		return false, "test_workspace_naokifile SMOKE must succeed when CHECK is configured"
	}
	return true, ""
}

// Evaluate combines diff detection with verification for the current hash.
func Evaluate(changed bool, v Verification) Status {
	if !changed {
		return Status{NaokifileChanged: false, Passed: true}
	}
	passed, reason := GatesPassed(v)
	return Status{NaokifileChanged: true, Passed: passed, Reason: reason}
}

// DoneAllowed is true when done may proceed (no NAOKIFILE gate or gate satisfied).
func DoneAllowed(changed bool, v Verification) bool {
	return Evaluate(changed, v).Passed
}
