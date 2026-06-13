package installation

import (
	"context"
	"fmt"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ExternalID == "" {
		return Response{}, fmt.Errorf("external id is required")
	}

	status, ok := statusFor(cmd.Action)
	if !ok {
		// Known-but-ignored actions only need a no-op refresh of mutable
		// fields — treat as active.
		status = vcs.InstallationStatusActive
	}

	inst := vcs.Installation{
		Provider:        cmd.Provider,
		InstallationRID: cmd.ExternalID,
		AccountRID:      cmd.AccountID,
		AccountLogin:    cmd.AccountLogin,
		AccountType:     cmd.AccountType,
		Status:          status,
		// InstalledByUserID intentionally left nil — Upsert preserves any
		// previously-stored value via COALESCE.
	}

	if _, err := u.installations.Upsert(ctx, inst); err != nil {
		return Response{}, fmt.Errorf("upsert installation: %w", err)
	}
	return Response{}, nil
}

func statusFor(a Action) (vcs.InstallationStatus, bool) {
	switch a {
	case ActionCreated, ActionUnsuspend, ActionNewPermissionsAccepted:
		return vcs.InstallationStatusActive, true
	case ActionSuspend:
		return vcs.InstallationStatusSuspended, true
	case ActionDeleted:
		return vcs.InstallationStatusDeleted, true
	default:
		return "", false
	}
}
