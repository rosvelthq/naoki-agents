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
	envshared "naokiagents/service/core/application/library/environments"
	memoryprompt "naokiagents/service/core/application/library/memory/prompt"
	"naokiagents/service/core/application/library/messageid"
	"naokiagents/service/core/application/library/referencehints"
	"naokiagents/service/core/application/library/sessionworkspace"
	"naokiagents/service/core/application/library/threadprompt"
	"naokiagents/service/core/application/library/threadturn"
	agentlooptools "naokiagents/service/core/application/library/tools"
	domainenvironment "naokiagents/service/core/domain/environment"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// Runtime holds explicit port deps shared by session send and answer.
// Constructed by each leaf UseCase; not DI-registered.
type Runtime struct {
	Tickets       output.TicketRepository
	Conversations ConversationHistory
	TicketMembers output.TicketMemberRepository
	SessionState  output.SessionStateRepository
	Trackers      output.TicketTrackerRepository
	Links         output.VCSRepositoryLinkRepository
	Environments  output.EnvironmentRepository
	// ReferenceProvider runs the selected-element search in already-running workspaces.
	ReferenceProvider agentlooptools.Provisioner
	SessionAgent      interfaces.SessionAgentService
	Attachments       interfaces.MessageAttachmentsService
	LLM               output.LLMClient
	TurnGate          interfaces.TurngateService
	Broadcast         interfaces.BroadcastService
	MaxMessages       int
	MaxHistoryTokens  int
	EnvironmentDomain string
	PublicBaseURL     string

	Directives DirectiveLoader

	// Optional memory (WithMemory on the send/answer use cases). Nil leaves
	// the system prompt as without memory.
	UserMemory    interfaces.UserMemoryService
	SessionMemory interfaces.SessionMemoryService
	Logger        output.Logger
}

// DirectiveLoader shares directive loading with the other agents.
type DirectiveLoader func(ctx context.Context, projectID string, repoLinkIDs []string) (string, error)

// ConversationHistory is the turn's port onto the conversation (see
// interfaces.ConversationHistory).
type ConversationHistory = interfaces.ConversationHistory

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
	AccountID    string
	MemoryUse    interfaces.MemoryUseCollector
	// PreclaimedInbound was claimed+published before PrepareRun so history/UI
	// order stays enqueue-before-new-send. RunSessionTurn only emits SSE for these.
	PreclaimedInbound []ticket.SessionInbound
	InitialCommitted  []conversations.Message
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

func (r Runtime) PrepareRun(ctx context.Context, accountID, content, model string, attachmentIDs []string, clientMessageID string, tk *ticket.Ticket, state *ticket.SessionState) (PreparedRun, error) {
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
	userMsg.ID = clientMessageID
	userMsg.AccountID = &accountID
	var createdID string
	var createdAt time.Time
	create := func(c context.Context) (string, error) {
		msgID, at, err := r.Tickets.CreateMessage(c, userMsg)
		if err != nil {
			return "", err
		}
		createdID, createdAt = msgID, at
		return msgID, nil
	}
	if r.Attachments != nil {
		if _, err := r.Attachments.CreateLinked(ctx, tk.OrganizationID, validated, create); err != nil {
			return PreparedRun{}, err
		}
	} else if _, err := create(ctx); err != nil {
		return PreparedRun{}, err
	}
	if createdID != "" {
		userMsg.ID = createdID
		userMsg.CreatedAt = createdAt
		r.PublishMessage(ctx, tk.ID, userMsg)
	}
	prepared, err := r.PrepareHistory(ctx, accountID, model, tk, state)
	if err != nil {
		return PreparedRun{}, err
	}
	row, err := r.Conversations.GetMessage(ctx, conversations.GetMessage{
		OrganizationID: tk.OrganizationID,
		ThreadID:       *state.ChatThreadID,
		MessageID:      createdID,
	})
	if err != nil {
		return PreparedRun{}, err
	}
	prepared.InitialCommitted = []conversations.Message{row}
	return prepared, nil
}

func (r Runtime) PrepareHistory(ctx context.Context, accountID, model string, tk *ticket.Ticket, state *ticket.SessionState) (PreparedRun, error) {
	rows, err := r.Conversations.Tail(ctx, conversations.Tail{
		OrganizationID: tk.OrganizationID, ThreadID: *state.ChatThreadID, MaxRows: r.MaxMessages,
	})
	if err != nil {
		return PreparedRun{}, err
	}
	if r.SessionState != nil {
		hidden, herr := HiddenInboundMessageIDs(ctx, r.SessionState, tk.ID)
		if herr != nil {
			return PreparedRun{}, herr
		}
		rows = FilterOutConversationRows(rows, hidden)
	}
	projectID := ""
	if r.Trackers != nil {
		if tr, err := r.Trackers.GetByID(ctx, tk.TicketTrackerID); err == nil && tr != nil {
			projectID = tr.ProjectID
		}
	}
	historyRows, err := r.Conversations.BuildLLMHistory(ctx, rows, interfaces.HistoryOptions{Attachments: r.Attachments, Model: model})
	if err != nil {
		return PreparedRun{}, err
	}
	historyRows = TruncateByTokens(historyRows, r.MaxHistoryTokens)
	promptState, err := threadprompt.Load(ctx, r.Conversations, tk.OrganizationID, *state.ChatThreadID, rows)
	if err != nil {
		return PreparedRun{}, err
	}
	var uses interfaces.MemoryUseCollector
	if r.SessionMemory != nil {
		uses = r.SessionMemory.NewUseCollector()
	}
	systemPrompt := threadprompt.Apply(r.systemPrompt(ctx, accountID, tk.OrganizationID, projectID, tk.ID, uses), promptState)
	// Where the session stands survives what the window lost: compaction,
	// truncation, an undo.
	systemPrompt += r.SessionStateBlock(ctx, tk.OrganizationID, *state.ChatThreadID)
	// A preview selection (⟦ctx⟧ in the latest message) arrives with where it lives in the code.
	systemPrompt = WithReferenceHints(ctx, func() referencehints.Host {
		if r.Environments == nil || r.ReferenceProvider == nil {
			return nil
		}
		return agentlooptools.NewHost(r.ReferenceProvider, sessionworkspace.NewGroup(tk.ID, r.Environments))
	}, r.Logger, systemPrompt, historyRows)
	historyRows = append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: systemPrompt}}, historyRows...)

	return PreparedRun{
		Model:        model,
		History:      historyRows,
		Ticket:       tk,
		ProjectID:    projectID,
		OrgID:        tk.OrganizationID,
		ChatThreadID: *state.ChatThreadID,
		TurnCount:    state.TurnCount,
		AccountID:    accountID,
		MemoryUse:    uses,
	}, nil
}

func (r Runtime) SystemPrompt(ctx context.Context, accountID, orgID, projectID, ticketID string) string {
	return r.systemPrompt(ctx, accountID, orgID, projectID, ticketID, nil)
}

func (r Runtime) systemPrompt(ctx context.Context, accountID, orgID, projectID, ticketID string, uses interfaces.MemoryUseCollector) string {
	var lines []string
	var repos []interfaces.SessionMemoryRepository
	var repoLinkIDs []string
	reposKnown := projectID != ""
	if projectID != "" && r.Links != nil {
		rows, err := r.Links.ListByProjectWithRepo(ctx, projectID)
		reposKnown = err == nil
		if err == nil {
			lines = make([]string, 0, len(rows))
			for _, row := range rows {
				repoLinkIDs = append(repoLinkIDs, row.Link.ID)
				repos = append(repos, interfaces.SessionMemoryRepository{ID: row.Repository.ID, Name: row.Repository.FullName})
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
	prompt := BuildSystemPrompt(lines, r.EnvironmentPromptBlock(ctx, ticketID))
	if r.Directives != nil {
		block, err := r.Directives(ctx, projectID, repoLinkIDs)
		if err != nil {
			r.logMemoryError("session: organization directives unavailable", err)
		} else if block != "" {
			prompt = strings.TrimRight(prompt, "\n") + "\n" + block
		}
	}
	extra := r.communicationPrompt(ctx, accountID)
	if reposKnown {
		extra += r.memoryPrompt(ctx, interfaces.SessionMemoryScope{OrganizationID: orgID, ProjectID: projectID, Repositories: repos}, uses)
	}
	if extra == "" {
		return prompt
	}
	return strings.TrimRight(prompt, "\n") + extra
}

// communicationPrompt is the naoki_remember_preference rule and the person's
// saved preferences. Nothing without memory wired; a failed load is logged
// and the turn goes on without the block.
func (r Runtime) communicationPrompt(ctx context.Context, accountID string) string {
	if r.UserMemory == nil || accountID == "" {
		return ""
	}
	out := "\n\n" + memoryprompt.RememberPreferenceRule
	got, err := r.UserMemory.Get(ctx, accountID)
	if err != nil {
		r.logMemoryError("session: communication profile unavailable", err)
		return out
	}
	if block := memoryprompt.Communication(got.Profile); block != "" {
		out += "\n\n" + block
	}
	return out
}

// memoryPrompt is the project's memory section: maps and repo docs of its
// repositories and an index of the notes that apply, then the rule for using
// those notes on demand. Skipped (and logged) when memory is unavailable, and
// absent when memory has nothing for the project.
func (r Runtime) memoryPrompt(ctx context.Context, scope interfaces.SessionMemoryScope, uses interfaces.MemoryUseCollector) string {
	if r.SessionMemory == nil {
		return ""
	}
	block, err := r.SessionMemory.Section(ctx, scope, uses)
	if err != nil {
		r.logMemoryError("session: project memory unavailable", err)
		return ""
	}
	if block == "" {
		return ""
	}
	return "\n\n" + strings.TrimRight(block, "\n") + "\n\n" + memoryprompt.MemoryOnDemandRule
}

func (r Runtime) logMemoryError(message string, err error) {
	if r.Logger != nil {
		r.Logger.Log(domainlog.NewWarn(message, domainlog.Field("error", err.Error())))
	}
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

const maxAfterTurnChains = 5

func (r Runtime) RunSessionTurn(ctx context.Context, in TurnInput, leaseID string, prepared PreparedRun, events chan<- StreamEvent) {
	defer close(events)
	defer func() { events <- StreamEvent{Kind: EventStreamEnd} }()
	defer func() {
		_ = r.SessionState.ReleaseSendLease(context.Background(), in.TicketID, leaseID)
	}()

	turnCtx := ctx
	endGate := func() {}
	armGate := func(parent context.Context) {
		endGate()
		if r.TurnGate != nil {
			turnCtx, endGate = r.TurnGate.Begin(parent, in.TicketID)
		} else {
			turnCtx = parent
			endGate = func() {}
		}
		ctx = turnCtx
	}
	armGate(ctx)
	defer func() { endGate() }()

	var turnMu sync.RWMutex
	currentTurnID := ""
	setTurnID := func(id string) {
		turnMu.Lock()
		currentTurnID = id
		turnMu.Unlock()
	}
	emit := func(ev StreamEvent) {
		if ev.Kind != EventStreamEnd && ev.TurnID == "" {
			turnMu.RLock()
			ev.TurnID = currentTurnID
			turnMu.RUnlock()
		}
		events <- ev
	}

	// Keep SSE and the send lease alive for the whole turn (LLM waits + tools).
	heartbeatStop := make(chan struct{})
	var heartbeatDone sync.WaitGroup
	heartbeatDone.Add(1)
	go func() {
		defer heartbeatDone.Done()
		// Immediate pulse so the UI gets a thinking event before the first long LLM wait.
		emit(StreamEvent{Kind: EventKeepalive})
		_ = r.SessionState.TouchSendLease(context.Background(), in.TicketID, leaseID)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatStop:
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

	for chain := 0; chain < maxAfterTurnChains; chain++ {
		marker, markerErr := threadturn.Current(ctx, r.Conversations, prepared.OrgID, prepared.ChatThreadID)
		if markerErr != nil {
			emit(ErrorStreamEvent(markerErr))
			return
		}
		setTurnID(marker.ID)
		if chain == 0 {
			emit(StreamEvent{Kind: EventKeepalive})
			for _, row := range prepared.InitialCommitted {
				emitCommitted(emit, row)
			}
			// Inbound stranded before this turn is drained in send/answer (PreclaimedInbound).
			// Do not claim pending rows here — mid-turn after_turn must wait for DONE.
			if len(prepared.PreclaimedInbound) > 0 {
				emitInboundInjected(emit, prepared.PreclaimedInbound)
			}
		}
		stopReason, head, err := r.runOneAgentTurn(ctx, in, &prepared, marker, emit)
		if err != nil {
			emit(ErrorStreamEvent(err))
			if stopReason == "" {
				stopReason = "PERSISTENCE_ERROR"
			}
			text := threadturn.FailureNotice(err)
			if errors.Is(err, output.ErrLLMProviderNotConfigured) {
				text = threadturn.ProviderNotConfiguredNotice
			}
			if text == "" {
				text = "The turn failed before it could finish. Please try again."
			}
			noticeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
			row, noticeErr := threadturn.Notice(noticeCtx, r.Conversations, prepared.OrgID, prepared.ChatThreadID, marker, text)
			cancel()
			if noticeErr != nil {
				emit(ErrorStreamEvent(noticeErr))
				if r.Logger != nil {
					r.Logger.Log(domainlog.NewError("session: persist failure notice failed", domainlog.Fields("turn_id", marker.ID, "err", noticeErr.Error())))
				}
			} else {
				emitCommitted(emit, row)
			}
			r.finishTurn(context.WithoutCancel(ctx), prepared, marker, stopReason, head, true, emit)
			return
		}
		r.finishTurn(context.WithoutCancel(ctx), prepared, marker, stopReason, head, false, emit)
		if stopReason == "AWAITING_USER" || stopReason == "CANCELLED" || stopReason == "INTERRUPTED" {
			// Interrupt / HITL: leave after_turn pending for the user to edit or resume.
			return
		}
		if stopReason != "DONE" {
			return
		}
		// No more turns allowed — leave remaining inbound pending (do not claim
		// without a following agent turn).
		if chain == maxAfterTurnChains-1 {
			return
		}
		// General drain: any pending inbound (next_iteration leftovers + after_turn),
		// oldest first — FinishStop must not strand armed rows in the holder.
		claimed, claimErr := r.SessionState.ClaimAllInboundPending(ctx, in.TicketID)
		if claimErr != nil {
			emit(ErrorStreamEvent(fmt.Errorf("claim pending inbound on done: %w", claimErr)))
			return
		}
		if len(claimed) == 0 {
			return
		}
		if _, promErr := promoteClaimedInbound(ctx, r.Tickets, r.Conversations, r.Broadcast, in.TicketID, claimed, r.Attachments, prepared.Model); promErr != nil {
			emit(ErrorStreamEvent(promErr))
			return
		}
		emitInboundInjected(emit, claimed)
		// Fast path: keep prepared.History warm (synced during the turn) and
		// append claimed text. Fall back to PrepareHistory when attachments need
		// hydration — that path re-lists the thread and is the slow gap.
		if InboundRowsHaveAttachments(claimed) {
			emit(StreamEvent{Kind: EventKeepalive})
			next, prepErr := r.PrepareHistory(ctx, prepared.AccountID, prepared.Model, prepared.Ticket, &ticket.SessionState{
				OrganizationID: prepared.OrgID,
				TicketID:       in.TicketID,
				ChatThreadID:   &prepared.ChatThreadID,
				TurnCount:      prepared.TurnCount,
			})
			if prepErr != nil {
				emit(ErrorStreamEvent(fmt.Errorf("prepare after_turn history: %w", prepErr)))
				return
			}
			prepared = next
			continue
		}
		prepared.History = ExtendPreparedHistoryForAfterTurn(prepared.History, claimed)
		prepared.History = CompactPreparedHistory(prepared.History, r.MaxHistoryTokens, r.Conversations)
	}
}

func (r Runtime) runOneAgentTurn(
	ctx context.Context,
	in TurnInput,
	prepared *PreparedRun,
	marker threadturn.Marker,
	emit func(StreamEvent),
) (stopReason string, head threadturn.Head, err error) {
	claimed, claimErr := r.SessionState.ClaimInboundPending(ctx, in.TicketID, ticket.SessionInboundNextIteration)
	if claimErr != nil {
		return "", threadturn.Head{}, fmt.Errorf("consume pre-turn next_iteration inbound: %w", claimErr)
	}
	if len(claimed) > 0 {
		injected, promErr := promoteClaimedInbound(ctx, r.Tickets, r.Conversations, r.Broadcast, in.TicketID, claimed, r.Attachments, prepared.Model)
		if promErr != nil {
			return "", threadturn.Head{}, promErr
		}
		emitInboundInjected(emit, claimed)
		prepared.History = append(prepared.History, injected...)
	}

	var streamedContent strings.Builder
	journal := &ToolRoundJournal{}
	var appendMeta interfaces.MessageAppendMeta
	activeResponseID := ""
	var messageIDErr error
	var assistantIDs []string
	toolPersistIDs := make(map[string][]string)
	toolFinishedIDs := make(map[string][]string)
	newMessageID := func() string {
		if messageIDErr != nil {
			return ""
		}
		id, err := messageid.New()
		if err != nil {
			messageIDErr = err
			return ""
		}
		return id
	}
	ensureResponseID := func() string {
		if activeResponseID == "" {
			activeResponseID = newMessageID()
		}
		return activeResponseID
	}
	popID := func(ids map[string][]string, key string) string {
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
	persistLLM := func(msg output.LLMMessage) error {
		if msg.Role == output.LLMRoleAssistant && strings.TrimSpace(msg.Content) == "" && streamedContent.Len() > 0 {
			msg.Content = streamedContent.String()
		}
		if msg.Role == output.LLMRoleAssistant {
			streamedContent.Reset()
		}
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
		switch {
		case msg.Role == output.LLMRoleAssistant:
			if len(assistantIDs) > 0 {
				row.ID = assistantIDs[0]
				assistantIDs = assistantIDs[1:]
			} else {
				row.ID = newMessageID()
			}
		case strings.HasPrefix(string(msg.Role), "tool:"):
			callID := strings.TrimPrefix(string(msg.Role), "tool:")
			row.ID = popID(toolPersistIDs, callID)
			if row.ID == "" {
				row.ID = newMessageID()
			}
		}
		if messageIDErr != nil {
			return messageIDErr
		}
		id, at, err := r.Tickets.CreateMessage(context.Background(), row)
		if err != nil {
			return err
		}
		row.ID = id
		row.CreatedAt = at
		r.PublishMessage(context.Background(), prepared.Ticket.ID, row)
		stored, err := r.Conversations.GetMessage(context.Background(), conversations.GetMessage{
			OrganizationID: prepared.OrgID, ThreadID: prepared.ChatThreadID, MessageID: id,
		})
		if err != nil {
			return err
		}
		emitCommitted(emit, stored)
		// Mirror DB append so after_turn chaining can skip full PrepareHistory.
		prepared.History = append(prepared.History, msg)
		return nil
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
		TurnID:    marker.ID,
		AccountID: in.AccountID,
		Ticket:    prepared.Ticket,
		ProjectID: prepared.ProjectID,
		OrgID:     prepared.OrgID,
		ThreadID:  prepared.ChatThreadID,
		Model:     prepared.Model,
		History:   prepared.History,
		LLM:       r.LLM,
		MemoryUse: prepared.MemoryUse,
		Events: interfaces.SessionAgentTurnEvents{
			PullInboundMessages: func(c context.Context) ([]output.LLMMessage, error) {
				rows, claimErr := r.SessionState.ClaimInboundPending(c, in.TicketID, ticket.SessionInboundNextIteration)
				if claimErr != nil {
					return nil, claimErr
				}
				msgs, promErr := promoteClaimedInbound(c, r.Tickets, r.Conversations, r.Broadcast, in.TicketID, rows, r.Attachments, prepared.Model)
				if promErr != nil {
					return nil, promErr
				}
				emitInboundInjected(emit, rows)
				if len(msgs) > 0 {
					prepared.History = append(prepared.History, msgs...)
				}
				return msgs, nil
			},
			OnConversationAppend: func(_ context.Context, msg output.LLMMessage, meta interfaces.MessageAppendMeta) error {
				appendMeta = meta
				if msg.Role == output.LLMRoleAssistant && strings.TrimSpace(msg.Content) == "" && streamedContent.Len() > 0 {
					msg.Content = streamedContent.String()
				}
				if msg.Role == output.LLMRoleAssistant {
					assistantIDs = append(assistantIDs, ensureResponseID())
					activeResponseID = ""
					streamedContent.Reset()
				} else if strings.HasPrefix(string(msg.Role), "tool:") {
					callID := strings.TrimPrefix(string(msg.Role), "tool:")
					id := newMessageID()
					toolPersistIDs[callID] = append(toolPersistIDs[callID], id)
					toolFinishedIDs[callID] = append(toolFinishedIDs[callID], id)
				}
				if messageIDErr != nil {
					return messageIDErr
				}
				return flushJournal(journal.Push(msg))
			},
			OnContentDelta: func(_ context.Context, delta string) {
				if strings.TrimSpace(delta) == "" {
					return
				}
				streamedContent.WriteString(delta)
				emit(StreamEvent{Kind: EventTextDelta, MessageID: ensureResponseID(), Delta: delta})
			},
			OnToolCallStarted: func(_ context.Context, callID, name string, args []byte, preview string) {
				emit(StreamEvent{
					Kind:      EventToolCallStarted,
					MessageID: ensureResponseID(),
					ToolCallStarted: ToolCallStartedPayload{
						CallID:  callID,
						Name:    name,
						Args:    args,
						Preview: preview,
					},
				})
			},
			OnToolCallFinished: func(_ context.Context, callID, status, preview string) {
				emit(StreamEvent{
					Kind:      EventToolCallFinished,
					MessageID: popID(toolFinishedIDs, callID),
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
			ShouldStop: func(c context.Context) (bool, error) {
				return threadturn.ShouldStop(c, r.Conversations, prepared.OrgID, prepared.ChatThreadID, marker.Position)
			},
		},
	})
	agentErr := err
	// The commit the workspace ended on, read after the turn's persist; it is
	// recorded even when sealing the journal failed below — it is still where
	// the branch is.
	head = threadturn.Head{SHA: result.HeadSHA, Branch: result.Branch}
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
	text := threadturn.FailureNotice(result.ProviderErr)
	if errors.Is(result.ProviderErr, output.ErrLLMContextTooLong) {
		text = threadturn.ContextTooLongNotice
	}
	if errors.Is(result.ProviderErr, output.ErrLLMProviderNotConfigured) {
		text = threadturn.ProviderNotConfiguredNotice
	}
	if text == "" && sessionTurnFailed(result.StopReason) {
		text = "The turn failed before it could finish. Please try again."
		if errors.Is(result.ProviderErr, context.DeadlineExceeded) || result.StopReason == "BUDGET_WALL_CLOCK" {
			text = "The model or turn timed out before it could finish. Please try again."
		}
	}
	if text != "" && err == nil {
		noticeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		row, noticeErr := threadturn.Notice(noticeCtx, r.Conversations, prepared.OrgID, prepared.ChatThreadID, marker, text)
		if noticeErr != nil {
			return "PERSISTENCE_ERROR", head, noticeErr
		}
		emitCommitted(emit, row)
	}
	if err != nil {
		if agentErr != nil {
			return "PROVIDER_ERROR", head, err
		}
		return "PERSISTENCE_ERROR", head, err
	}

	if err := r.SessionState.IncrementTurnCount(context.Background(), in.TicketID); err != nil {
		return "PERSISTENCE_ERROR", head, fmt.Errorf("increment turn count: %w", err)
	}
	prepared.TurnCount++

	doneMsg := result.FinalMessage
	if result.StopReason == "AWAITING_USER" {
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
	return result.StopReason, head, nil
}

func emitCommitted(emit func(StreamEvent), row conversations.Message) {
	position := int64(0)
	if row.Position != nil {
		position = *row.Position
	}
	emit(StreamEvent{Kind: EventMessageCommitted, MessageID: row.ID, Position: position})
}

func (r Runtime) finishTurn(
	ctx context.Context,
	prepared PreparedRun,
	marker threadturn.Marker,
	stopReason string,
	head threadturn.Head,
	failed bool,
	emit func(StreamEvent),
) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	status := threadturn.Status(stopReason, failed || sessionTurnFailed(stopReason))
	row, err := threadturn.EndAt(ctx, r.Conversations, prepared.OrgID, prepared.ChatThreadID, marker, status, stopReason, head)
	if err != nil {
		if r.Logger != nil {
			r.Logger.Log(domainlog.NewError("session: persist turn ended failed", domainlog.Fields("turn_id", marker.ID, "err", err.Error())))
		}
		emit(ErrorStreamEvent(err))
		return
	}
	emitCommitted(emit, row)
	emit(StreamEvent{
		Kind: EventTurnEnded,
		TurnEnded: TurnEndedPayload{
			Status:     string(status),
			StopReason: stopReason,
		},
	})
}

// sessionTurnFailed lists the stops that leave the user without an answer.
// Budget, stall and cancel stops keep ending as completed, as before.
func sessionTurnFailed(stopReason string) bool {
	switch stopReason {
	case "PROVIDER_ERROR", "PERSISTENCE_ERROR", "BUDGET_WALL_CLOCK":
		return true
	}
	return false
}

func ContainsID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// PublishMessage emits MESSAGE_UPSERT so clients can project session turns without owning SSE.
func (r Runtime) PublishMessage(ctx context.Context, ticketID string, m ticket.Message) {
	publishSessionMessage(ctx, r.Broadcast, ticketID, m)
}

func NewLeaseID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate session lease id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
