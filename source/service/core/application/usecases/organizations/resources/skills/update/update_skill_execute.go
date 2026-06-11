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
	if cmd.SkillID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrSkillIDRequired)
	}
	sk, err := u.skills.GetByID(ctx, cmd.OrganizationID, cmd.SkillID)
	if err != nil {
		return Response{}, fmt.Errorf("get skill: %w", err)
	}
	if sk == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrSkillNotFound)
	}
	changed := false
	if cmd.Name != nil {
		name := strings.TrimSpace(*cmd.Name)
		if name == "" {
			return Response{}, fmt.Errorf("%w", orgcommand.ErrNameRequired)
		}
		if sk.Name != name {
			sk.Name = name
			changed = true
		}
	}
	if cmd.Description != nil && sk.Description != *cmd.Description {
		sk.Description = *cmd.Description
		changed = true
	}
	if cmd.Content != nil {
		content := strings.TrimSpace(*cmd.Content)
		if content == "" {
			return Response{}, fmt.Errorf("%w", orgcommand.ErrContentRequired)
		}
		if sk.Content != content {
			sk.Content = content
			changed = true
		}
	}
	if changed {
		sk.UpdatedAt = time.Now()
		if err := u.skills.Update(ctx, *sk); err != nil {
			return Response{}, fmt.Errorf("update skill: %w", err)
		}
	}
	return Response{Skill: *sk}, nil
}
