package promote

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/ensurepr"
	"naokiagents/service/core/application/library/execbranch"
	promotionlib "naokiagents/service/core/application/library/naokifilepromotion"
	promotelib "naokiagents/service/core/application/usecases/vcs/capabilities/naokifile/promote/library"
	"naokiagents/service/core/ports/output"
)

const (
	stateRequested = "REQUESTED"
	statePushed    = "PUSHED"
	stateOpen      = "OPEN"
	stateFailed    = "FAILED"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" || cmd.RepositoryID == "" || cmd.RevisionID == "" || cmd.RequestedByAccountID == "" {
		return Response{}, fmt.Errorf("organization_id, project_id, repository_id, revision_id and account are required")
	}

	existing, err := u.promotions.Get(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.RepositoryID, cmd.RevisionID)
	if err != nil {
		return Response{}, fmt.Errorf("get promotion: %w", err)
	}
	if existing != nil && existing.State == stateOpen && existing.PullRequestURL != "" {
		// Already published. Still run the ticket step: it is a no-op when the
		// link exists, and the retry path when a previous attempt opened the PR
		// but failed to file the review ticket.
		review := u.ensureReviewTicket(ctx, cmd, existing)
		return Response{
			Promotion:         review.Promotion,
			ReviewTrackerID:   review.TrackerID,
			ReviewTicketError: review.Problem,
		}, nil
	}

	rev, err := u.revisions.Get(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.RepositoryID, cmd.RevisionID)
	if err != nil {
		return Response{}, fmt.Errorf("get revision: %w", err)
	}
	if rev == nil {
		return Response{}, fmt.Errorf("revision not found")
	}
	head, err := u.heads.Get(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("get head: %w", err)
	}
	evals, err := u.evaluations.List(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("list evaluations: %w", err)
	}
	parsed, err := u.parser.Parse(ctx, rev.NormalizedContent)
	if err != nil {
		return Response{}, fmt.Errorf("parse revision: %w", err)
	}
	if err := promotionlib.AssertPromotable(rev, head, evals, parsed.Naokifile); err != nil {
		return Response{}, err
	}

	repo, err := u.repos.GetByID(ctx, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("get repository: %w", err)
	}
	if repo == nil {
		return Response{}, fmt.Errorf("repository not found")
	}
	owner, name, err := execbranch.SplitFullName(repo.FullName)
	if err != nil {
		return Response{}, err
	}
	linkRows, err := u.links.ListByProjectWithRepo(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("list repo links: %w", err)
	}
	var linkBranch string
	for _, row := range linkRows {
		if row.Repository.ID == cmd.RepositoryID {
			linkBranch = strings.TrimSpace(row.Link.DefaultBranch)
			break
		}
	}
	if linkBranch == "" {
		linkBranch = strings.TrimSpace(repo.DefaultBranch)
	}
	if linkBranch == "" {
		linkBranch = "main"
	}
	if rev.BaseCommitSHA == "" {
		return Response{}, fmt.Errorf("revision base commit sha is required")
	}

	instRID := repo.InstallationRID
	if instRID == "" {
		inst, ierr := u.installations.GetByID(ctx, repo.InstallationID)
		if ierr != nil {
			return Response{}, fmt.Errorf("get installation: %w", ierr)
		}
		if inst == nil {
			return Response{}, fmt.Errorf("installation not found")
		}
		instRID = inst.InstallationRID
	}
	provider, err := u.vcs.ForInstallation(ctx, instRID)
	if err != nil {
		return Response{}, fmt.Errorf("vcs provider: %w", err)
	}

	headBranch := promotionlib.HeadBranch(rev.ID)
	promotion := output.NaokifilePromotion{
		OrganizationID:       cmd.OrganizationID,
		ProjectID:            cmd.ProjectID,
		RepositoryID:         cmd.RepositoryID,
		RevisionID:           rev.ID,
		DocumentHash:         rev.DocumentHash,
		BaseBranch:           linkBranch,
		BaseCommitSHA:        rev.BaseCommitSHA,
		HeadBranch:           headBranch,
		Provider:             "github",
		State:                stateRequested,
		RequestedByAccountID: cmd.RequestedByAccountID,
	}
	if existing != nil {
		promotion.ID = existing.ID
	}
	stored, err := u.promotions.Upsert(ctx, promotion)
	if err != nil {
		return Response{}, fmt.Errorf("persist promotion: %w", err)
	}

	// An existing branch is not a failure. The name is derived from the revision
	// id, so it can only be this revision's branch left by an earlier attempt
	// that died further down — and Publish force-pushes it to the right commit
	// anyway. Failing here made every retry after a partial promotion permanent.
	if err := provider.CreateBranch(ctx, owner, name, headBranch, rev.BaseCommitSHA); err != nil &&
		!errors.Is(err, output.ErrBranchAlreadyExists) {
		stored.State = stateFailed
		stored.ErrorCode = "CREATE_BRANCH"
		if _, uerr := u.promotions.Upsert(ctx, *stored); uerr != nil {
			return Response{}, fmt.Errorf("create branch: %w (also failed to persist: %v)", err, uerr)
		}
		return Response{}, fmt.Errorf("create branch: %w", err)
	}

	build, err := u.imageBuilds.GetLatest(ctx, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("get image build: %w", err)
	}
	imageDigest := ""
	if build != nil {
		imageDigest = build.Digest
	}
	cloneURL, err := provider.InstallationCloneURL(ctx, owner, name)
	if err != nil {
		return Response{}, fmt.Errorf("clone url: %w", err)
	}
	commitSHA, err := promotelib.Publish(ctx, u.envProvider, promotelib.PublishInput{
		JobID:       "naokifile-promote-" + rev.ID,
		Owner:       owner,
		Repo:        name,
		BaseBranch:  linkBranch,
		HeadBranch:  headBranch,
		CloneURL:    cloneURL,
		ImageDigest: imageDigest,
		Content:     rev.NormalizedContent,
	})
	if err != nil {
		stored.State = stateFailed
		stored.ErrorCode = "GIT_PUBLISH"
		stored.CommitSHA = ""
		if _, uerr := u.promotions.Upsert(ctx, *stored); uerr != nil {
			return Response{}, fmt.Errorf("publish: %w (also failed to persist: %v)", err, uerr)
		}
		return Response{}, fmt.Errorf("publish naokifile: %w", err)
	}
	stored.State = statePushed
	stored.CommitSHA = commitSHA
	stored, err = u.promotions.Upsert(ctx, *stored)
	if err != nil {
		return Response{}, fmt.Errorf("persist pushed promotion: %w", err)
	}

	prTitle := fmt.Sprintf("[naoki] NAOKIFILE promotion %s", headBranch)
	prBody := fmt.Sprintf("Promotes NAOKIFILE revision `%s` (document hash `%s`).", rev.ID, rev.DocumentHash)
	prRes, err := ensurepr.Ensure(ctx, provider, ensurepr.Input{
		Owner: owner, Repo: name,
		HeadBranch: headBranch,
		BaseBranch: linkBranch,
		Title:      prTitle,
		Body:       prBody,
	})
	if err != nil {
		stored.State = stateFailed
		stored.ErrorCode = "ENSURE_PR"
		if _, uerr := u.promotions.Upsert(ctx, *stored); uerr != nil {
			return Response{}, fmt.Errorf("ensure pr: %w (also failed to persist: %v)", err, uerr)
		}
		return Response{}, fmt.Errorf("ensure pr: %w", err)
	}
	num := int64(prRes.Number)
	stored.State = stateOpen
	stored.PullRequestNumber = &num
	stored.PullRequestURL = prRes.URL
	stored.ErrorCode = ""
	stored, err = u.promotions.Upsert(ctx, *stored)
	if err != nil {
		return Response{}, fmt.Errorf("persist open promotion: %w", err)
	}

	review := u.ensureReviewTicket(ctx, cmd, stored)
	return Response{
		Promotion:         review.Promotion,
		ReviewTrackerID:   review.TrackerID,
		ReviewTicketError: review.Problem,
	}, nil
}

func IsNotReady(err error) bool {
	return errors.Is(err, promotionlib.ErrNotReady) || errors.Is(err, promotionlib.ErrNotHeadRevision)
}
