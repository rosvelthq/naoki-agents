package library

import (
	"context"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/messageid"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// turnWriter owns the turn's row IDs and the order in which a row becomes visible.
// runOneAgentTurn keeps policy because it decides how the turn ends.
type turnWriter struct {
	tickets       output.TicketRepository
	conversations ConversationHistory
	publish       func(context.Context, string, ticket.Message)
	emit          func(StreamEvent)
	prepared      *PreparedRun

	streamedContent  strings.Builder
	journal          *ToolRoundJournal
	appendMeta       interfaces.MessageAppendMeta
	activeResponseID string
	messageIDErr     error
	assistantIDs     []string
	toolPersistIDs   map[string][]string
	toolFinishedIDs  map[string][]string
	// callOwners maps a call to the assistant row that made it. Chips are
	// announced when the tool starts executing, after that row was appended,
	// so the active response ID already belongs to the next response.
	callOwners map[string]string
	// persistErr is the first append failure. The agent loop returns it as its
	// own error, so the turn must not blame the provider for it.
	persistErr error
}

func newTurnWriter(tickets output.TicketRepository, conversations ConversationHistory, publish func(context.Context, string, ticket.Message), emit func(StreamEvent), prepared *PreparedRun) *turnWriter {
	return &turnWriter{
		tickets:         tickets,
		conversations:   conversations,
		publish:         publish,
		emit:            emit,
		prepared:        prepared,
		journal:         &ToolRoundJournal{},
		toolPersistIDs:  make(map[string][]string),
		toolFinishedIDs: make(map[string][]string),
		callOwners:      make(map[string]string),
	}
}

func (w *turnWriter) newMessageID() string {
	if w.messageIDErr != nil {
		return ""
	}
	id, err := messageid.New()
	if err != nil {
		w.messageIDErr = err
		return ""
	}
	return id
}

func (w *turnWriter) ensureResponseID() string {
	if w.activeResponseID == "" {
		w.activeResponseID = w.newMessageID()
	}
	return w.activeResponseID
}

func (w *turnWriter) popID(ids map[string][]string, key string) string {
	queue := ids[key]
	if len(queue) == 0 {
		return ""
	}
	id := queue[0]
	if len(queue) == 1 {
		delete(ids, key)
	} else {
		ids[key] = queue[1:]
	}
	return id
}

func (w *turnWriter) persistLLM(msg output.LLMMessage) error {
	if msg.Role == output.LLMRoleAssistant && strings.TrimSpace(msg.Content) == "" && w.streamedContent.Len() > 0 {
		msg.Content = w.streamedContent.String()
	}
	if msg.Role == output.LLMRoleAssistant {
		w.streamedContent.Reset()
	}
	human := w.appendMeta.ResultHuman
	if strings.HasPrefix(string(msg.Role), "tool:") && human == "" {
		human = "ok"
	}
	row, err := EncodeLLMMessage(msg, EncodeHint{
		HumanBody:       human,
		NameByCallID:    w.appendMeta.NameByCallID,
		PreviewByCallID: w.appendMeta.PreviewByCallID,
	})
	if err != nil {
		return err
	}
	row.ThreadID = w.prepared.ChatThreadID
	switch {
	case msg.Role == output.LLMRoleAssistant:
		if len(w.assistantIDs) > 0 {
			row.ID = w.assistantIDs[0]
			w.assistantIDs = w.assistantIDs[1:]
		} else {
			row.ID = w.newMessageID()
		}
	case strings.HasPrefix(string(msg.Role), "tool:"):
		callID := strings.TrimPrefix(string(msg.Role), "tool:")
		row.ID = w.popID(w.toolPersistIDs, callID)
		if row.ID == "" {
			row.ID = w.newMessageID()
		}
	}
	if w.messageIDErr != nil {
		return w.messageIDErr
	}
	id, at, err := w.tickets.CreateMessage(context.Background(), row)
	if err != nil {
		return err
	}
	row.ID = id
	row.CreatedAt = at
	w.publish(context.Background(), w.prepared.Ticket.ID, row)
	stored, err := w.conversations.GetMessage(context.Background(), conversations.GetMessage{
		OrganizationID: w.prepared.OrgID, ThreadID: w.prepared.ChatThreadID, MessageID: id,
	})
	if err != nil {
		return err
	}
	EmitCommitted(w.emit, stored)
	// Mirror DB append so after_turn chaining can skip full PrepareHistory.
	w.prepared.History = append(w.prepared.History, msg)
	return nil
}

func (w *turnWriter) flushJournal(msgs []output.LLMMessage) error {
	for _, msg := range msgs {
		if err := w.persistLLM(msg); err != nil {
			return err
		}
	}
	return nil
}

func (w *turnWriter) append(_ context.Context, msg output.LLMMessage, meta interfaces.MessageAppendMeta) error {
	w.appendMeta = meta
	if msg.Role == output.LLMRoleAssistant && strings.TrimSpace(msg.Content) == "" && w.streamedContent.Len() > 0 {
		msg.Content = w.streamedContent.String()
	}
	if msg.Role == output.LLMRoleAssistant {
		id := w.ensureResponseID()
		w.assistantIDs = append(w.assistantIDs, id)
		for _, call := range msg.ToolCalls {
			w.callOwners[call.ID] = id
		}
		w.activeResponseID = ""
		w.streamedContent.Reset()
	} else if strings.HasPrefix(string(msg.Role), "tool:") {
		callID := strings.TrimPrefix(string(msg.Role), "tool:")
		id := w.newMessageID()
		w.toolPersistIDs[callID] = append(w.toolPersistIDs[callID], id)
		w.toolFinishedIDs[callID] = append(w.toolFinishedIDs[callID], id)
	}
	err := w.messageIDErr
	if err == nil {
		err = w.flushJournal(w.journal.Push(msg))
	}
	if err != nil && w.persistErr == nil {
		w.persistErr = err
	}
	return err
}

func (w *turnWriter) delta(_ context.Context, delta string) {
	if strings.TrimSpace(delta) == "" {
		return
	}
	w.streamedContent.WriteString(delta)
	w.emit(StreamEvent{Kind: EventTextDelta, MessageID: w.ensureResponseID(), Delta: delta})
}

func (w *turnWriter) toolStarted(_ context.Context, callID, name string, args []byte, preview string) {
	owner, ok := w.callOwners[callID]
	if !ok {
		owner = w.ensureResponseID()
	}
	w.emit(StreamEvent{
		Kind:      EventToolCallStarted,
		MessageID: owner,
		ToolCallStarted: ToolCallStartedPayload{
			CallID:  callID,
			Name:    name,
			Args:    args,
			Preview: preview,
		},
	})
}

func (w *turnWriter) toolFinished(_ context.Context, callID, status, preview string) {
	// Call IDs are unique within one response, not within a thread.
	delete(w.callOwners, callID)
	w.emit(StreamEvent{
		Kind:      EventToolCallFinished,
		MessageID: w.popID(w.toolFinishedIDs, callID),
		ToolCallFinished: ToolCallFinishedPayload{
			CallID:  callID,
			Status:  status,
			Preview: preview,
		},
	})
}

func (w *turnWriter) takeOpenAssistant() error {
	return w.flushJournal(w.journal.TakeOpenAssistant())
}

func (w *turnWriter) seal() error {
	return w.flushJournal(w.journal.Seal())
}
