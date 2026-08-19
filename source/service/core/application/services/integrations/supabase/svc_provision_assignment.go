package supabase

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"naokiagents/service/core/application/services/integrations/supabase/library"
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
		if err != nil && isExistingBranchStatus(providerHTTPStatus(err)) {
			branch, err = s.client.GetBranch(ctx, token, link.RemoteProjectID, branchName)
		}
		if err != nil {
			_ = s.repository.MarkAssignmentFailed(ctx, organizationID, assignmentID, classifyProviderCode(err))
			return fmt.Errorf("create Supabase ticket branch: %w", err)
		}
	}
	if branch.ProjectRef == "" {
		branch.ProjectRef = link.RemoteProjectID
	}
	if branch.PreviewStatus != "" && !strings.EqualFold(branch.PreviewStatus, "ACTIVE_HEALTHY") {
		return fmt.Errorf("%w: Supabase branch is %s", output.ErrRuntimeUnavailable, branch.PreviewStatus)
	}
	if err := s.mirrorParentProjectConfig(ctx, token, link.RemoteProjectID, branch.ProjectRef); err != nil {
		if errors.Is(err, output.ErrRuntimeUnavailable) {
			// Branch project ref not ready yet — leave provisioning and retry.
			return err
		}
		code := classifyProviderCode(err)
		_ = s.repository.MarkAssignmentFailed(ctx, organizationID, assignmentID, code)
		return fmt.Errorf("mirror Supabase parent config onto ticket branch: %w", err)
	}
	return s.repository.MarkAssignmentReady(ctx, organizationID, assignmentID, branch)
}

// mirrorParentProjectConfig copies parent Auth OTP / magic-link templates
// onto the preview project so ticket email codes match the parent.
func (s *service) mirrorParentProjectConfig(ctx context.Context, token, parentProjectRef, branchProjectRef string) error {
	if parentProjectRef == "" || branchProjectRef == "" || branchProjectRef == parentProjectRef {
		return fmt.Errorf("%w: supabase branch project ref is not ready for config mirror", output.ErrRuntimeUnavailable)
	}
	for _, spec := range library.ParentConfigSpecs {
		source, err := s.client.GetProjectConfig(ctx, token, parentProjectRef, spec.Get)
		if err != nil {
			if isSkippableMirrorStatus(providerHTTPStatus(err)) {
				continue
			}
			return fmt.Errorf("%s: %w", spec.Name, err)
		}
		payload := library.TransformParentConfig(spec.Name, source)
		if len(payload) == 0 {
			continue
		}
		if err := s.client.UpdateProjectConfig(ctx, token, spec.Method, branchProjectRef, spec.Update, payload); err != nil {
			if isSkippableMirrorStatus(providerHTTPStatus(err)) {
				continue
			}
			return fmt.Errorf("%s: %w", spec.Name, err)
		}
	}
	return nil
}

func providerHTTPStatus(err error) int {
	var providerErr interface{ HTTPStatusCode() int }
	if errors.As(err, &providerErr) {
		return providerErr.HTTPStatusCode()
	}
	return 0
}

func isExistingBranchStatus(code int) bool {
	return code == http.StatusPaymentRequired || code == http.StatusConflict
}

func isSkippableMirrorStatus(code int) bool {
	return code == http.StatusBadRequest || code == http.StatusUnauthorized
}

func classifyProviderCode(err error) string {
	var providerErr interface{ HTTPStatusCode() int }
	if !errors.As(err, &providerErr) {
		return "provider_error"
	}
	switch providerErr.HTTPStatusCode() {
	case 401:
		return "needs_reconnect"
	case 403:
		return "missing_permission"
	case 429:
		return "rate_limited"
	default:
		return "provider_error"
	}
}

func ticketBranchName(ticketID string) string {
	clean := strings.ToLower(strings.ReplaceAll(ticketID, "_", "-"))
	if len(clean) > 48 {
		clean = clean[:48]
	}
	return "naoki-" + clean
}
