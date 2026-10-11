package get

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	promotionlib "naokiagents/service/core/application/library/naokifilepromotion"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" || cmd.RepositoryID == "" {
		return Response{}, fmt.Errorf("project_id and repository_id are required")
	}

	snapshot, err := u.drafts.GetSnapshot(ctx, interfaces.NaokifileGetSnapshotRequest{Scope: cmd.NaokifileScope})
	if err != nil {
		return Response{}, err
	}

	repoCtx, branch, err := u.repositoryContext(ctx, cmd.ProjectID, cmd.RepositoryID)
	if err != nil {
		return Response{}, err
	}
	snapshot.Repository = repoCtx

	// Always attach the committed NAOKIFILE: without a draft head it is the
	// effective document (D-NFL-04); with one it is the Diff baseline.
	if u.blobs != nil {
		if err := u.attachRepoBlob(ctx, cmd.RepositoryID, branch, &snapshot); err != nil &&
			!errors.Is(err, output.ErrNaokifileBlobNotFound) {
			// Soft-fail blob transport so Lab still opens with repository context.
			_ = err
		}
	}

	u.attachPromotability(ctx, cmd, &snapshot)

	return Response{Snapshot: snapshot}, nil
}

// attachPromotability answers whether Publish would succeed, using the very rule
// promote enforces. Without this the snapshot had no way to report READY, so the
// Publish button could never enable.
func (u *UseCase) attachPromotability(ctx context.Context, cmd Command, snapshot *interfaces.NaokifileSnapshot) {
	if u.evaluations == nil || u.parser == nil {
		return
	}
	if snapshot.Revision == nil {
		snapshot.PromotionBlockedReason = "Save a draft before publishing."
		return
	}
	evals, err := u.evaluations.List(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.RepositoryID)
	if err != nil {
		snapshot.PromotionBlockedReason = "Could not read evaluations."
		return
	}
	parsed, err := u.parser.Parse(ctx, snapshot.Revision.NormalizedContent)
	if err != nil {
		snapshot.PromotionBlockedReason = "Draft does not parse."
		return
	}
	for _, op := range naokifile.SupportedOperations(parsed.Naokifile) {
		snapshot.Operations = append(snapshot.Operations, string(op))
		if naokifile.IsImplemented(op) {
			snapshot.RunnableOperations = append(snapshot.RunnableOperations, string(op))
		}
	}
	snapshot.Scripts = naokifile.ScriptNames(parsed.Naokifile)
	if err := promotionlib.AssertPromotable(snapshot.Revision, snapshot.Head, evals, parsed.Naokifile); err != nil {
		snapshot.PromotionBlockedReason = promotionBlockedReason(err, parsed.Naokifile)
		return
	}
	snapshot.Promotable = true
}

// promotionBlockedReason turns the gate's error into something actionable in the
// rail, instead of the bare "not ready" the user cannot act on.
func promotionBlockedReason(err error, parsed naokifile.Naokifile) string {
	switch {
	case errors.Is(err, promotionlib.ErrNotHeadRevision):
		return "This revision is not the current Lab head."
	case errors.Is(err, promotionlib.ErrNotReady):
		if promotionlib.HasCheck(parsed) {
			return "Run Build and Verify to READY before publishing."
		}
		return "Run Build to READY before publishing."
	default:
		return err.Error()
	}
}

func (u *UseCase) repositoryContext(ctx context.Context, projectID, repositoryID string) (*interfaces.NaokifileRepositoryContext, string, error) {
	rows, err := u.links.ListByProjectWithRepo(ctx, projectID)
	if err != nil {
		return nil, "", fmt.Errorf("list repository links: %w", err)
	}
	for _, row := range rows {
		if row.Link.RepositoryID != repositoryID && row.Repository.ID != repositoryID {
			continue
		}
		branch := row.Link.DefaultBranch
		if branch == "" {
			branch = row.Repository.DefaultBranch
		}
		provider := ""
		if row.Repository.InstallationID != "" {
			inst, ierr := u.installations.GetByID(ctx, row.Repository.InstallationID)
			if ierr != nil {
				return nil, "", fmt.Errorf("get installation: %w", ierr)
			}
			if inst != nil {
				provider = string(inst.Provider)
			}
		}
		return &interfaces.NaokifileRepositoryContext{
			FullName: row.Repository.FullName,
			Provider: provider,
			Branch:   branch,
		}, branch, nil
	}
	return &interfaces.NaokifileRepositoryContext{}, "", nil
}

func (u *UseCase) attachRepoBlob(ctx context.Context, repositoryID, preferredBranch string, snapshot *interfaces.NaokifileSnapshot) error {
	repo, err := u.repos.GetByID(ctx, repositoryID)
	if err != nil {
		return fmt.Errorf("get repository: %w", err)
	}
	if repo == nil {
		return output.ErrNaokifileBlobNotFound
	}
	if preferredBranch != "" {
		repo.DefaultBranch = preferredBranch
	}
	blob, err := u.blobs.Get(ctx, *repo)
	if err != nil {
		return err
	}
	if blob == nil {
		return output.ErrNaokifileBlobNotFound
	}
	snapshot.BlobFound = true
	snapshot.BlobContent = append([]byte(nil), blob.Content...)
	snapshot.BlobBranch = blob.Branch
	snapshot.BlobCommitSHA = blob.CommitSHA
	snapshot.BlobContentHash = blob.ContentHash
	if snapshot.Repository != nil {
		if snapshot.Repository.Branch == "" {
			snapshot.Repository.Branch = blob.Branch
		}
		snapshot.Repository.HeadCommitSHA = blob.CommitSHA
	}
	return nil
}
