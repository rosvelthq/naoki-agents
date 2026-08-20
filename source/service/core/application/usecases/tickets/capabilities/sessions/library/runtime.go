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
	envshared "naokiagents/service/core/application/library/environments"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Runtime holds explicit port deps shared by session send and answer.
// Constructed by each leaf UseCase; not DI-registered.
type Runtime struct {
	Tickets           output.TicketRepository
	TicketMembers     output.TicketMemberRepository
	SessionState      output.SessionStateRepository
	Trackers          output.TicketTrackerRepository
	Links             output.VCSRepositoryLinkRepository
	Environments      output.EnvironmentRepository
	SessionAgent      interfaces.SessionAgentService
	Attachments       interfaces.MessageAttachmentsService
	LLM               output.LLMClient
	MaxMessages       int
	MaxHistoryTokens  int
	EnvironmentDomain string
	PublicBaseURL     string
}

// TurnInput is the identity + lease context for a streamed session turn.
type TurnInput struct {
	AccountID string
	TicketID  string
	Model     string
	LeaseID   string
}

// PreparedRun is history + session context ready for SessionAgent.RunTurn.
type PreparedRun struct {
	Model        string
	History      []output.LLMMessage
	Ticket       *ticket.Ticket
	ProjectID    string
	OrgID        string
	ChatThreadID string
	TurnCount    int
}

// LoadSession prepares a ticket's session for a write turn (send / answer),
// provisioning it lazily so any ticket — not just session-origin ones — can be
// chatted with. Sending or answering makes the caller a participant, so it adds
// them as a member (idempotent).
func (r Runtime) LoadSession(ctx context.Context, accountID, ticketID string) (*ticket.Ticket, *ticket.SessionState, error) {
	tk, state, err := EnsureSession(ctx, r.Tickets, r.SessionState, ticketID)
	if err != nil {
		return nil, nil, err
	}
	if err := r.TicketMembers.Add(ctx, ticketID, accountID); err != nil {
		return nil, nil, fmt.Errorf("add session member: %w", err)
	}
	return tk, state, nil
}

func (r Runtime) PrepareRun(ctx context.Context, accountID, content, model string, attachmentIDs []string, tk *ticket.Ticket, state *ticket.SessionState) (PreparedRun, error) {
	text := strings.TrimSpace(content)
	if text == "" && len(attachmentIDs) == 0 {
		return PreparedRun{}, fmt.Errorf("encode user prose: empty")
	}

	var validated []interfaces.ValidatedAttachment
	if r.Attachments != nil && len(attachmentIDs) > 0 {
		var err error
		validated, err = r.Attachments.ValidatePending(ctx, tk.OrganizationID, *state.ChatThreadID, accountID, attachmentIDs)
		if err != nil {
			return PreparedRun{}, err
		}
	}

	userMsg, err := encodeUserTurn(text)
	if err != nil {
		return PreparedRun{}, err
	}
	userMsg.ThreadID = *state.ChatThreadID
	userMsg.AccountID = &accountID
	create := func(c context.Context) (string, error) {
		msgID, _, err := r.Tickets.CreateMessage(c, userMsg)
		return msgID, err
	}
	if r.Attachments != nil {
		if _, err := r.Attachments.CreateLinked(ctx, tk.OrganizationID, validated, create); err != nil {
			return PreparedRun{}, err
		}
	} else if _, err := create(ctx); err != nil {
		return PreparedRun{}, err
	}
	return r.PrepareHistory(ctx, model, tk, state)
}

func (r Runtime) PrepareHistory(ctx context.Context, model string, tk *ticket.Ticket, state *ticket.SessionState) (PreparedRun, error) {
	rows, _, err := r.Tickets.ListMessages(ctx, *state.ChatThreadID, 0, r.MaxMessages)
	if err != nil {
		return PreparedRun{}, err
	}
	projectID := ""
	if r.Trackers != nil {
		if tr, err := r.Trackers.GetByID(ctx, tk.TicketTrackerID); err == nil && tr != nil {
			projectID = tr.ProjectID
		}
	}
	history, err := MessagesToLLM(ctx, rows, r.Attachments, model)
	if err != nil {
		return PreparedRun{}, err
	}
	history = r.HealToolHistory(ctx, *state.ChatThreadID, rows, model, history)
	history = TruncateByTokens(history, r.MaxHistoryTokens)
	history = RepairToolHistory(history)
	history = append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: r.SystemPrompt(ctx, projectID, tk.ID)}}, history...)

	return PreparedRun{
		Model:        model,
		History:      history,
		Ticket:       tk,
		ProjectID:    projectID,
		OrgID:        tk.OrganizationID,
		ChatThreadID: *state.ChatThreadID,
		TurnCount:    state.TurnCount,
	}, nil
}

func (r Runtime) SystemPrompt(ctx context.Context, projectID, ticketID string) string {
	var lines []string
	if projectID != "" && r.Links != nil {
		rows, err := r.Links.ListByProjectWithRepo(ctx, projectID)
		if err == nil {
			lines = make([]string, 0, len(rows))
			for _, row := range rows {
				branch := row.Link.DefaultBranch
				if branch == "" {
					branch = "main"
				}
				short := row.Repository.FullName
				if i := strings.LastIndex(short, "/"); i >= 0 && i+1 < len(short) {
					short = short[i+1:]
				}
				lines = append(lines, fmt.Sprintf("%s (branch %s, workspace name usually %q)", row.Repository.FullName, branch, short))
			}
		}
	}
	return BuildSystemPrompt(lines, r.EnvironmentPromptBlock(ctx, ticketID))
}

func (r Runtime) EnvironmentPromptBlock(ctx context.Context, ticketID string) string {
	if r.Environments == nil || ticketID == "" {
		return ""
	}
	env, err := r.Environments.GetActiveByTicketID(ctx, ticketID)
	if err != nil || env == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Active environment id=%s status=%s.\n", env.ID, env.Status))
	if env.Status != domainenvironment.StatusRunning {
		b.WriteString("Workspace not RUNNING yet — do not invent localhost preview URLs.\n")
		return b.String()
	}
	eps, err := r.Environments.ListEndpointsByEnvironmentID(ctx, env.ID)
	if err != nil || len(eps) == 0 {
		b.WriteString("No published endpoints yet. Never tell the user to open localhost.\n")
		return b.String()
	}
	views := envshared.BuildEndpointViews(env.ID, eps, r.EnvironmentDomain, r.PublicBaseURL)
	b.WriteString("Published endpoints (bind to container_port; cite preview_url only — never localhost):\n")
	for _, v := range views {
		b.WriteString(fmt.Sprintf("- container=%s host_port=%d container_port=%d preview_url=%s entry=%v\n",
			v.ContainerName, v.Port, v.ContainerPort, v.URL, v.IsEntry))
	}
	if entry := envshared.EntryURL(env.ID, eps, r.EnvironmentDomain, r.PublicBaseURL); entry != "" {
		b.WriteString("entry_preview_url=")
		b.WriteString(entry)
		b.WriteString(" — prefer directing the user to ticket Environments / workbench Open.\n")
	}
	return b.String()
}

func (r Runtime) StreamAgentRun(ctx context.Context, in TurnInput, leaseID string, prepared PreparedRun) Stream {
	return func(yield func(StreamEvent) bool) {
		// Detach turn cancellation from the HTTP/SSE client. Refresh or disconnect
		// must not abort tools mid-round (unattended integrity).
		events := make(chan StreamEvent, 64)
		go r.RunSessionTurn(context.WithoutCancel(ctx), in, leaseID, prepared, events)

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

func (r Runtime) RunSessionTurn(ctx context.Context, in TurnInput, leaseID string, prepared PreparedRun, events chan<- StreamEvent) {
	defer close(events)
	defer func() {
		_ = r.SessionState.ReleaseSendLease(context.Background(), in.TicketID, leaseID)
	}()

	emit := func(ev StreamEvent) {
		events <- ev
	}

	// Keep SSE and the send lease alive for the whole turn (LLM waits + tools).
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
				emit(StreamEvent{Kind: EventKeepalive})
				_ = r.SessionState.TouchSendLease(context.Background(), in.TicketID, leaseID)
			}
		}
	}()
	defer func() {
		close(heartbeatStop)
		heartbeatDone.Wait()
	}()

	if r.Environments != nil {
		if env, err := r.Environments.GetActiveByTicketID(ctx, in.TicketID); err == nil && env != nil {
			switch string(env.Status) {
			case "BOOTING", "PENDING", "REBOOTING":
				emit(StreamEvent{
					Kind: EventEnvironmentBooting,
					EnvironmentBooting: EnvironmentPayload{
						EnvironmentID: env.ID,
						TicketID:      in.TicketID,
						Message:       "Preparing workspace…",
					},
				})
			case "STOPPED", "ERROR":
				emit(StreamEvent{
					Kind: EventEnvironmentSleeping,
					EnvironmentSleeping: EnvironmentSleepingPayload{
						Message: "workspace is not running; call naoki_enable_workspace to reboot",
					},
				})
			}
		}
	}

	var streamedContent strings.Builder
	journal := &ToolRoundJournal{}
	var appendMeta interfaces.MessageAppendMeta
	persistLLM := func(msg output.LLMMessage) error {
		if msg.Role == output.LLMRoleAssistant && strings.TrimSpace(msg.Content) == "" && streamedContent.Len() > 0 {
			msg.Content = streamedContent.String()
		}
		if msg.Role == output.LLMRoleAssistant {
			streamedContent.Reset()
		}
		// tool_result: full Content → llm_content; human body = coarse status (L-MSG-04).
		human := appendMeta.ResultHuman
		if strings.HasPrefix(string(msg.Role), "tool:") && human == "" {
			human = "ok"
		}
		row, err := EncodeLLMMessage(msg, EncodeHint{
			HumanBody:       human,
			NameByCallID:    appendMeta.NameByCallID,
			PreviewByCallID: appendMeta.PreviewByCallID,
		})
		if err != nil {
			return err
		}
		row.ThreadID = prepared.ChatThreadID
		_, _, err = r.Tickets.CreateMessage(context.Background(), row)
		return err
	}
	flushJournal := func(msgs []output.LLMMessage) error {
		for _, msg := range msgs {
			if err := persistLLM(msg); err != nil {
				return err
			}
		}
		return nil
	}
	defer func() {
		if sealed := journal.Seal(); len(sealed) > 0 {
			_ = flushJournal(sealed)
		}
	}()

	result, err := r.SessionAgent.RunTurn(ctx, interfaces.SessionAgentTurnRequest{
		AccountID: in.AccountID,
		Ticket:    prepared.Ticket,
		ProjectID: prepared.ProjectID,
		OrgID:     prepared.OrgID,
		ThreadID:  prepared.ChatThreadID,
		Model:     prepared.Model,
		History:   prepared.History,
		LLM:       r.LLM,
		Events: interfaces.SessionAgentTurnEvents{
			OnConversationAppend: func(_ context.Context, msg output.LLMMessage, meta interfaces.MessageAppendMeta) error {
				appendMeta = meta
				// Some providers stream prose via deltas but leave Content empty when
				// tool_calls are present — keep what the user already saw.
				if msg.Role == output.LLMRoleAssistant && strings.TrimSpace(msg.Content) == "" && streamedContent.Len() > 0 {
					msg.Content = streamedContent.String()
				}
				if msg.Role == output.LLMRoleAssistant {
					streamedContent.Reset()
				}
				return flushJournal(journal.Push(msg))
			},
			OnContentDelta: func(_ context.Context, delta string) {
				if strings.TrimSpace(delta) == "" {
					return
				}
				streamedContent.WriteString(delta)
				emit(StreamEvent{Kind: EventTextDelta, Delta: delta})
			},
			OnToolCallStarted: func(_ context.Context, callID, name string, args []byte) {
				emit(StreamEvent{
					Kind: EventToolCallStarted,
					ToolCallStarted: ToolCallStartedPayload{
						CallID: callID,
						Name:   name,
						Args:   args,
					},
				})
			},
			OnToolCallFinished: func(_ context.Context, callID, status, preview string) {
				emit(StreamEvent{
					Kind: EventToolCallFinished,
					ToolCallFinished: ToolCallFinishedPayload{
						CallID:  callID,
						Status:  status,
						Preview: preview,
					},
				})
			},
			OnEnvironmentBooting: func(_ context.Context, environmentID, ticketID, message string) {
				emit(StreamEvent{
					Kind: EventEnvironmentBooting,
					EnvironmentBooting: EnvironmentPayload{
						EnvironmentID: environmentID,
						TicketID:      ticketID,
						Message:       message,
					},
				})
			},
			OnEnvironmentReady: func(_ context.Context, environmentID string, endpoints []map[string]any) {
				emit(StreamEvent{
					Kind: EventEnvironmentReady,
					EnvironmentReady: EnvironmentReadyPayload{
						EnvironmentID: environmentID,
						Endpoints:     endpoints,
					},
				})
			},
			OnEnvironmentFailed: func(_ context.Context, code, message string) {
				emit(StreamEvent{
					Kind: EventEnvironmentFailed,
					EnvironmentFailed: EnvironmentFailedPayload{
						Code:    code,
						Message: message,
					},
				})
			},
			OnSessionSummaryUpdated: func(_ context.Context, name, description string) {
				emit(StreamEvent{
					Kind: EventSessionSummaryUpdated,
					SessionSummaryUpdated: SessionSummaryPayload{
						Name:        name,
						Description: description,
					},
				})
			},
			OnKeepalive: func(context.Context) {
				emit(StreamEvent{Kind: EventKeepalive})
			},
		},
	})
	if result.StopReason == "AWAITING_USER" {
		if open := journal.TakeOpenAssistant(); len(open) > 0 {
			if sealErr := flushJournal(open); sealErr != nil && err == nil {
				err = sealErr
			}
		}
	} else if sealed := journal.Seal(); len(sealed) > 0 {
		if sealErr := flushJournal(sealed); sealErr != nil && err == nil {
			err = sealErr
		}
	}
	if err != nil {
		emit(ErrorStreamEvent(err))
		return
	}

	if err := r.SessionState.IncrementTurnCount(context.Background(), in.TicketID); err != nil {
		emit(ErrorStreamEvent(fmt.Errorf("increment turn count: %w", err)))
		return
	}
	prepared.TurnCount++

	doneMsg := result.FinalMessage
	if result.StopReason == "AWAITING_USER" {
		// Ask text belongs in tool_call_started / ChatAskPanel — not the done banner.
		doneMsg = ""
	}
	emit(StreamEvent{
		Kind: EventDone,
		Done: DonePayload{
			StopReason:         result.StopReason,
			Message:            doneMsg,
			Tokens:             result.TokensUsed,
			CreditsScaled:      result.CreditsScaled,
			CreditsScaleFactor: result.CreditsScaleFactor,
			TurnCount:          prepared.TurnCount,
			PlateTokens:        result.PlateTokensUsed,
			PlateCreditsScaled: result.PlateCreditsScaled,
		},
	})
}

// HealToolHistory persists any missing tool results so the thread stays
// provider-valid for unattended turns (not only the in-memory prompt).
// Inserts are timestamped to sort immediately after the incomplete assistant row.
func (r Runtime) HealToolHistory(ctx context.Context, threadID string, rows []ticket.Message, model string, history []output.LLMMessage) []output.LLMMessage {
	timed := make([]TimedLLMMessage, 0, len(rows))
	for _, row := range rows {
		msg, ok := DecodeMessage(row)
		if !ok {
			continue
		}
		timed = append(timed, TimedLLMMessage{Message: msg, CreatedAt: row.CreatedAt})
	}
	heals := PlanToolHistoryHeals(timed)
	if len(heals) == 0 {
		return RepairToolHistory(history)
	}
	for _, h := range heals {
		row, err := EncodeLLMMessage(h.Message, EncodeHint{HumanBody: "ok"})
		if err != nil {
			continue
		}
		row.ThreadID = threadID
		if !h.CreatedAt.IsZero() {
			row.CreatedAt = h.CreatedAt
		}
		if _, _, err := r.Tickets.CreateMessage(ctx, row); err != nil {
			continue
		}
	}
	reloaded, _, err := r.Tickets.ListMessages(ctx, threadID, 0, r.MaxMessages)
	if err != nil {
		return RepairToolHistory(history)
	}
	rebuilt, err := MessagesToLLM(ctx, reloaded, r.Attachments, model)
	if err != nil {
		return RepairToolHistory(history)
	}
	return RepairToolHistory(rebuilt)
}

func ContainsID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func NewLeaseID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate session lease id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
