package ticketloop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	mergeevents "naokiagents/service/core/application/library/agentloop"
	"naokiagents/service/core/application/library/messageappend"
	"naokiagents/service/core/application/library/ticketthreads"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	agenticlib "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/library"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	messagebroadcast "naokiagents/service/core/application/usecases/tickets/resources/messages/create/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// RunMarker identifies one job-log attempt on the SYSTEM transcript.
// Format: <!-- nkjob:{jobLogId}@{jobId} -->
func RunMarker(jobLogID, jobID string) string {
	return fmt.Sprintf("<!-- nkjob:%s@%s -->", strings.TrimSpace(jobLogID), strings.TrimSpace(jobID))
}

// EnsureJobParent creates the top-level SYSTEM message a job hang replies off.
// Callers keep the returned parentID for replies and SealJobParent — create → reply → update.
func EnsureJobParent(
	ctx context.Context,
	tickets output.TicketRepository,
	broadcast interfaces.BroadcastService,
	ticketID, marker, baseBody string,
) (threadID, parentID string, err error) {
	if tickets == nil {
		return "", "", fmt.Errorf("job parent: tickets repository is required")
	}
	if strings.TrimSpace(ticketID) == "" || strings.TrimSpace(marker) == "" {
		return "", "", fmt.Errorf("job parent: ticket id and marker are required")
	}
	base := strings.TrimSpace(baseBody)
	if base == "" {
		base = "at base"
	}
	thread, err := ticketthreads.FindOrCreateSystem(ctx, tickets, ticketID)
	if err != nil {
		return "", "", fmt.Errorf("job parent: system thread: %w", err)
	}
	row := ticket.Message{
		ThreadID:     thread.ID,
		Author:       ticket.AuthorAgent,
		Kind:         ticket.MessageKindProse,
		Message:      marker + "\n" + base,
		Significance: ticket.SignificanceTurn,
	}
	id, createdAt, err := tickets.CreateMessage(ctx, row)
	if err != nil {
		return "", "", fmt.Errorf("job parent: create: %w", err)
	}
	row.ID, row.CreatedAt = id, createdAt
	publishMessage(ctx, broadcast, ticketID, row)
	return thread.ID, id, nil
}

// SystemReplyEvents mirrors agentic turn persistence: EncodeLLMMessage + parent_message_id
// + DeriveSignificance + CreateMessage + MessageUpsert broadcast (L-MSG-02: SYSTEM allows replies).
func SystemReplyEvents(
	tickets output.TicketRepository,
	broadcast interfaces.BroadcastService,
	ticketID, threadID, parentID string,
	tools []agentloopsvc.Tool,
) agentloopsvc.RunEvents {
	if tickets == nil || parentID == "" || threadID == "" {
		return agentloopsvc.RunEvents{}
	}
	toolIndex := make(map[string]messageappend.ToolPreviewer, len(tools))
	for _, tool := range tools {
		toolIndex[tool.Schema().Name] = tool
	}
	metaBuilder := messageappend.New(toolIndex)
	parent := parentID
	return agentloopsvc.RunEvents{
		OnConversationAppend: func(ctx context.Context, msg output.LLMMessage) error {
			metaBuilder.Observe(msg)
			meta := metaBuilder.Meta("")
			human := meta.ResultHuman
			if strings.HasPrefix(string(msg.Role), "tool:") && human == "" {
				human = "ok"
			}
			row, err := sessionlib.EncodeLLMMessage(msg, sessionlib.EncodeHint{
				HumanBody:       human,
				NameByCallID:    meta.NameByCallID,
				PreviewByCallID: meta.PreviewByCallID,
			})
			if err != nil {
				return err
			}
			row.ThreadID = threadID
			row.ParentMessageID = &parent
			row.Significance = agenticlib.DeriveSignificance(msg)
			id, createdAt, err := tickets.CreateMessage(ctx, row)
			if err != nil {
				return fmt.Errorf("system reply: %w", err)
			}
			row.ID, row.CreatedAt = id, createdAt
			publishMessage(ctx, broadcast, ticketID, row)
			return nil
		},
	}
}

// MergeBroadcastAndReplies chains live job broadcast with durable SYSTEM replies.
func MergeBroadcastAndReplies(broadcast, replies agentloopsvc.RunEvents) *agentloopsvc.RunEvents {
	return mergeevents.MergeRunEvents(broadcast, replies)
}

// SealJobParent rewrites the parent body (required for “edit parent when done”).
func SealJobParent(
	ctx context.Context,
	tickets output.TicketRepository,
	broadcast interfaces.BroadcastService,
	ticketID, threadID, parentID, marker, body string,
) error {
	if tickets == nil || parentID == "" {
		return nil
	}
	body = strings.TrimSpace(body)
	if body == "" {
		body = strings.TrimSpace(marker) + "\nDone"
	}
	if marker != "" && !strings.Contains(body, marker) {
		body = marker + "\n" + body
	}
	if err := tickets.UpdateMessageContent(ctx, parentID, body); err != nil {
		return fmt.Errorf("seal job parent: %w", err)
	}
	publishMessage(ctx, broadcast, ticketID, ticket.Message{
		ID:           parentID,
		ThreadID:     threadID,
		Author:       ticket.AuthorAgent,
		Kind:         ticket.MessageKindProse,
		Message:      body,
		Significance: ticket.SignificanceTurn,
		CreatedAt:    time.Now().UTC(),
	})
	return nil
}

func publishMessage(ctx context.Context, broadcast interfaces.BroadcastService, ticketID string, m ticket.Message) {
	if broadcast == nil {
		return
	}
	envelope := messagebroadcast.MessageUpsert{
		TicketID:         ticketID,
		ThreadID:         m.ThreadID,
		MessageID:        m.ID,
		MessageAuthor:    string(m.Author),
		MessageContent:   m.Message,
		MessageCreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
		Significance:     string(m.Significance),
	}
	if m.ParentMessageID != nil {
		envelope.ParentMessageID = *m.ParentMessageID
	}
	if m.AccountID != nil {
		envelope.AccountID = *m.AccountID
	}
	_ = broadcast.Publish(ctx, envelope)
}
