package naokifile

import "fmt"

// WorkspaceStatus is the NAOKIFILE lifecycle for a linked repository.
type WorkspaceStatus string

const (
	WorkspaceStatusUnconfigured WorkspaceStatus = "UNCONFIGURED"
	WorkspaceStatusEvaluating   WorkspaceStatus = "EVALUATING"
	WorkspaceStatusRunnable     WorkspaceStatus = "RUNNABLE"
	WorkspaceStatusFailed       WorkspaceStatus = "FAILED"
	WorkspaceStatusDisabled     WorkspaceStatus = "DISABLED"
)

func (s WorkspaceStatus) Valid() bool {
	switch s {
	case WorkspaceStatusUnconfigured, WorkspaceStatusEvaluating, WorkspaceStatusRunnable, WorkspaceStatusFailed, WorkspaceStatusDisabled:
		return true
	default:
		return false
	}
}

func ParseWorkspaceStatus(raw string) (WorkspaceStatus, error) {
	s := WorkspaceStatus(raw)
	if !s.Valid() {
		return "", fmt.Errorf("invalid naokifile workspace status %q", raw)
	}
	return s, nil
}
