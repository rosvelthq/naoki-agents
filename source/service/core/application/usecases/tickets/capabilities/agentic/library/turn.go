package library

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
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

func (r Runtime) PrepareTurn(ctx context.Context, tk *ticket.Ticket, agent *organization.Agent, threadID string) (PreparedTurn, error) {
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
	rows, _, err := r.Tickets.ListMessages(ctx, threadID, 0, r.MaxMessages)
	if err != nil {
		return PreparedTurn{}, fmt.Errorf("list messages: %w", err)
	}
	history := make([]output.LLMMessage, 0, len(rows)+2)
	for _, row := range rows {
		if msg, ok := sessionlib.DecodeMessage(row); ok {
			history = append(history, msg)
		}
	}
	history = sessionlib.RepairToolHistory(sessionlib.TruncateByTokens(history, r.MaxHistoryTokens))
	history = append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: system}}, history...)
	return PreparedTurn{History: history, ProjectID: projectID}, nil
}

func (r Runtime) RunTurn(ctx context.Context, in RunTurnInput) {
	defer func() { _ = r.Leases.ReleaseAgenticSendLease(context.Background(), in.ThreadID, in.LeaseID) }()
	agentID := in.Agent.ID
	persist := func(_ context.Context, msg output.LLMMessage, meta interfaces.MessageAppendMeta) error {
		_ = r.Leases.TouchAgenticSendLease(context.Background(), in.ThreadID, in.LeaseID)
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
	_, err := r.Agent.RunTurn(ctx, interfaces.AgenticAgentTurnRequest{
		AccountID: in.AccountID, Agent: in.Agent, Ticket: in.Ticket, ProjectID: in.Prepared.ProjectID,
		Model: in.Model, History: in.Prepared.History, LLM: r.LLM,
		Events: interfaces.AgenticAgentTurnEvents{OnConversationAppend: persist},
	})
	if err == nil {
		return
	}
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
