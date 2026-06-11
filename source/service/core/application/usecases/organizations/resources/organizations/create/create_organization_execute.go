package create

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	"naokiagents/service/core/domain/organization"
)

var namespacePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrAccountIDRequired)
	}
	if strings.TrimSpace(cmd.Name) == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrNameRequired)
	}

	ns := strings.TrimSpace(cmd.Namespace)
	if ns == "" {
		ns = uc.slugify(cmd.Name)
	}
	if len(ns) < 3 || len(ns) > 64 {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrNamespaceLength)
	}
	if !namespacePattern.MatchString(ns) {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrNamespaceFormat)
	}

	org := organization.Organization{
		Name:             strings.TrimSpace(cmd.Name),
		Namespace:        ns,
		CreatorAccountID: cmd.AccountID,
	}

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

	if err := uc.orgProvision.OnOrganizationCreated(txCtx, id, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("provision organization: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	return Response{Organization: org}, nil
}

func (uc *UseCase) slugify(name string) string {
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
