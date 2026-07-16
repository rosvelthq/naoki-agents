package send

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
	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send/library"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	model, err := sendlib.ResolveModel(cmd.Model, u.defaultModel)
	if err != nil {
		return Response{}, fmt.Errorf("%w: %v", ticket.ErrInvalidSession, err)
	}
	if err := u.llm.PreflightModel(model); err != nil {
		return Response{}, fmt.Errorf("%w: %v", ticket.ErrInvalidSession, err)
	}
	if strings.TrimSpace(cmd.Content) == "" {
		return Response{}, fmt.Errorf("%w: content required", ticket.ErrInvalidSession)
	}

	tk, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	if tk == nil {
		return Response{}, fmt.Errorf("%w: ticket not found", ticket.ErrInvalidSession)
	}
	if !tk.IsInteractive() {
		return Response{}, ticket.ErrNotInteractive
	}
	if ticket.IsSessionTerminal(tk.Status) {
		return Response{}, fmt.Errorf("%w: session is closed", ticket.ErrInvalidSession)
	}

	memberIDs, err := u.ticketMembers.ListAccountIDsByTicketID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	if !containsID(memberIDs, cmd.AccountID) {
		return Response{}, ticket.ErrNotMember
	}

	state, err := u.sessionState.GetByTicketID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	if state == nil || state.ChatThreadID == nil || *state.ChatThreadID == "" {
		return Response{}, fmt.Errorf("%w: session state missing", ticket.ErrInvalidSession)
	}

	leaseID := cmd.LeaseID
	if leaseID == "" {
		leaseID, err = newLeaseID()
		if err != nil {
			return Response{}, err
		}
	}
	acquired, err := u.sessionState.AcquireSendLease(ctx, cmd.TicketID, cmd.AccountID, leaseID, u.leaseTimeout)
	if err != nil {
		return Response{}, err
	}
	switch acquired {
	case ticket.SessionLeaseAcquired:
	case ticket.SessionLeaseBusy:
		return Response{}, ticket.ErrBusy
	case ticket.SessionLeaseNotFound:
		return Response{}, fmt.Errorf("%w: session state not found", ticket.ErrInvalidSession)
	default:
		return Response{}, fmt.Errorf("%w: unknown lease result", ticket.ErrInvalidSession)
	}

	prepared, err := u.prepareRun(ctx, cmd, model, tk, state)
	if err != nil {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
		return Response{}, err
	}

	return Response{Events: u.streamAgentRun(ctx, cmd, leaseID, prepared)}, nil
}

type preparedRun struct {
	model           string
	history         []output.LLMMessage
	ticket          *ticket.Ticket
	projectID       string
	orgID           string
	chatThreadID    string
	worklogThreadID string
	turnCount       int
}

func (u *UseCase) prepareRun(ctx context.Context, cmd Command, model string, tk *ticket.Ticket, state *ticket.SessionState) (preparedRun, error) {
	accountID := cmd.AccountID
	userBody, err := sendlib.EncodeUserProse(strings.TrimSpace(cmd.Content))
	if err != nil {
		return preparedRun{}, err
	}
	if _, _, err := u.tickets.CreateMessage(ctx, ticket.Message{
		ThreadID:  *state.ChatThreadID,
		AccountID: &accountID,
		Author:    ticket.AuthorUser,
		Message:   userBody,
	}); err != nil {
		return preparedRun{}, err
	}

	rows, _, err := u.tickets.ListMessages(ctx, *state.ChatThreadID, 0, u.maxMessages)
	if err != nil {
		return preparedRun{}, err
	}
	projectID := ""
	if u.trackers != nil {
		if tr, err := u.trackers.GetByID(ctx, tk.TicketTrackerID); err == nil && tr != nil {
			projectID = tr.ProjectID
		}
	}
	history := u.healToolHistory(ctx, *state.ChatThreadID, rows)
	history = sendlib.TruncateByTokens(history, u.maxHistoryTokens)
	history = sendlib.RepairToolHistory(history)
	history = append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: u.systemPrompt(ctx, projectID, tk)}}, history...)

	worklogID := ""
	if state.WorklogThreadID != nil {
		worklogID = *state.WorklogThreadID
	}

	return preparedRun{
		model:           model,
		history:         history,
		ticket:          tk,
		projectID:       projectID,
		orgID:           tk.OrganizationID,
		chatThreadID:    *state.ChatThreadID,
		worklogThreadID: worklogID,
		turnCount:       state.TurnCount,
	}, nil
}

func (u *UseCase) systemPrompt(ctx context.Context, projectID string, tk *ticket.Ticket) string {
	ticketID := tk.ID
	var lines []string
	if projectID != "" && u.links != nil {
		rows, err := u.links.ListByProjectWithRepo(ctx, projectID)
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
	prompt := sendlib.BuildSystemPrompt(lines, u.environmentPromptBlock(ctx, ticketID))
	if brief := ticketBriefBlock(tk); brief != "" {
		prompt += brief
	}
	return prompt
}

// ticketBriefBlock renders the session ticket's title and description as a task
// brief so the agent starts every session already aware of what it is building.
// Sessions created from a product plan carry the whole plan in the description,
// which makes this the agent's primary context on the first turn.
func ticketBriefBlock(tk *ticket.Ticket) string {
	if tk == nil {
		return ""
	}
	name := strings.TrimSpace(tk.Name)
	desc := strings.TrimSpace(tk.Description)
	if name == "" && desc == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## Task brief\n")
	if name != "" {
		b.WriteString(name)
		b.WriteByte('\n')
	}
	if desc != "" {
		b.WriteString("\n")
		b.WriteString(desc)
		b.WriteByte('\n')
	}
	return b.String()
}

func (u *UseCase) environmentPromptBlock(ctx context.Context, ticketID string) string {
	if u.environments == nil || ticketID == "" {
		return ""
	}
	env, err := u.environments.GetActiveByTicketID(ctx, ticketID)
	if err != nil || env == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Active environment id=%s status=%s.\n", env.ID, env.Status))
	if env.Status != domainenvironment.StatusRunning {
		b.WriteString("Workspace not RUNNING yet — do not invent localhost preview URLs.\n")
		return b.String()
	}
	eps, err := u.environments.ListEndpointsByEnvironmentID(ctx, env.ID)
	if err != nil || len(eps) == 0 {
		b.WriteString("No published endpoints yet. Never tell the user to open localhost.\n")
		return b.String()
	}
	views := envshared.BuildEndpointViews(env.ID, eps, u.environmentDomain, u.publicBaseURL)
	b.WriteString("Published endpoints (bind to container_port; cite preview_url only — never localhost):\n")
	for _, v := range views {
		b.WriteString(fmt.Sprintf("- container=%s host_port=%d container_port=%d preview_url=%s entry=%v\n",
			v.ContainerName, v.Port, v.ContainerPort, v.URL, v.IsEntry))
	}
	if entry := envshared.EntryURL(env.ID, eps, u.environmentDomain, u.publicBaseURL); entry != "" {
		b.WriteString("entry_preview_url=")
		b.WriteString(entry)
		b.WriteString(" — prefer directing the user to ticket Environments / workbench Open.\n")
	}
	return b.String()
}

func (u *UseCase) streamAgentRun(ctx context.Context, cmd Command, leaseID string, prepared preparedRun) sendlib.Stream {
	return func(yield func(sendlib.StreamEvent) bool) {
		// Detach turn cancellation from the HTTP/SSE client. Refresh or disconnect
		// must not abort tools mid-round (unattended integrity).
		events := make(chan sendlib.StreamEvent, 64)
		go u.runSessionTurn(context.WithoutCancel(ctx), cmd, leaseID, prepared, events)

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

func (u *UseCase) runSessionTurn(ctx context.Context, cmd Command, leaseID string, prepared preparedRun, events chan<- sendlib.StreamEvent) {
	defer close(events)
	defer func() {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
	}()

	emit := func(ev sendlib.StreamEvent) {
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
				emit(sendlib.StreamEvent{Kind: sendlib.EventKeepalive})
				_ = u.sessionState.TouchSendLease(context.Background(), cmd.TicketID, leaseID)
			}
		}
	}()
	defer func() {
		close(heartbeatStop)
		heartbeatDone.Wait()
	}()

	if u.environments != nil {
		if env, err := u.environments.GetActiveByTicketID(ctx, cmd.TicketID); err == nil && env != nil {
			switch string(env.Status) {
			case "BOOTING", "PENDING", "REBOOTING":
				emit(sendlib.StreamEvent{
					Kind: sendlib.EventEnvironmentBooting,
					EnvironmentBooting: sendlib.EnvironmentPayload{
						EnvironmentID: env.ID,
						TicketID:      cmd.TicketID,
						Message:       "Preparing workspace…",
					},
				})
			case "STOPPED", "ERROR":
				emit(sendlib.StreamEvent{
					Kind: sendlib.EventEnvironmentSleeping,
					EnvironmentSleeping: sendlib.EnvironmentSleepingPayload{
						Message: "workspace is not running; call naoki_enable_workspace to reboot",
					},
				})
			}
		}
	}

	var streamedContent strings.Builder
	journal := &sendlib.ToolRoundJournal{}
	persistLLM := func(msg output.LLMMessage) error {
		if msg.Role == output.LLMRoleAssistant && strings.TrimSpace(msg.Content) == "" && streamedContent.Len() > 0 {
			msg.Content = streamedContent.String()
		}
		if msg.Role == output.LLMRoleAssistant {
			streamedContent.Reset()
		}
		author, body, err := sendlib.EncodeLLMMessage(msg)
		if err != nil {
			return err
		}
		_, _, err = u.tickets.CreateMessage(context.Background(), ticket.Message{
			ThreadID: prepared.chatThreadID,
			Author:   author,
			Message:  body,
		})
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

	result, err := u.sessionAgent.RunTurn(ctx, interfaces.SessionAgentTurnRequest{
		AccountID: cmd.AccountID,
		Ticket:    prepared.ticket,
		ProjectID: prepared.projectID,
		OrgID:     prepared.orgID,
		Model:     prepared.model,
		History:   prepared.history,
		LLM:       u.llm,
		Events: interfaces.SessionAgentTurnEvents{
			OnConversationAppend: func(_ context.Context, msg output.LLMMessage) error {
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
				emit(sendlib.StreamEvent{Kind: sendlib.EventTextDelta, Delta: delta})
			},
			OnToolCallStarted: func(_ context.Context, callID, name string, args []byte) {
				emit(sendlib.StreamEvent{
					Kind: sendlib.EventToolCallStarted,
					ToolCallStarted: sendlib.ToolCallStartedPayload{
						CallID: callID,
						Name:   name,
						Args:   args,
					},
				})
			},
			OnToolCallFinished: func(_ context.Context, callID, status, preview string) {
				emit(sendlib.StreamEvent{
					Kind: sendlib.EventToolCallFinished,
					ToolCallFinished: sendlib.ToolCallFinishedPayload{
						CallID:  callID,
						Status:  status,
						Preview: preview,
					},
				})
			},
			OnEnvironmentBooting: func(_ context.Context, environmentID, ticketID, message string) {
				emit(sendlib.StreamEvent{
					Kind: sendlib.EventEnvironmentBooting,
					EnvironmentBooting: sendlib.EnvironmentPayload{
						EnvironmentID: environmentID,
						TicketID:      ticketID,
						Message:       message,
					},
				})
			},
			OnEnvironmentReady: func(_ context.Context, environmentID string, endpoints []map[string]any) {
				emit(sendlib.StreamEvent{
					Kind: sendlib.EventEnvironmentReady,
					EnvironmentReady: sendlib.EnvironmentReadyPayload{
						EnvironmentID: environmentID,
						Endpoints:     endpoints,
					},
				})
			},
			OnEnvironmentFailed: func(_ context.Context, code, message string) {
				emit(sendlib.StreamEvent{
					Kind: sendlib.EventEnvironmentFailed,
					EnvironmentFailed: sendlib.EnvironmentFailedPayload{
						Code:    code,
						Message: message,
					},
				})
			},
			OnSessionSummaryUpdated: func(_ context.Context, name, description string) {
				emit(sendlib.StreamEvent{
					Kind: sendlib.EventSessionSummaryUpdated,
					SessionSummaryUpdated: sendlib.SessionSummaryPayload{
						Name:        name,
						Description: description,
					},
				})
			},
			OnKeepalive: func(context.Context) {
				emit(sendlib.StreamEvent{Kind: sendlib.EventKeepalive})
			},
		},
	})
	if sealed := journal.Seal(); len(sealed) > 0 {
		if sealErr := flushJournal(sealed); sealErr != nil && err == nil {
			err = sealErr
		}
	}
	if err != nil {
		emit(sendlib.ErrorStreamEvent(err))
		return
	}

	if err := u.sessionState.IncrementTurnCount(context.Background(), cmd.TicketID); err != nil {
		emit(sendlib.ErrorStreamEvent(fmt.Errorf("increment turn count: %w", err)))
		return
	}
	prepared.turnCount++
	if prepared.worklogThreadID != "" && u.snapshotEvery > 0 && prepared.turnCount%u.snapshotEvery == 0 {
		if _, _, err := u.tickets.CreateMessage(context.Background(), ticket.Message{
			ThreadID: prepared.worklogThreadID,
			Author:   ticket.AuthorSystem,
			Message:  fmt.Sprintf("WORKLOG snapshot after turn %d", prepared.turnCount),
		}); err != nil {
			emit(sendlib.ErrorStreamEvent(fmt.Errorf("worklog snapshot: %w", err)))
			return
		}
	}

	emit(sendlib.StreamEvent{
		Kind: sendlib.EventDone,
		Done: sendlib.DonePayload{
			StopReason: result.StopReason,
			Message:    result.FinalMessage,
			Tokens:     result.TokensUsed,
			CostUSD:    result.CostUSD,
			TurnCount:  prepared.turnCount,
		},
	})
}

func messagesToLLM(rows []ticket.Message) []output.LLMMessage {
	out := make([]output.LLMMessage, 0, len(rows))
	for _, m := range rows {
		msg, ok := sendlib.DecodeMessage(m)
		if !ok {
			continue
		}
		out = append(out, msg)
	}
	return out
}

// healToolHistory persists any missing tool results so the thread stays
// provider-valid for unattended turns (not only the in-memory prompt).
// Inserts are timestamped to sort immediately after the incomplete assistant row.
func (u *UseCase) healToolHistory(ctx context.Context, threadID string, rows []ticket.Message) []output.LLMMessage {
	timed := make([]sendlib.TimedLLMMessage, 0, len(rows))
	for _, row := range rows {
		msg, ok := sendlib.DecodeMessage(row)
		if !ok {
			continue
		}
		timed = append(timed, sendlib.TimedLLMMessage{Message: msg, CreatedAt: row.CreatedAt})
	}
	heals := sendlib.PlanToolHistoryHeals(timed)
	if len(heals) == 0 {
		return sendlib.RepairToolHistory(messagesToLLM(rows))
	}
	for _, h := range heals {
		author, body, err := sendlib.EncodeLLMMessage(h.Message)
		if err != nil {
			continue
		}
		msg := ticket.Message{
			ThreadID: threadID,
			Author:   author,
			Message:  body,
		}
		if !h.CreatedAt.IsZero() {
			msg.CreatedAt = h.CreatedAt
		}
		if _, _, err := u.tickets.CreateMessage(ctx, msg); err != nil {
			continue
		}
	}
	reloaded, _, err := u.tickets.ListMessages(ctx, threadID, 0, u.maxMessages)
	if err != nil {
		return sendlib.RepairToolHistory(messagesToLLM(rows))
	}
	return sendlib.RepairToolHistory(messagesToLLM(reloaded))
}

func containsID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func newLeaseID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate session lease id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
