package library

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/threadwindow"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	messagebroadcast "naokiagents/service/core/application/usecases/tickets/resources/messages/create/library"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// ResolveSystemFunc builds the agentic system prompt for a turn.
type ResolveSystemFunc func(ctx context.Context, agentID, projectID string, repoLinkIDs []string, tk *ticket.Ticket) (string, error)

// Runtime contains the explicit port dependencies shared by agentic send and answer.
// It is constructed by each leaf use case and is not DI-registered.
type Runtime struct {
	Tickets          output.TicketRepository
	Trackers         output.TicketTrackerRepository
	Links            output.VCSRepositoryLinkRepository
	ResolveSystem    ResolveSystemFunc
	Agent            interfaces.AgenticAgentService
	Leases           output.AgenticThreadLeaseRepository
	Broadcast        interfaces.BroadcastService
	Attachments      interfaces.MessageAttachmentsService
	LLM              output.LLMClient
	Logger           output.Logger
	MaxMessages      int
	MaxHistoryTokens int
}

type PreparedTurn struct {
	History   []output.LLMMessage
	ProjectID string
}

type RunTurnInput struct {
	AccountID   string
	ThreadID    string
	Model       string
	Ticket      *ticket.Ticket
	Agent       *organization.Agent
	Prepared    PreparedTurn
	ReplyParent string
	LeaseID     string
}

func (r Runtime) PrepareTurn(ctx context.Context, tk *ticket.Ticket, agent *organization.Agent, threadID, model string) (PreparedTurn, error) {
	projectID := ""
	var repoLinkIDs []string
	if tracker, err := r.Trackers.GetByID(ctx, tk.TicketTrackerID); err == nil && tracker != nil {
		projectID = tracker.ProjectID
	}
	if projectID != "" && r.Links != nil {
		if rows, err := r.Links.ListByProjectWithRepo(ctx, projectID); err == nil {
			for _, row := range rows {
				repoLinkIDs = append(repoLinkIDs, row.Link.ID)
			}
		}
	}
	system, err := r.ResolveSystem(ctx, agent.ID, projectID, repoLinkIDs, tk)
	if err != nil {
		return PreparedTurn{}, fmt.Errorf("resolve system prompt: %w", err)
	}
	rows, err := threadwindow.Tail(ctx, r.Tickets, threadID, r.MaxMessages)
	if err != nil {
		return PreparedTurn{}, fmt.Errorf("list messages: %w", err)
	}
	history, err := sessionlib.MessagesToLLM(ctx, rows, r.Attachments, model)
	if err != nil {
		return PreparedTurn{}, fmt.Errorf("build history: %w", err)
	}
	history = sessionlib.RepairToolHistory(sessionlib.TruncateByTokens(history, r.MaxHistoryTokens))
	history = append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: system}}, history...)
	return PreparedTurn{History: history, ProjectID: projectID}, nil
}

func (r Runtime) RunTurn(ctx context.Context, in RunTurnInput) {
	r.runTurn(ctx, in, nil)
}

func (r Runtime) StreamRunTurn(ctx context.Context, in RunTurnInput) sessionlib.Stream {
	return func(yield func(sessionlib.StreamEvent) bool) {
		events := make(chan sessionlib.StreamEvent, 64)
		go r.runTurn(context.WithoutCancel(ctx), in, events)

		for ev := range events {
			if !yield(ev) {
				go func() {
					for range events {
					}
				}()
				return
			}
		}
	}
}

func (r Runtime) runTurn(ctx context.Context, in RunTurnInput, events chan<- sessionlib.StreamEvent) {
	if events != nil {
		defer close(events)
	}
	defer func() { _ = r.Leases.ReleaseAgenticSendLease(context.Background(), in.ThreadID, in.LeaseID) }()

	emit := func(ev sessionlib.StreamEvent) {
		if events != nil {
			events <- ev
		}
	}
	if events != nil {
		heartbeatStop := make(chan struct{})
		var heartbeatDone sync.WaitGroup
		heartbeatDone.Add(1)
		go func() {
			defer heartbeatDone.Done()
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-heartbeatStop:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					emit(sessionlib.StreamEvent{Kind: sessionlib.EventKeepalive})
					_ = r.Leases.TouchAgenticSendLease(context.Background(), in.ThreadID, in.LeaseID)
				}
			}
		}()
		defer func() {
			close(heartbeatStop)
			heartbeatDone.Wait()
		}()
	}

	agentID := in.Agent.ID
	var streamedContent strings.Builder
	persist := func(_ context.Context, msg output.LLMMessage, meta interfaces.MessageAppendMeta) error {
		_ = r.Leases.TouchAgenticSendLease(context.Background(), in.ThreadID, in.LeaseID)
		if msg.Role == output.LLMRoleAssistant && strings.TrimSpace(msg.Content) == "" && streamedContent.Len() > 0 {
			msg.Content = streamedContent.String()
		}
		if msg.Role == output.LLMRoleAssistant {
			streamedContent.Reset()
		}
		row, err := sessionlib.EncodeLLMMessage(msg, sessionlib.EncodeHint{
			HumanBody: meta.ResultHuman, NameByCallID: meta.NameByCallID, PreviewByCallID: meta.PreviewByCallID,
		})
		if err != nil {
			return err
		}
		row.ThreadID, row.ParentMessageID, row.Significance = in.ThreadID, &in.ReplyParent, DeriveSignificance(msg)
		if row.Author == ticket.AuthorAgent {
			row.AgentID = &agentID
		}
		id, createdAt, err := r.Tickets.CreateMessage(ctx, row)
		if err != nil {
			return err
		}
		row.ID, row.CreatedAt = id, createdAt
		r.Publish(ctx, in.Ticket.ID, row)
		return nil
	}
	result, err := r.Agent.RunTurn(ctx, interfaces.AgenticAgentTurnRequest{
		AccountID: in.AccountID, Agent: in.Agent, Ticket: in.Ticket, ProjectID: in.Prepared.ProjectID,
		Model: in.Model, History: in.Prepared.History, LLM: r.LLM,
		Events: interfaces.AgenticAgentTurnEvents{
			OnConversationAppend: persist,
			OnContentDelta: func(_ context.Context, delta string) {
				if strings.TrimSpace(delta) == "" {
					return
				}
				streamedContent.WriteString(delta)
				emit(sessionlib.StreamEvent{Kind: sessionlib.EventTextDelta, Delta: delta})
			},
			OnToolCallStarted: func(_ context.Context, callID, name string, args []byte) {
				emit(sessionlib.StreamEvent{
					Kind: sessionlib.EventToolCallStarted,
					ToolCallStarted: sessionlib.ToolCallStartedPayload{
						CallID: callID,
						Name:   name,
						Args:   args,
					},
				})
			},
			OnToolCallFinished: func(_ context.Context, callID, status, preview string) {
				emit(sessionlib.StreamEvent{
					Kind: sessionlib.EventToolCallFinished,
					ToolCallFinished: sessionlib.ToolCallFinishedPayload{
						CallID:  callID,
						Status:  status,
						Preview: preview,
					},
				})
			},
		},
	})
	if err == nil {
		doneMsg := result.FinalMessage
		if result.StopReason == "AWAITING_USER" {
			doneMsg = ""
		}
		emit(sessionlib.StreamEvent{
			Kind: sessionlib.EventDone,
			Done: sessionlib.DonePayload{
				StopReason:         result.StopReason,
				Message:            doneMsg,
				Tokens:             result.TokensUsed,
				CreditsScaled:      result.CreditsScaled,
				CreditsScaleFactor: result.CreditsScaleFactor,
				PlateTokens:        result.PlateTokensUsed,
				PlateCreditsScaled: result.PlateCreditsScaled,
			},
		})
		return
	}
	emit(sessionlib.ErrorStreamEvent(err))
	if r.Logger != nil {
		r.Logger.Log(domainlog.NewWarn("agentic turn failed",
			domainlog.Fields("thread_id", in.ThreadID, "ticket_id", in.Ticket.ID, "agent_id", agentID, "err", err.Error())))
	}
	note := ticket.Message{ThreadID: in.ThreadID, ParentMessageID: &in.ReplyParent, Author: ticket.AuthorSystem,
		Kind: ticket.MessageKindProse, Message: fmt.Sprintf("Agent turn failed: %v", err), Significance: ticket.SignificanceTurn}
	if id, createdAt, persistErr := r.Tickets.CreateMessage(ctx, note); persistErr == nil {
		note.ID, note.CreatedAt = id, createdAt
		r.Publish(ctx, in.Ticket.ID, note)
	}
}

func (r Runtime) Publish(ctx context.Context, ticketID string, m ticket.Message) {
	if r.Broadcast == nil {
		return
	}
	author := string(m.Author)
	if m.AccountID != nil && *m.AccountID != "" {
		author = *m.AccountID
	}
	envelope := messagebroadcast.MessageUpsert{TicketID: ticketID, ThreadID: m.ThreadID, MessageID: m.ID,
		MessageAuthor: author, MessageContent: m.Message, MessageCreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
		Significance: string(m.Significance)}
	if m.ParentMessageID != nil {
		envelope.ParentMessageID = *m.ParentMessageID
	}
	if m.AgentID != nil {
		envelope.AgentID = *m.AgentID
	}
	_ = r.Broadcast.Publish(ctx, envelope)
}

func NewLeaseID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate lease id: %w", err)
	}
	s := hex.EncodeToString(b[:])
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32], nil
}
