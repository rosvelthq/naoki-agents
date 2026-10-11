package list

import "context"

func (u *UseCase) Execute(ctx context.Context, c Command) (Response, error) {
	e, err := u.evaluations.List(ctx, c.OrganizationID, c.ProjectID, c.RepositoryID)
	if err != nil {
		return Response{}, err
	}
	return Response{Evaluations: e}, nil
}
