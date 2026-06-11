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
	now := time.Now()
	sk := domorganization.Skill{
		OrganizationID: cmd.OrganizationID, Name: name,
		Description: strings.TrimSpace(cmd.Description), Content: content,
		CreatedAt: now, UpdatedAt: now,
	}
	id, err := u.skills.Create(ctx, sk)
	if err != nil {
		return Response{}, fmt.Errorf("create skill: %w", err)
	}
	sk.ID = id
	return Response{Skill: sk}, nil
}
