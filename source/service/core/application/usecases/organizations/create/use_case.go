package createorganization

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

var namespacePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

type UseCase struct {
	orgs  output.OrganizationRepository
	txMgr output.TxManager
}

func NewUseCase(orgs output.OrganizationRepository, txMgr output.TxManager) *UseCase {
	return &UseCase{orgs: orgs, txMgr: txMgr}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("account id is required")
	}
	if strings.TrimSpace(cmd.Name) == "" {
		return Response{}, fmt.Errorf("name is required")
	}

	ns := strings.TrimSpace(cmd.Namespace)
	if ns == "" {
		ns = slugify(cmd.Name)
	}
	if len(ns) < 3 || len(ns) > 64 {
		return Response{}, fmt.Errorf("namespace must be 3-64 characters")
	}
	if !namespacePattern.MatchString(ns) {
		return Response{}, fmt.Errorf("namespace must be alphanumeric, lowercase, hyphens only")
	}

	org := organization.Organization{
		Name:             strings.TrimSpace(cmd.Name),
		Namespace:        ns,
		CreatorAccountID: cmd.AccountID,
	}

	// Run org creation + membership in a single transaction.
	txCtx, tx, err := uc.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	id, err := uc.orgs.Create(txCtx, org)
	if err != nil {
		return Response{}, fmt.Errorf("create organization: %w", err)
	}
	org.ID = id

	if err := uc.orgs.AddMember(txCtx, cmd.AccountID, id); err != nil {
		return Response{}, fmt.Errorf("add creator as member: %w", err)
	}

	member := organization.Member{
		OrganizationID:      id,
		AccountID:           cmd.AccountID,
		IsOrganizationOwner: true,
		RoleID:              nil,
		Status:              "ACTIVE",
	}
	if err := uc.orgs.UpdateMember(txCtx, member); err != nil {
		return Response{}, fmt.Errorf("set creator as owner: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	return Response{Organization: org}, nil
}

func slugify(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	result := strings.Builder{}
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			result.WriteRune(r)
		} else if r == ' ' || r == '-' {
			if result.Len() > 0 && result.String()[result.Len()-1] != '-' {
				result.WriteRune('-')
			}
		}
	}
	s := strings.Trim(result.String(), "-")
	if len(s) < 3 {
		s = s + "-org"
	}
	if len(s) > 64 {
		s = s[:64]
	}
	return strings.Trim(s, "-")
}
