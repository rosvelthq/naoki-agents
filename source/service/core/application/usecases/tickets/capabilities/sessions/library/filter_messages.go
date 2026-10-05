package library

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	messagebroadcast "naokiagents/service/core/application/usecases/tickets/resources/messages/create/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// FilterOutMessageIDs drops rows whose IDs appear in skip (e.g. retracted inbound).
func FilterOutMessageIDs(rows []ticket.Message, skipIDs []string) []ticket.Message {
	if len(rows) == 0 || len(skipIDs) == 0 {
		return rows
	}
	skip := make(map[string]struct{}, len(skipIDs))
	for _, id := range skipIDs {
		if id != "" {
			skip[id] = struct{}{}
		}
	}
	if len(skip) == 0 {
		return rows
	}
	out := make([]ticket.Message, 0, len(rows))
	for _, m := range rows {
		if _, hide := skip[m.ID]; hide {
			continue
		}
		out = append(out, m)
	}
	return out
}

// FilterOutConversationRows keeps queued or cancelled inbound rows out of the
// provider history until the session state machine publishes them.
func FilterOutConversationRows(rows []conversations.Message, skipIDs []string) []conversations.Message {
	if len(rows) == 0 || len(skipIDs) == 0 {
		return rows
	}
	skip := make(map[string]struct{}, len(skipIDs))
	for _, id := range skipIDs {
		if id != "" {
			skip[id] = struct{}{}
		}
	}
	out := make([]conversations.Message, 0, len(rows))
	for _, row := range rows {
		if _, hidden := skip[row.ID]; !hidden {
			out = append(out, row)
		}
	}
	return out
}

// HiddenInboundMessageIDs are thr_messages linked to pending or cancelled inbound rows.
// Pending must not paint or enter LLM history until ClaimInboundPending.
func HiddenInboundMessageIDs(ctx context.Context, state output.SessionStateRepository, ticketID string) ([]string, error) {
	if state == nil || ticketID == "" {
		return nil, nil
	}
	cancelled, err := state.ListCancelledInboundMessageIDs(ctx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("list cancelled inbound messages: %w", err)
	}
	pending, err := state.ListPendingInboundMessageIDs(ctx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("list pending inbound messages: %w", err)
	}
	if len(cancelled) == 0 {
		return pending, nil
	}
	if len(pending) == 0 {
		return cancelled, nil
	}
	out := make([]string, 0, len(cancelled)+len(pending))
	out = append(out, cancelled...)
	out = append(out, pending...)
	return out, nil
}

func promoteClaimedInbound(
	ctx context.Context,
	tickets output.TicketRepository,
	broadcast interfaces.BroadcastService,
	ticketID string,
	rows []ticket.SessionInbound,
	attachments interfaces.MessageAttachmentsService,
	model string,
) ([]output.LLMMessage, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	ids := inboundMessageIDs(rows)
	if tickets != nil {
		at := time.Now().UTC()
		if err := tickets.PublishMessages(ctx, ids, at); err != nil {
			return nil, fmt.Errorf("publish inbound messages: %w", err)
		}
		for _, id := range ids {
			msg, err := tickets.GetMessageByID(ctx, id)
			if err != nil || msg == nil {
				continue
			}
			msg.PublishedAt = &at
			publishSessionMessage(ctx, broadcast, ticketID, *msg)
		}
	}
	return claimedInboundToLLM(ctx, tickets, attachments, model, rows)
}

func claimedInboundToLLM(
	ctx context.Context,
	tickets output.TicketRepository,
	attachments interfaces.MessageAttachmentsService,
	model string,
	rows []ticket.SessionInbound,
) ([]output.LLMMessage, error) {
	if !InboundRowsHaveAttachments(rows) || tickets == nil || attachments == nil {
		return inboundToLLMMessages(rows), nil
	}
	msgRows := make([]ticket.Message, 0, len(rows))
	for _, row := range rows {
		if row.MessageID == nil || *row.MessageID == "" {
			continue
		}
		msg, err := tickets.GetMessageByID(ctx, *row.MessageID)
		if err != nil {
			return nil, fmt.Errorf("get inbound message %s: %w", *row.MessageID, err)
		}
		if msg != nil {
			msgRows = append(msgRows, *msg)
		}
	}
	if len(msgRows) == 0 {
		return inboundToLLMMessages(rows), nil
	}
	return MessagesToLLM(ctx, msgRows, attachments, model)
}

func publishSessionMessage(ctx context.Context, broadcast interfaces.BroadcastService, ticketID string, m ticket.Message) {
	if broadcast == nil || ticketID == "" || m.ID == "" {
		return
	}
	author, accountID := string(m.Author), ""
	if m.AccountID != nil && *m.AccountID != "" {
		author, accountID = *m.AccountID, *m.AccountID
	}
	envelope := messagebroadcast.MessageUpsert{
		TicketID:         ticketID,
		ThreadID:         m.ThreadID,
		MessageID:        m.ID,
		MessageAuthor:    author,
		AccountID:        accountID,
		MessageContent:   m.Message,
		MessageCreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
		Significance:     string(m.Significance),
	}
	if m.PublishedAt != nil && !m.PublishedAt.IsZero() {
		envelope.MessageCreatedAt = m.PublishedAt.UTC().Format(time.RFC3339)
	}
	if m.ParentMessageID != nil {
		envelope.ParentMessageID = *m.ParentMessageID
	}
	if m.AgentID != nil {
		envelope.AgentID = *m.AgentID
	}
	_ = broadcast.Publish(ctx, envelope)
}

// PublishSessionMessage is the exported hook for enqueue and other session writers.
func PublishSessionMessage(ctx context.Context, broadcast interfaces.BroadcastService, ticketID string, m ticket.Message) {
	publishSessionMessage(ctx, broadcast, ticketID, m)
}

func inboundMessageIDs(rows []ticket.SessionInbound) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.MessageID != nil && *row.MessageID != "" {
			ids = append(ids, *row.MessageID)
		}
	}
	return ids
}

func inboundToLLMMessages(rows []ticket.SessionInbound) []output.LLMMessage {
	out := make([]output.LLMMessage, 0, len(rows))
	for _, row := range rows {
		text := strings.TrimSpace(row.Content)
		if text == "" {
			text = "(attachment)"
		}
		out = append(out, output.LLMMessage{Role: output.LLMRoleUser, Content: text})
	}
	return out
}

// ExtendPreparedHistoryForAfterTurn appends claimed after_turn user rows onto an
// already-synced in-memory history. Callers must keep prepared.History current
// during the prior turn (persist + mid-turn inject) so this can skip PrepareHistory.
func ExtendPreparedHistoryForAfterTurn(history []output.LLMMessage, claimed []ticket.SessionInbound) []output.LLMMessage {
	if len(claimed) == 0 {
		return history
	}
	return append(history, inboundToLLMMessages(claimed)...)
}

// InsertPreparedHistoryBeforeTrailingUser places claimed user rows immediately
// before the last USER message (typically the new send). Used when stranded
// inbound is claimed after PrepareRun already appended that send.
func InsertPreparedHistoryBeforeTrailingUser(history []output.LLMMessage, claimed []ticket.SessionInbound) []output.LLMMessage {
	msgs := inboundToLLMMessages(claimed)
	if len(msgs) == 0 {
		return history
	}
	insertAt := -1
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == output.LLMRoleUser {
			insertAt = i
			break
		}
	}
	if insertAt < 0 {
		return append(history, msgs...)
	}
	out := make([]output.LLMMessage, 0, len(history)+len(msgs))
	out = append(out, history[:insertAt]...)
	out = append(out, msgs...)
	out = append(out, history[insertAt:]...)
	return out
}

// DrainStrandedInboundPending claims and publishes all pending inbound for a
// ticket before a new send is written, so published_at / history stay in order.
func DrainStrandedInboundPending(
	ctx context.Context,
	sessionState output.SessionStateRepository,
	tickets output.TicketRepository,
	broadcast interfaces.BroadcastService,
	ticketID string,
) ([]ticket.SessionInbound, error) {
	if sessionState == nil {
		return nil, nil
	}
	rows, err := sessionState.ClaimAllInboundPending(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if _, err := promoteClaimedInbound(ctx, tickets, broadcast, ticketID, rows, nil, ""); err != nil {
		return nil, err
	}
	return rows, nil
}

// InboundRowsHaveAttachments is true when any claimed row carries attachment IDs.
// Those need MessagesToLLM / PrepareHistory so image parts are hydrated.
func InboundRowsHaveAttachments(rows []ticket.SessionInbound) bool {
	for _, row := range rows {
		if len(row.AttachmentIDs) > 0 {
			return true
		}
	}
	return false
}

// CompactPreparedHistory keeps the leading system message, then truncates and
// repairs tool pairing — same post-steps as PrepareHistory without a DB reload.
func CompactPreparedHistory(history []output.LLMMessage, maxTokens int) []output.LLMMessage {
	if len(history) == 0 {
		return history
	}
	var sys *output.LLMMessage
	rest := history
	if history[0].Role == output.LLMRoleSystem {
		s := history[0]
		sys = &s
		rest = history[1:]
	}
	rest = TruncateByTokens(rest, maxTokens)
	rest = RepairToolHistory(rest)
	if sys == nil {
		return rest
	}
	out := make([]output.LLMMessage, 0, 1+len(rest))
	out = append(out, *sys)
	return append(out, rest...)
}

func emitInboundInjected(emit func(StreamEvent), rows []ticket.SessionInbound) {
	if emit == nil {
		return
	}
	for _, row := range rows {
		msgID := ""
		if row.MessageID != nil {
			msgID = *row.MessageID
		}
		emit(StreamEvent{
			Kind: EventInboundInjected,
			InboundInjected: InboundInjectedPayload{
				InboundID: row.ID,
				MessageID: msgID,
				Content:   row.Content,
				Delivery:  string(row.Delivery),
			},
		})
	}
}
