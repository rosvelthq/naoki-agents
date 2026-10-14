package fork

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"naokiagents/service/core/application/library/execbranch"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	sessioncreate "naokiagents/service/core/application/usecases/tickets/resources/sessions/create/library"
	createbroadcast "naokiagents/service/core/application/usecases/tickets/resources/tickets/create/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

const forkSuffix = " (fork)"

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	origin, state, err := sessionlib.EnsureSession(ctx, u.tickets, u.sessionState, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	chat := *state.ChatThreadID
	if chat != cmd.ThreadID {
		return Response{}, fmt.Errorf("%w: thread is not the session's conversation", conversations.ErrNotFound)
	}
	if err := u.members.Add(ctx, origin.ID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("add session member: %w", err)
	}

	leaseID, err := sessionlib.NewLeaseID()
	if err != nil {
		return Response{}, err
	}
	acquired, err := u.sessionState.AcquireSendLease(ctx, origin.ID, cmd.AccountID, leaseID, u.leaseTimeout)
	if err != nil {
		return Response{}, err
	}
	switch acquired {
	case ticket.SessionLeaseAcquired:
	case ticket.SessionLeaseBusy:
		return Response{}, ticket.ErrBusy
	default:
		return Response{}, fmt.Errorf("%w: session state not found", ticket.ErrInvalidSession)
	}
	defer func() {
		_ = u.sessionState.ReleaseSendLease(context.WithoutCancel(ctx), origin.ID, leaseID)
	}()
	pending, err := u.sessionState.ListInboundPending(ctx, origin.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list pending inbound: %w", err)
	}
	if len(pending) > 0 {
		return Response{}, ticket.ErrBusy
	}

	turn, err := u.turns.ResolveFinishedTurn(ctx, origin.OrganizationID, chat, cmd.TurnID)
	if err != nil {
		return Response{}, err
	}
	tracker, err := u.trackers.GetByID(ctx, origin.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return Response{}, fmt.Errorf("%w: tracker not found", ticket.ErrNotFound)
	}

	created, err := sessioncreate.CreateTicket(ctx, u.tickets, u.members, sessioncreate.Input{
		TrackerID: origin.TicketTrackerID, AccountID: cmd.AccountID, Name: forkName(origin.Name),
	})
	if err != nil {
		return Response{}, err
	}
	cleanup := func(cause error, childID string) (Response, error) {
		if childID != "" {
			archived := true
			_, _ = u.conversations.UpdateThread(context.WithoutCancel(ctx), conversations.UpdateThread{
				OrganizationID: origin.OrganizationID, ThreadID: childID, Archived: &archived,
			})
		}
		if deleteErr := u.tickets.Delete(context.WithoutCancel(ctx), created.ID); deleteErr != nil {
			slog.Error("delete partial fork session", "ticket", created.ID, "err", deleteErr)
		}
		return Response{}, cause
	}

	if _, err := u.tickets.AddRelation(ctx, ticket.Relation{
		FromTicketID: created.ID, ToTicketID: origin.ID, Type: ticket.RelationForkedFrom, TurnID: cmd.TurnID,
	}); err != nil {
		return cleanup(fmt.Errorf("add fork relation: %w", err), "")
	}
	targetTicketID := created.ID
	child, err := u.conversations.ForkThread(ctx, conversations.ForkThread{
		OrganizationID: origin.OrganizationID, ThreadID: chat, AtPosition: turn.Position,
		CreatedBy: &cmd.AccountID, TargetTicketID: &targetTicketID,
	})
	if err != nil {
		return cleanup(fmt.Errorf("fork chat thread: %w", err), "")
	}
	if err := u.sessionState.Ensure(ctx, created.ID, child.ID); err != nil {
		return cleanup(fmt.Errorf("ensure fork session state: %w", err), child.ID)
	}

	branch := execbranch.Name(created.ID)
	headSHA := u.createBranches(ctx, tracker.ProjectID, created.ID, turn.HeadSHA)
	_ = u.broadcast.Publish(ctx, createbroadcast.TicketCreated{Tracker: origin.TicketTrackerID, TicketID: created.ID})
	return Response{TicketID: created.ID, ChatThreadID: child.ID, Name: created.Name, Branch: branch, HeadSHA: headSHA}, nil
}

func forkName(origin string) string {
	base := []rune(strings.TrimSpace(origin))
	suffix := []rune(forkSuffix)
	limit := sessioncreate.MaxNameRunes - len(suffix)
	if len(base) > limit {
		base = base[:limit]
	}
	return string(base) + forkSuffix
}

func (u *UseCase) createBranches(ctx context.Context, projectID, ticketID, sha string) string {
	branch := execbranch.Name(ticketID)
	if sha == "" {
		slog.Info("fork session has no code checkpoint; using repository defaults", "ticket", ticketID)
		return ""
	}
	links, err := u.links.ListByProjectWithRepo(ctx, projectID)
	if err != nil {
		slog.Warn("list repositories for fork branch", "ticket", ticketID, "err", err)
		return ""
	}
	created := false
	for _, row := range links {
		owner, repo, err := execbranch.SplitFullName(row.Repository.FullName)
		if err != nil {
			slog.Warn("skip invalid repository for fork branch", "ticket", ticketID, "repository", row.Repository.FullName, "err", err)
			continue
		}
		installationRID := row.Repository.InstallationRID
		if installationRID == "" {
			installation, err := u.installations.GetByID(ctx, row.Repository.InstallationID)
			if err != nil || installation == nil || installation.InstallationRID == "" {
				slog.Warn("resolve installation for fork branch", "ticket", ticketID, "repository", row.Repository.FullName, "err", err)
				continue
			}
			installationRID = installation.InstallationRID
		}
		provider, err := u.vcs.ForInstallation(ctx, installationRID)
		if err != nil {
			slog.Warn("resolve provider for fork branch", "ticket", ticketID, "repository", row.Repository.FullName, "err", err)
			continue
		}
		if err := provider.CreateBranch(ctx, owner, repo, branch, sha); err != nil {
			slog.Warn("repository rejected fork checkpoint", "ticket", ticketID, "repository", row.Repository.FullName, "sha", sha, "err", err)
			continue
		}
		created = true
	}
	if !created {
		slog.Info("no repository accepted fork checkpoint; using repository defaults", "ticket", ticketID, "sha", sha)
		return ""
	}
	return sha
}
