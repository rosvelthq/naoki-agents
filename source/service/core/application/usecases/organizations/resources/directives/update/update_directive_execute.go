package update

import (
	"context"
	"fmt"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	domorganization "naokiagents/service/core/domain/organization"
	"strings"
	"time"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
	}
	if cmd.DirectiveID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrDirectiveIDRequired)
	}
	d, err := u.directives.GetByID(ctx, cmd.OrganizationID, cmd.DirectiveID)
	if err != nil {
		return Response{}, fmt.Errorf("get directive: %w", err)
	}
	if d == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrDirectiveNotFound)
	}
	changed := false
	if cmd.Name != nil {
		name := strings.TrimSpace(*cmd.Name)
		if name == "" {
			return Response{}, fmt.Errorf("%w", orgcommand.ErrNameRequired)
		}
		if d.Name != name {
			d.Name = name
			changed = true
		}
	}
	if cmd.Description != nil && d.Description != *cmd.Description {
		d.Description = *cmd.Description
		changed = true
	}
	if cmd.Content != nil {
		content := strings.TrimSpace(*cmd.Content)
		if content == "" {
			return Response{}, fmt.Errorf("%w", orgcommand.ErrContentRequired)
		}
		if d.Content != content {
			d.Content = content
			changed = true
		}
	}
	if cmd.Kind != nil {
		if !validDirectiveKind(*cmd.Kind) {
			return Response{}, fmt.Errorf("%w", orgcommand.ErrInvalidDirectiveKind)
		}
		if d.Kind != *cmd.Kind {
			d.Kind = *cmd.Kind
			changed = true
		}
	}
	if cmd.Rel != nil {
		rel := domorganization.SanitizeDirectiveRel(*cmd.Rel)
		d.Rel = rel
		changed = true
	}
	if changed {
		d.UpdatedAt = time.Now()
		if err := u.directives.Update(ctx, *d); err != nil {
			return Response{}, fmt.Errorf("update directive: %w", err)
		}
	}
	return Response{Directive: *d}, nil
}
func validDirectiveKind(k domorganization.DirectiveKind) bool {
	switch k {
	case domorganization.DirectiveCommand, domorganization.DirectiveConvention,
		domorganization.DirectiveRule, domorganization.DirectiveWorkflow, domorganization.DirectiveGuide:
		return true
	default:
		return false
	}
}
