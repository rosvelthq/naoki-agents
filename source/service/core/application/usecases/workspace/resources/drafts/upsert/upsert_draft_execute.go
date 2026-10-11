package upsert

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	r := cmd.NaokifileSaveDraftRequest
	if r.Scope.OrganizationID == "" || r.Scope.ProjectID == "" || r.Scope.RepositoryID == "" || len(r.Content) == 0 {
		return Response{}, fmt.Errorf("scope and content are required")
	}
	snapshot, err := u.drafts.Save(ctx, r)
	if err != nil { return Response{}, err }
	return Response{Snapshot: snapshot}, nil
}
