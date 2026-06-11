package create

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
	name := strings.TrimSpace(cmd.Name)
	if name == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrNameRequired)
	}
	content := strings.TrimSpace(cmd.Content)
	if content == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrContentRequired)
	}
	kind := cmd.Kind
	if kind == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrDirectiveKindRequired)
	}
	if !validDirectiveKind(kind) {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrInvalidDirectiveKind)
	}
	now := time.Now()
	d := domorganization.Directive{
		OrganizationID: cmd.OrganizationID, Kind: kind, Name: name,
		Description: strings.TrimSpace(cmd.Description), Content: content,
		Rel:       domorganization.SanitizeDirectiveRel(cmd.Rel),
		CreatedAt: now, UpdatedAt: now,
	}
	id, err := u.directives.Create(ctx, d)
	if err != nil {
		return Response{}, fmt.Errorf("create directive: %w", err)
	}
	d.ID = id
	return Response{Directive: d}, nil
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
