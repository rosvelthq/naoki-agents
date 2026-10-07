package rewind

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/pendingask"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

// StopReasonRewound ends, in the new thread, a turn the cut left open (a
// message injected mid-turn): without it the fork would look busy forever.
const StopReasonRewound = "REWOUND"

// scanPage and scanRows bound the backwards search for the checkpoint: the
// newest turn_ended before the message.
const (
	scanPage = 200
	scanRows = 4000
)

// Notes for a conversation rewound without its code.
const (
	noteNoCheckpoint = "No code checkpoint before this message (older history, or a session without code), so only the conversation was rewound."
	noteNoRestorer   = "Code restore is not available here, so only the conversation was rewound."
	noteRestoreError = "Could not restore the code, so only the conversation was rewound."
)

// restoreSubjectRunes is how much of the undone message names the restore
// commit.
const restoreSubjectRunes = 60

// Execute undoes the session back to before cmd.MessageID: the conversation
// forks just before it and becomes the session's chat, and the code goes back
// to the commit the last turn before it ended on. Nothing is deleted: the old
// thread and every commit stay. The code restore never fails the rewind.
//
// It holds the send lease throughout, so no turn starts on the old thread
// while it is being replaced and none runs in the workspace while it is
// restored.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	tk, state, err := sessionlib.EnsureSession(ctx, u.tickets, u.sessionState, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	chat := *state.ChatThreadID
	if chat != cmd.ThreadID {
		return Response{}, fmt.Errorf("%w: thread is not the session's conversation", conversations.ErrNotFound)
	}
	org := tk.OrganizationID
	target, err := u.findTarget(ctx, org, chat, cmd)
	if err != nil {
		return Response{}, err
	}
	if err := u.ticketMembers.Add(ctx, cmd.TicketID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("add session member: %w", err)
	}

	leaseID, err := sessionlib.NewLeaseID()
	if err != nil {
		return Response{}, err
	}
	acquired, err := u.sessionState.AcquireSendLease(ctx, cmd.TicketID, cmd.AccountID, leaseID, u.leaseTimeout)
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
		_ = u.sessionState.ReleaseSendLease(context.WithoutCancel(ctx), cmd.TicketID, leaseID)
	}()
	if err := u.checkIdle(ctx, org, chat, cmd.TicketID); err != nil {
		return Response{}, err
	}

	forkAt, sha, err := u.checkpoint(ctx, org, chat, target.position)
	if err != nil {
		return Response{}, err
	}
	fork, err := u.conversations.ForkThread(ctx, conversations.ForkThread{
		OrganizationID: org, ThreadID: chat, AtPosition: forkAt, CreatedBy: &cmd.AccountID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("fork chat thread: %w", err)
	}
	if err := u.closeCutTurn(ctx, org, fork.ID); err != nil {
		u.discard(ctx, org, fork.ID)
		return Response{}, err
	}
	switched, err := u.sessionState.SwitchChatThread(ctx, cmd.TicketID, chat, fork.ID, leaseID)
	if err != nil || !switched {
		u.discard(ctx, org, fork.ID)
		if err != nil {
			return Response{}, fmt.Errorf("switch session chat thread: %w", err)
		}
		return Response{}, ticket.ErrBusy
	}

	typed := withoutDirectives(target.text)
	resp := Response{ThreadID: fork.ID, ForkedFromThreadID: chat, ForkedAtPosition: forkAt, DraftText: typed}
	resp.CodeRestored, resp.RestoredSHA, resp.CodeNote = u.restoreCode(ctx, cmd.TicketID, sha, typed)
	return resp, nil
}

type target struct {
	position int64
	text     string
}

// findTarget resolves the message in the chat's line (which spans the fork
// ancestors of earlier rewinds). A message outside the line, queued, or
// someone else's is not found; one that is not a user message is refused.
func (u *UseCase) findTarget(ctx context.Context, org, chat string, cmd Command) (target, error) {
	notFound := fmt.Errorf("%w: message is not one of yours in this session", conversations.ErrNotFound)
	m, err := u.conversations.GetMessage(ctx, conversations.GetMessage{OrganizationID: org, MessageID: cmd.MessageID})
	if errors.Is(err, conversations.ErrNotFound) || errors.Is(err, conversations.ErrInvalid) {
		return target{}, notFound
	}
	if err != nil {
		return target{}, err
	}
	if m.Position == nil {
		return target{}, notFound
	}
	// Positions are unique along a line, so the row at m's position in the
	// chat's history is m exactly when m belongs to that history.
	page, err := u.conversations.List(ctx, conversations.List{OrganizationID: org, ThreadID: chat, AfterPosition: *m.Position - 1, Limit: 1})
	if err != nil {
		return target{}, err
	}
	if len(page.Messages) == 0 || page.Messages[0].ID != m.ID {
		return target{}, notFound
	}
	if m.Type != conversations.TypeUser {
		return target{}, ticket.ErrNotUserMessage
	}
	if m.AccountID == nil || *m.AccountID != cmd.AccountID {
		return target{}, notFound
	}
	var view conversations.UserView
	if err := m.Payload.DecodeView(&view); err != nil {
		return target{}, err
	}
	return target{position: *m.Position, text: view.Text}, nil
}

// checkIdle refuses while anything is waiting on the current conversation: a
// queued message or an unanswered ask. A running turn holds the send lease,
// which the caller already took.
func (u *UseCase) checkIdle(ctx context.Context, org, chat, ticketID string) error {
	pending, err := u.sessionState.ListInboundPending(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("list pending inbound: %w", err)
	}
	if len(pending) > 0 {
		return ticket.ErrBusy
	}
	rows, err := u.conversations.Tail(ctx, conversations.Tail{OrganizationID: org, ThreadID: chat, MaxRows: u.maxMessages})
	if err != nil {
		return fmt.Errorf("list messages: %w", err)
	}
	if _, asking := pendingask.Find(rows, conversations.ThreadChat); asking {
		return ticket.ErrBusy
	}
	return nil
}

// checkpoint reads, walking back from the message at position p, where the
// fork cuts (the row just before it, 0 when there is none) and the commit to
// restore: the headSha of the newest turn_ended before it. An empty sha means
// no checkpoint — that turn_ended predates S1 or ran without a workspace, or
// there is none.
func (u *UseCase) checkpoint(ctx context.Context, org, chat string, p int64) (forkAt int64, sha string, err error) {
	before := p
	cut := false
	for scanned := 0; scanned < scanRows; {
		rows, err := u.conversations.Tail(ctx, conversations.Tail{OrganizationID: org, ThreadID: chat, MaxRows: scanPage, BeforePosition: before})
		if err != nil {
			return 0, "", fmt.Errorf("read history before message: %w", err)
		}
		if len(rows) == 0 || rows[0].Position == nil {
			break
		}
		if !cut {
			forkAt, cut = *rows[len(rows)-1].Position, true
		}
		for i := len(rows) - 1; i >= 0; i-- {
			if ended, ok := turnEnded(rows[i]); ok {
				return forkAt, ended.HeadSHA, nil
			}
		}
		scanned += len(rows)
		if len(rows) < scanPage {
			break
		}
		before = *rows[0].Position
	}
	return forkAt, "", nil
}

func turnEnded(m conversations.Message) (conversations.EventView, bool) {
	if m.Type != conversations.TypeEvent {
		return conversations.EventView{}, false
	}
	var v conversations.EventView
	if err := m.Payload.DecodeView(&v); err != nil || v.Kind != conversations.EventTurnEnded {
		return conversations.EventView{}, false
	}
	return v, true
}

// closeCutTurn ends, in the fork, a turn the cut left without its turn_ended.
func (u *UseCase) closeCutTurn(ctx context.Context, org, forkID string) error {
	st, err := u.conversations.ThreadState(ctx, conversations.GetThread{OrganizationID: org, ThreadID: forkID})
	if err != nil {
		return fmt.Errorf("fork state: %w", err)
	}
	if st.RunningTurnID == "" {
		return nil
	}
	payload, err := conversations.NewPayload(conversations.EventView{
		Kind: conversations.EventTurnEnded, Status: conversations.TurnInterrupted, StopReason: StopReasonRewound,
	}, nil)
	if err != nil {
		return err
	}
	turn := st.RunningTurnID
	if _, err := u.conversations.Append(ctx, conversations.Append{
		OrganizationID: org, ThreadID: forkID,
		Messages: []conversations.NewMessage{{Type: conversations.TypeEvent, TurnID: &turn, Payload: payload}},
	}); err != nil {
		return fmt.Errorf("end the cut turn: %w", err)
	}
	return nil
}

// discard archives a fork that did not become the session's chat. Best
// effort: an archived orphan is harmless, and the parent's forked event
// still names it.
func (u *UseCase) discard(ctx context.Context, org, forkID string) {
	archived := true
	_, _ = u.conversations.UpdateThread(context.WithoutCancel(ctx), conversations.UpdateThread{
		OrganizationID: org, ThreadID: forkID, Archived: &archived,
	})
}

// restoreCode puts the code back to sha, after the conversation already
// moved: whatever happens here is reported, never returned as an error.
func (u *UseCase) restoreCode(ctx context.Context, ticketID, sha, text string) (bool, string, string) {
	if sha == "" {
		return false, "", noteNoCheckpoint
	}
	if u.restorer == nil {
		return false, "", noteNoRestorer
	}
	res, err := u.restorer.RestoreCode(ctx, interfaces.SessionCodeRestoreRequest{
		TicketID: ticketID, SHA: sha, Message: RestoreMessage(text),
	})
	if err != nil {
		return false, "", noteRestoreError
	}
	if !res.Restored {
		note := res.Note
		if note == "" {
			note = noteRestoreError
		}
		return false, "", note
	}
	return true, sha, res.Note
}

// RestoreMessage is the restore commit's message: the first 60 characters of
// the undone message, on one line.
func RestoreMessage(text string) string {
	subject := []rune(strings.Join(strings.Fields(text), " "))
	if len(subject) > restoreSubjectRunes {
		subject = subject[:restoreSubjectRunes]
	}
	return "Restore to before: «" + strings.TrimSpace(string(subject)) + "»"
}

// withoutDirectives returns what the person typed: the client prepends a
// <naoki-directives> block to session messages, which must not come back into
// the composer nor into the restore commit's subject.
func withoutDirectives(text string) string {
	const open, close = "<naoki-directives>", "</naoki-directives>"
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, open) {
		return text
	}
	end := strings.Index(trimmed, close)
	if end < 0 {
		return text
	}
	return strings.TrimSpace(trimmed[end+len(close):])
}
