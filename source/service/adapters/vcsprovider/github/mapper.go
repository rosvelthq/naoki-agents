package github

import (
	"naokiagents/service/core/domain/vcs"

	gh "github.com/google/go-github/v68/github"
)

func mapCommit(rc *gh.RepositoryCommit) *vcs.Commit {
	if rc == nil {
		return nil
	}
	c := &vcs.Commit{
		SHA:     rc.GetSHA(),
		Message: rc.GetCommit().GetMessage(),
	}
	if author := rc.GetCommit().GetAuthor(); author != nil {
		c.Author = vcs.Identity{
			Name:  author.GetName(),
			Email: author.GetEmail(),
		}
		if !author.GetDate().Time.IsZero() {
			c.Timestamp = author.GetDate().Time
		}
	}
	return c
}

func mapPullRequest(pr *gh.PullRequest) *vcs.PullRequest {
	if pr == nil {
		return nil
	}
	result := &vcs.PullRequest{
		Number:         pr.GetNumber(),
		Title:          pr.GetTitle(),
		Body:           pr.GetBody(),
		State:          mapPRState(pr),
		MergeableState: pr.GetMergeableState(),
		HTMLURL:        pr.GetHTMLURL(),
		CreatedAt:      pr.GetCreatedAt().Time,
		UpdatedAt:      pr.GetUpdatedAt().Time,
	}
	if head := pr.GetHead(); head != nil {
		result.HeadBranch = head.GetRef()
	}
	if base := pr.GetBase(); base != nil {
		result.BaseBranch = base.GetRef()
	}
	if user := pr.GetUser(); user != nil {
		result.Author = vcs.Identity{
			Name: user.GetLogin(),
		}
	}
	return result
}

func mapPRState(pr *gh.PullRequest) vcs.PRState {
	if pr.GetMerged() {
		return vcs.PRStateMerged
	}
	if pr.GetDraft() {
		return vcs.PRStateDraft
	}
	switch pr.GetState() {
	case "closed":
		return vcs.PRStateClosed
	default:
		return vcs.PRStateOpen
	}
}

func mapFileStatus(status string) vcs.FileStatus {
	switch status {
	case "added":
		return vcs.FileStatusAdded
	case "removed":
		return vcs.FileStatusRemoved
	case "renamed":
		return vcs.FileStatusRenamed
	default:
		return vcs.FileStatusModified
	}
}

func mapReview(r *gh.PullRequestReview) vcs.Review {
	review := vcs.Review{
		ID:    r.GetID(),
		State: mapReviewState(r.GetState()),
		Body:  r.GetBody(),
	}
	if user := r.GetUser(); user != nil {
		review.Author = vcs.Identity{
			Name: user.GetLogin(),
		}
	}
	if submitted := r.GetSubmittedAt(); !submitted.Time.IsZero() {
		review.CreatedAt = submitted.Time
	}
	return review
}

func mapIssue(i *gh.Issue) *vcs.Issue {
	if i == nil {
		return nil
	}
	labels := make([]string, 0, len(i.Labels))
	for _, l := range i.Labels {
		if name := l.GetName(); name != "" {
			labels = append(labels, name)
		}
	}
	state := vcs.IssueStateOpen
	if i.GetState() == "closed" {
		state = vcs.IssueStateClosed
	}
	issue := &vcs.Issue{
		Number:    i.GetNumber(),
		Title:     i.GetTitle(),
		Body:      i.GetBody(),
		State:     state,
		Labels:    labels,
		CreatedAt: i.GetCreatedAt().Time,
		UpdatedAt: i.GetUpdatedAt().Time,
	}
	if user := i.GetUser(); user != nil {
		issue.Author = vcs.Identity{Name: user.GetLogin()}
	}
	return issue
}

func mapIssueComment(c *gh.IssueComment) vcs.IssueComment {
	comment := vcs.IssueComment{
		ID:        c.GetID(),
		Body:      c.GetBody(),
		CreatedAt: c.GetCreatedAt().Time,
		UpdatedAt: c.GetUpdatedAt().Time,
	}
	if user := c.GetUser(); user != nil {
		comment.Author = vcs.Identity{Name: user.GetLogin()}
	}
	return comment
}

func mapCreatedRepo(repo *gh.Repository) *vcs.CreatedRepo {
	if repo == nil {
		return nil
	}
	return &vcs.CreatedRepo{
		RepoID:        repo.GetID(),
		FullName:      repo.GetFullName(),
		DefaultBranch: repo.GetDefaultBranch(),
		Private:       repo.GetPrivate(),
		HTMLURL:       repo.GetHTMLURL(),
	}
}

func mapReviewState(state string) vcs.ReviewState {
	switch state {
	case "APPROVED":
		return vcs.ReviewStateApproved
	case "CHANGES_REQUESTED":
		return vcs.ReviewStateChangesRequested
	default:
		return vcs.ReviewStateCommented
	}
}
