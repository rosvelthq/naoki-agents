package dependencyanalyzer

import (
	"errors"
	"fmt"
)

var (
	ErrDependencyConflict = errors.New("dependency conflict blocks progress")
	ErrCycleDetected      = fmt.Errorf("dependencyanalyzer: BLOCKED_BY would create cycle")
)

// naokiExecBranchPrefix is the Git head branch prefix for TICKETS_EXECUTION publish PRs.
//
// Deprecated: v1 peer file discovery lists only open PRs on this prefix. IP-438.
const naokiExecBranchPrefix = "naoki/exec/"
