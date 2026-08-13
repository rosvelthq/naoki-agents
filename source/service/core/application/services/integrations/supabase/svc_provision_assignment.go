package supabase

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

func (s *service) ProvisionAssignment(ctx context.Context, organizationID, assignmentID string) error {
	assignment, err := s.repository.GetTicketAssignmentByID(ctx, organizationID, assignmentID)
	if err != nil {
		return err
	}
	if assignment == nil {
		return fmt.Errorf("Supabase assignment %s was not found", assignmentID)
	}
	if assignment.Status == "ready" {
		return nil
	}
	if assignment.Status != "pending" && assignment.Status != "provisioning" && assignment.Status != "failed" {
		return fmt.Errorf("Supabase assignment %s is not provisionable", assignmentID)
	}
	link, err := s.repository.GetProjectLink(ctx, organizationID, assignment.ProjectID, assignment.IntegrationResourceID)
	if err != nil || link == nil {
		return fmt.Errorf("load Supabase project link: %w", err)
	}
	token, err := s.accessToken(ctx, organizationID, link.ConnectionID)
	if err != nil {
		_ = s.repository.MarkAssignmentFailed(ctx, organizationID, assignmentID, "needs_reconnect")
		return err
	}
	if err := s.repository.MarkAssignmentProvisioning(ctx, organizationID, assignmentID); err != nil {
		return err
	}
	branchName := ticketBranchName(assignment.TicketID)
	branch, getErr := s.client.GetBranch(ctx, token, link.RemoteProjectID, branchName)
	if getErr != nil {
		var providerErr interface{ HTTPStatusCode() int }
		if !errors.As(getErr, &providerErr) || providerErr.HTTPStatusCode() != 404 {
			code := "provider_error"
			if errors.As(getErr, &providerErr) {
				switch providerErr.HTTPStatusCode() {
				case 401:
					code = "needs_reconnect"
				case 403:
					code = "missing_permission"
				case 429:
					code = "rate_limited"
				}
			}
			_ = s.repository.MarkAssignmentFailed(ctx, organizationID, assignmentID, code)
			return fmt.Errorf("reconcile Supabase ticket branch: %w", getErr)
		}
		branch, err = s.client.CreateBranch(ctx, token, link.RemoteProjectID, branchName)
		if err != nil {
			_ = s.repository.MarkAssignmentFailed(ctx, organizationID, assignmentID, "provider_error")
			return fmt.Errorf("create Supabase ticket branch: %w", err)
		}
	}
	if branch.ProjectRef == "" {
		branch.ProjectRef = link.RemoteProjectID
	}
	if branch.PreviewStatus != "" && !strings.EqualFold(branch.PreviewStatus, "ACTIVE_HEALTHY") {
		return fmt.Errorf("%w: Supabase branch is %s", output.ErrRuntimeUnavailable, branch.PreviewStatus)
	}
	return s.repository.MarkAssignmentReady(ctx, organizationID, assignmentID, branch)
}

func ticketBranchName(ticketID string) string {
	clean := strings.ToLower(strings.ReplaceAll(ticketID, "_", "-"))
	if len(clean) > 48 {
		clean = clean[:48]
	}
	return "naoki-" + clean
}
