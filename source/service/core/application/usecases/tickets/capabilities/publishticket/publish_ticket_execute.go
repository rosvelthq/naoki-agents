package publishticket

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID == "" {
		return Response{}, fmt.Errorf("ticketID is required")
	}

	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	prs, err := u.pullRequests.ListByTicketID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("list ticket pull requests: %w", err)
	}

	var merged []int
	var open int
	for _, pr := range prs {
		if pr.State == ticket.PullRequestMerged {
			continue
		}
		if pr.State == ticket.PullRequestClosed {
			continue
		}
		open++

		owner, repoName, err := splitFullName(pr.RepoFullName)
		if err != nil {
			return Response{}, err
		}
		provider, err := u.vcs.ForInstallation(ctx, pr.InstallationID)
		if err != nil {
			return Response{}, fmt.Errorf("resolve vcs provider: %w", err)
		}
		if err := provider.MergePR(ctx, owner, repoName, pr.PRNumber, vcs.MergeMethodSquash); err != nil {
			return Response{}, fmt.Errorf("merge PR %s#%d: %w", pr.RepoFullName, pr.PRNumber, err)
		}
		if err := u.pullRequests.SetState(ctx, cmd.TicketID, pr.RepoFullName, pr.PRNumber, ticket.PullRequestMerged); err != nil {
			return Response{}, fmt.Errorf("mark PR %s#%d merged: %w", pr.RepoFullName, pr.PRNumber, err)
		}
		merged = append(merged, pr.PRNumber)
	}

	if open == 0 {
		return Response{}, fmt.Errorf("ticket %s has no open pull request to publish", cmd.TicketID)
	}

	resp := Response{TicketID: cmd.TicketID, MergedPRs: merged}

	automatic := ticket.AgenticAutomatic
	if _, err := u.ticketMove.Move(ctx, cmd.TicketID, ticket.MoveCommand{
		Status:    ticket.StatusDone,
		Substatus: string(ticket.StatusDone),
		Agentic:   &automatic,
		Actor:     ticket.Actor{Kind: ticket.ActorIdentity, Name: "publish"},
		Reason:    "manual publish: merged pull request(s)",
	}); err != nil {
		return resp, fmt.Errorf("ticket %s: move done after merge (reconcile manually): %w", cmd.TicketID, err)
	}
	resp.MovedToDone = true
	return resp, nil
}

func splitFullName(full string) (owner, name string, err error) {
	full = strings.TrimSpace(full)
	i := strings.IndexByte(full, '/')
	if i <= 0 || i >= len(full)-1 {
		return "", "", fmt.Errorf("invalid repo full name %q (want owner/name)", full)
	}
	return full[:i], full[i+1:], nil
}
