package get

import "context"

func (u *UseCase) Execute(ctx context.Context, c Command) (Response, error) {
	e, err := u.evaluations.Get(ctx, c.OrganizationID, c.ProjectID, c.RepositoryID, c.EvaluationID)
	if err != nil {
		return Response{}, err
	}
	return Response{Evaluation: e}, nil
}
