package library

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/messageid"
	"naokiagents/service/core/application/library/referencehints"
	"naokiagents/service/core/application/library/sessionworkspace"
	"naokiagents/service/core/application/library/threadprompt"
	"naokiagents/service/core/application/library/threadturn"
	agentlooptools "naokiagents/service/core/application/library/tools"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	messagebroadcast "naokiagents/service/core/application/usecases/tickets/resources/messages/create/library"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// ResolveSystemFunc builds the agentic system prompt for a turn.
type ResolveSystemFunc func(ctx context.Context, agentID, projectID string, repoLinkIDs []string, tk *ticket.Ticket) (string, error)

// Runtime contains the explicit port dependencies shared by agentic send and answer.
// It is constructed by each leaf use case and is not DI-registered.
type Runtime struct {
	Tickets          output.TicketRepository
	Conversations    sessionlib.ConversationHistory
	Trackers         output.TicketTrackerRepository
	Links            output.VCSRepositoryLinkRepository
	ResolveSystem    ResolveSystemFunc
	Agent            interfaces.AgenticAgentService
	Leases           output.AgenticThreadLeaseRepository
	TurnGate         interfaces.TurngateService
	Broadcast        interfaces.BroadcastService
	Attachments      interfaces.MessageAttachmentsService
	LLM              output.LLMClient
	Logger           output.Logger
	Environments     output.EnvironmentRepository
	Provider         agentlooptools.Provisioner
	MaxMessages      int
	MaxHistoryTokens int
	referenceHost    func(ticketID string) referencehints.Host
}

type PreparedTurn struct {
	History          []output.LLMMessage
	ProjectID        string
	OrgID            string
	ThreadID         string
	InitialCommitted []conversations.Message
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
	rows, err := r.Conversations.Tail(ctx, conversations.Tail{
		OrganizationID: tk.OrganizationID, ThreadID: threadID, MaxRows: r.MaxMessages,
	})
	if err != nil {
		return PreparedTurn{}, fmt.Errorf("list messages: %w", err)
	}
	historyRows, err := r.Conversations.BuildLLMHistory(ctx, rows, interfaces.HistoryOptions{Attachments: r.Attachments, Model: model})
	if err != nil {
		return PreparedTurn{}, fmt.Errorf("build history: %w", err)
	}
	historyRows = sessionlib.TruncateByTokens(historyRows, r.MaxHistoryTokens)
	promptState, err := threadprompt.Load(ctx, r.Conversations, tk.OrganizationID, threadID, rows)
	if err != nil {
		return PreparedTurn{}, err
	}
	system = threadprompt.Apply(system, promptState)
	system = r.applyReferenceHints(ctx, system, historyRows, tk.ID)
	historyRows = append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: system}}, historyRows...)
	return PreparedTurn{History: historyRows, ProjectID: projectID, OrgID: tk.OrganizationID, ThreadID: threadID}, nil
}

func (r Runtime) applyReferenceHints(ctx context.Context, system string, history []output.LLMMessage, ticketID string) string {
	latest := ""
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == output.LLMRoleUser {
			latest = history[i].Content
			break
		}
	}
	refs := referencehints.Parse(latest)
	if len(refs) == 0 {
		return system
	}
	var host referencehints.Host
	if r.referenceHost != nil {
		host = r.referenceHost(ticketID)
	} else {
		if r.Environments == nil || r.Provider == nil {
			return system
		}
		host = agentlooptools.NewHost(r.Provider, sessionworkspace.NewGroup(ticketID, r.Environments))
	}
	resolved, stats, err := (referencehints.Resolver{}).Resolve(ctx, host, refs)
	if r.Logger != nil {
		r.Logger.Log(domainlog.NewInfo("reference hints resolved", domainlog.Fields(
			"refs", stats.Refs,
			"candidates", stats.Candidates,
			"ms", stats.Duration.Milliseconds(),
			"timed_out", stats.TimedOut,
		)))
	}
	if err != nil {
		return system
	}
	section := referencehints.Prompt(resolved)
	if section == "" {
		return system
	}
	return system + "\n\n" + section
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
		defer func() { events <- sessionlib.StreamEvent{Kind: sessionlib.EventStreamEnd} }()
	}
	defer func() { _ = r.Leases.ReleaseAgenticSendLease(context.Background(), in.ThreadID, in.LeaseID) }()
	endGate := func() {}
	if r.TurnGate != nil {
		ctx, endGate = r.TurnGate.Begin(ctx, in.ThreadID)
	}
	defer endGate()

	marker, err := threadturn.Current(ctx, r.Conversations, in.Prepared.OrgID, in.ThreadID)
	if err != nil {
		if events != nil {
			events <- sessionlib.ErrorStreamEvent(err)
		}
		return
	}

	emit := func(ev sessionlib.StreamEvent) {
		if events != nil {
			if ev.Kind != sessionlib.EventStreamEnd && ev.TurnID == "" {
				ev.TurnID = marker.ID
			}
			events <- ev
		}
	}
	for _, row := range in.Prepared.InitialCommitted {
		emitCommitted(emit, row)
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
	activeResponseID := ""
	var messageIDErr error
	toolResultIDs := make(map[string]string)
	ensureResponseID := func() string {
		if activeResponseID == "" && messageIDErr == nil {
			activeResponseID, messageIDErr = messageid.New()
		}
		return activeResponseID
	}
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
		switch {
		case msg.Role == output.LLMRoleAssistant:
			row.ID = ensureResponseID()
			activeResponseID = ""
		case strings.HasPrefix(string(msg.Role), "tool:"):
			callID := strings.TrimPrefix(string(msg.Role), "tool:")
			row.ID, messageIDErr = messageid.New()
			toolResultIDs[callID] = row.ID
		}
		if messageIDErr != nil {
			return messageIDErr
		}
		id, createdAt, err := r.Tickets.CreateMessage(ctx, row)
		if err != nil {
			return err
		}
		row.ID, row.CreatedAt = id, createdAt
		r.Publish(ctx, in.Ticket.ID, row)
		stored, err := r.Conversations.GetMessage(context.Background(), conversations.GetMessage{
			OrganizationID: in.Prepared.OrgID, ThreadID: in.ThreadID, MessageID: id,
		})
		if err != nil {
			return err
		}
		emitCommitted(emit, stored)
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
				emit(sessionlib.StreamEvent{Kind: sessionlib.EventTextDelta, MessageID: ensureResponseID(), Delta: delta})
			},
			OnToolCallStarted: func(_ context.Context, callID, name string, args []byte, preview string) {
				emit(sessionlib.StreamEvent{
					Kind:      sessionlib.EventToolCallStarted,
					MessageID: ensureResponseID(),
					ToolCallStarted: sessionlib.ToolCallStartedPayload{
						CallID:  callID,
						Name:    name,
						Args:    args,
						Preview: preview,
					},
				})
			},
			OnToolCallFinished: func(_ context.Context, callID, status, preview string) {
				emit(sessionlib.StreamEvent{
					Kind:      sessionlib.EventToolCallFinished,
					MessageID: toolResultIDs[callID],
					ToolCallFinished: sessionlib.ToolCallFinishedPayload{
						CallID:  callID,
						Status:  status,
						Preview: preview,
					},
				})
			},
			ShouldStop: func(c context.Context) (bool, error) {
				return threadturn.ShouldStop(c, r.Conversations, in.Prepared.OrgID, in.ThreadID, marker.Position)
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
		text := threadturn.FailureNotice(result.ProviderErr)
		if errors.Is(result.ProviderErr, output.ErrLLMContextTooLong) {
			text = threadturn.ContextTooLongNotice
		}
		if errors.Is(result.ProviderErr, output.ErrLLMProviderNotConfigured) {
			text = threadturn.ProviderNotConfiguredNotice
		}
		if text != "" {
			if row, noticeErr := threadturn.Notice(context.WithoutCancel(ctx), r.Conversations, in.Prepared.OrgID, in.ThreadID, marker, text); noticeErr == nil {
				emitCommitted(emit, row)
			}
		}
		r.finishTurn(context.WithoutCancel(ctx), in.Prepared, marker, result.StopReason, false, emit)
		return
	}
	emit(sessionlib.ErrorStreamEvent(err))
	text := threadturn.FailureNotice(err)
	if errors.Is(err, output.ErrLLMProviderNotConfigured) {
		text = threadturn.ProviderNotConfiguredNotice
	}
	if text != "" {
		if row, noticeErr := threadturn.Notice(context.WithoutCancel(ctx), r.Conversations, in.Prepared.OrgID, in.ThreadID, marker, text); noticeErr == nil {
			emitCommitted(emit, row)
		}
	}
	r.finishTurn(context.WithoutCancel(ctx), in.Prepared, marker, "PROVIDER_ERROR", true, emit)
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

func emitCommitted(emit func(sessionlib.StreamEvent), row conversations.Message) {
	position := int64(0)
	if row.Position != nil {
		position = *row.Position
	}
	emit(sessionlib.StreamEvent{Kind: sessionlib.EventMessageCommitted, MessageID: row.ID, Position: position})
}

func (r Runtime) finishTurn(
	ctx context.Context,
	prepared PreparedTurn,
	marker threadturn.Marker,
	stopReason string,
	failed bool,
	emit func(sessionlib.StreamEvent),
) {
	status := threadturn.Status(stopReason, failed)
	row, err := threadturn.End(ctx, r.Conversations, prepared.OrgID, prepared.ThreadID, marker, status, stopReason)
	if err != nil {
		emit(sessionlib.ErrorStreamEvent(err))
		return
	}
	emitCommitted(emit, row)
	emit(sessionlib.StreamEvent{Kind: sessionlib.EventTurnEnded, TurnEnded: sessionlib.TurnEndedPayload{
		Status: string(status), StopReason: stopReason,
	}})
}

func (r Runtime) Publish(ctx context.Context, ticketID string, m ticket.Message) {
	if r.Broadcast == nil {
		return
	}
	author, accountID := string(m.Author), ""
	if m.AccountID != nil && *m.AccountID != "" {
		author, accountID = *m.AccountID, *m.AccountID
	}
	envelope := messagebroadcast.MessageUpsert{TicketID: ticketID, ThreadID: m.ThreadID, MessageID: m.ID,
		MessageAuthor: author, AccountID: accountID, MessageContent: m.Message, MessageCreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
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
