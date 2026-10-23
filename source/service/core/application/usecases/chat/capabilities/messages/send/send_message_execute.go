package send

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	memoryprompt "naokiagents/service/core/application/library/memory/prompt"
	"naokiagents/service/core/application/library/messageid"
	"naokiagents/service/core/application/library/threadprompt"
	"naokiagents/service/core/application/library/threadturn"
	"naokiagents/service/core/application/library/tools/namespaces/mcp"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/chat/contextanalysis"
	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
	convlib "naokiagents/service/core/application/usecases/chat/resources/conversations/library"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/domain/llmusage"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	requested, err := u.policyModel(ctx, cmd.Model)
	if err != nil {
		return Response{}, err
	}
	model, err := sendlib.ResolveModel(requested, u.defaultModel)
	if err != nil {
		return Response{}, err
	}
	// Pricing refusals are surfaced inside the turn by the runner's failure notice.
	// The strict client checks again before sending anything to the provider.
	if err := u.llm.PreflightModel(ctx, model); err != nil && !errors.Is(err, appvars.ErrModelNotPriced) {
		return Response{}, mapLLMRoutingErr(err)
	}
	if strings.TrimSpace(cmd.Content) == "" && len(cmd.AttachmentIDs) == 0 {
		return Response{}, fmt.Errorf("%w: content required", chat.ErrInvalid)
	}
	if err := checkWithinQuota(ctx, u.entitlements, u.monthlyLimits, u.llm, model); err != nil {
		return Response{}, err
	}
	conv, err := u.chats.GetConversation(ctx, cmd.ConversationID)
	if err != nil {
		return Response{}, err
	}
	if err := convlib.RequireOwner(conv, cmd.AccountID); err != nil {
		return Response{}, err
	}
	if err := convlib.RequireWritable(conv); err != nil {
		return Response{}, err
	}
	leaseID := cmd.LeaseID
	if leaseID == "" {
		leaseID, err = newLeaseID()
		if err != nil {
			return Response{}, err
		}
	}
	acquired, err := u.chats.AcquireSendLease(ctx, cmd.ConversationID, cmd.AccountID, leaseID, u.leaseTimeout)
	if err != nil {
		return Response{}, err
	}
	switch acquired {
	case chat.LeaseAcquired:
	case chat.LeaseBusy:
		return Response{}, chat.ErrBusy
	case chat.LeaseNotFound:
		return Response{}, chat.ErrNotFound
	default:
		return Response{}, fmt.Errorf("%w: unknown lease result %q", chat.ErrInvalid, acquired)
	}

	prepared, err := u.prepareRun(ctx, cmd, model, conv.OrganizationID)
	if err != nil {
		u.releaseLease(cmd.ConversationID, leaseID, false)
		return Response{}, err
	}
	prepared.orgID = conv.OrganizationID
	u.nameUntitled(ctx, conv, cmd.Content)

	return Response{MessageID: prepared.turn.ID, TurnID: prepared.turn.ID, Events: u.streamAgentRun(ctx, cmd, leaseID, prepared)}, nil
}

type preparedRun struct {
	model       string
	history     agentloop.Conversation
	orgID       string
	turn        threadturn.Marker
	memoryScope interfaces.AssistantMemoryScope
	memoryUse   interfaces.MemoryUseCollector
}

func (u *UseCase) prepareRun(ctx context.Context, cmd Command, model string, orgID string) (preparedRun, error) {
	var validated []interfaces.ValidatedAttachment
	if u.attachments != nil && len(cmd.AttachmentIDs) > 0 {
		var err error
		validated, err = u.attachments.ValidatePending(ctx, orgID, cmd.ConversationID, cmd.AccountID, cmd.AttachmentIDs)
		if err != nil {
			return preparedRun{}, err
		}
	}

	chatAttachments := make([]chat.MessageAttachment, len(validated))
	for i, v := range validated {
		chatAttachments[i] = chat.MessageAttachment{
			ObjectID:    v.ObjectID,
			ContentType: v.ContentType,
			Purpose:     v.Purpose,
		}
	}
	userContent, err := json.Marshal(chat.UserContent{
		Text:        strings.TrimSpace(cmd.Content),
		Attachments: chatAttachments,
	})
	if err != nil {
		return preparedRun{}, err
	}
	accountID := cmd.AccountID
	clientMessageID := cmd.ClientMessageID
	if clientMessageID == "" {
		clientMessageID, err = messageid.New()
		if err != nil {
			return preparedRun{}, err
		}
	}
	var appendedUser chat.Message
	create := func(c context.Context) (string, error) {
		appended, err := u.chats.AppendMessage(c, chat.Message{
			ID:             clientMessageID,
			ConversationID: cmd.ConversationID,
			Role:           chat.RoleUser,
			AccountID:      &accountID,
			Content:        userContent,
		})
		if err != nil {
			return "", err
		}
		if appended.ID == "" {
			appended.ID = clientMessageID
		}
		appendedUser = appended
		return appended.ID, nil
	}
	var userMessageID string
	if u.attachments != nil {
		if userMessageID, err = u.attachments.CreateLinked(ctx, orgID, validated, create); err != nil {
			return preparedRun{}, err
		}
	} else {
		if userMessageID, err = create(ctx); err != nil {
			return preparedRun{}, err
		}
	}
	rows, err := u.conversations.Tail(ctx, conversations.Tail{
		OrganizationID: orgID, ThreadID: cmd.ConversationID, MaxRows: u.maxMessages,
	})
	if err != nil {
		return preparedRun{}, err
	}
	historyRows, err := u.conversations.BuildLLMHistory(ctx, rows, interfaces.HistoryOptions{
		Attachments: u.attachments, Model: model, IncludeReasoning: true,
	})
	if err != nil {
		return preparedRun{}, err
	}
	historyRows = sendlib.TruncateByTokens(historyRows, u.maxHistoryTokens)

	// Analyze the same newest flat rows that are replayed to the model.
	convContext := contextanalysis.AnalyzeMessages(rows)
	promptState, err := threadprompt.Load(ctx, u.conversations, orgID, cmd.ConversationID, rows)
	if err != nil {
		return preparedRun{}, err
	}
	mode := promptState.Mode
	if mode == "" {
		mode = cmd.Mode
	}
	parsedMode := sendlib.ParseMode(mode)
	systemPrompt := sendlib.SystemPromptForModeWithContext(parsedMode, convertToSendlibContext(convContext))
	if u.help != nil {
		topics, helpErr := u.help.Topics(ctx)
		if helpErr != nil {
			u.logger.Log(domainlog.NewError("chat: load Rosvelt help topics", domainlog.Field("error", helpErr.Error())))
		} else {
			if block := sendlib.HelpTopicsPrompt(topics); block != "" {
				systemPrompt += "\n\n" + block
			}
		}
	}
	if u.status != nil {
		systemPrompt += "\n\n" + sendlib.StatusRule
	}
	memoryScope := interfaces.AssistantMemoryScope{OrganizationID: orgID, ProjectID: cmd.ProjectID}
	var memoryUse interfaces.MemoryUseCollector
	if u.assistantMemory != nil {
		memoryUse = u.assistantMemory.NewUseCollector()
		loaded, memoryErr := u.assistantMemory.Load(ctx, interfaces.AgentMemoryRequest{
			OrganizationID: orgID,
			ProjectID:      cmd.ProjectID,
			Audience:       "assistant",
		})
		if memoryErr != nil {
			if u.logger != nil {
				u.logger.Log(domainlog.NewWarn("assistant: organization memory unavailable", domainlog.Field("error", memoryErr.Error())))
			}
		} else if block := sendlib.OrganizationMemoryPrompt(loaded.Org); block != "" {
			systemPrompt += "\n\n" + block
		}
	}
	systemPrompt += u.communicationPrompt(ctx, cmd.AccountID)
	promptState.Mode = mode
	systemPrompt = threadprompt.Apply(systemPrompt, promptState)
	historyRows = append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: systemPrompt}}, historyRows...)

	return preparedRun{
		model:       model,
		history:     agentloop.Conversation(historyRows),
		turn:        threadturn.Marker{ID: userMessageID, Position: appendedUser.Position},
		memoryScope: memoryScope,
		memoryUse:   memoryUse,
	}, nil
}

func (u *UseCase) releaseLease(conversationID, leaseID string, interrupted bool) {
	_ = u.chats.ReleaseSendLease(context.Background(), conversationID, leaseID, interrupted)
}

func (u *UseCase) streamAgentRun(ctx context.Context, cmd Command, leaseID string, prepared preparedRun) sendlib.Stream {
	if !cmd.Detach {
		return u.streamAgentRunAttached(ctx, cmd, leaseID, prepared)
	}
	return func(yield func(sendlib.StreamEvent) bool) {
		events := make(chan sendlib.StreamEvent, 64)
		go func() {
			defer close(events)
			for ev := range u.streamAgentRunAttached(context.WithoutCancel(ctx), cmd, leaseID, prepared) {
				events <- ev
			}
		}()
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

func (u *UseCase) streamAgentRunAttached(ctx context.Context, cmd Command, leaseID string, prepared preparedRun) sendlib.Stream {
	return func(yield func(sendlib.StreamEvent) bool) {
		cleanStop := false
		terminal := false
		active := true
		runCtx, cancel := context.WithCancel(ctx)
		endGate := func() {}
		if u.turnGate != nil {
			runCtx, endGate = u.turnGate.Begin(runCtx, cmd.ConversationID)
		}
		defer cancel()
		defer endGate()
		if u.assistantMemory != nil && prepared.memoryUse != nil {
			defer func() {
				if err := u.assistantMemory.RecordUse(context.WithoutCancel(runCtx), prepared.orgID, prepared.memoryUse.IDs()); err != nil && u.logger != nil {
					u.logger.Log(domainlog.NewWarn("assistant: memory: usage counters not saved", domainlog.Field("error", err.Error())))
				}
			}()
		}
		defer func() {
			if !terminal && active {
				ev := sendlib.UnexpectedEndStreamEvent()
				ev.TurnID = prepared.turn.ID
				_ = yield(ev)
			}
			if active {
				_ = yield(sendlib.StreamEvent{Kind: sendlib.EventStreamEnd})
			}
			u.releaseLease(cmd.ConversationID, leaseID, !cleanStop)
		}()

		emit := func(ev sendlib.StreamEvent) bool {
			if !active {
				return false
			}
			if ev.Kind != sendlib.EventStreamEnd && ev.TurnID == "" {
				ev.TurnID = prepared.turn.ID
			}
			if !yield(ev) {
				active = false
				cancel()
				return false
			}
			if ev.Kind == sendlib.EventDone || ev.Kind == sendlib.EventError {
				terminal = true
			}
			return true
		}
		if !emit(sendlib.StreamEvent{Kind: sendlib.EventMessageCommitted, MessageID: prepared.turn.ID, Position: prepared.turn.Position}) {
			return
		}

		activeResponseID := ""
		var responseIDErr error
		toolResultIDs := make(map[string]string)
		ensureResponseID := func() string {
			if activeResponseID == "" && responseIDErr == nil {
				activeResponseID, responseIDErr = messageid.New()
			}
			return activeResponseID
		}

		events := &agentloop.RunEvents{
			OnConversationAppend: func(c context.Context, msg output.LLMMessage) error {
				stored := sendlib.LLMToMessage(cmd.ConversationID, msg)
				switch {
				case msg.Role == output.LLMRoleAssistant:
					stored.ID = ensureResponseID()
					activeResponseID = ""
				case strings.HasPrefix(string(msg.Role), "tool:"):
					callID := strings.TrimPrefix(string(msg.Role), "tool:")
					if toolResultIDs[callID] == "" {
						toolResultIDs[callID], responseIDErr = messageid.New()
					}
					stored.ID = toolResultIDs[callID]
				}
				if responseIDErr != nil {
					return responseIDErr
				}
				appended, err := u.chats.AppendMessage(c, stored)
				if err == nil {
					_ = emit(sendlib.StreamEvent{Kind: sendlib.EventMessageCommitted, MessageID: appended.ID, Position: appended.Position})
				}
				return err
			},
			OnContentDelta: func(_ context.Context, delta string) {
				if strings.TrimSpace(delta) == "" || !active {
					return
				}
				_ = emit(sendlib.StreamEvent{Kind: sendlib.EventTextDelta, MessageID: ensureResponseID(), Delta: delta})
			},
			OnToolCall: func(_ context.Context, ev agentloop.ToolCallEvent) {
				if !active {
					return
				}
				preview := ev.Call.Name
				if ev.Tool != nil {
					if value := strings.TrimSpace(ev.Tool.ToHumanString(ev.Call)); value != "" {
						preview = value
					}
				}
				_ = emit(sendlib.StreamEvent{
					Kind:      sendlib.EventToolCallStarted,
					MessageID: ensureResponseID(),
					ToolCallStarted: sendlib.ToolCallStartedPayload{
						CallID:  ev.Call.ID,
						Name:    ev.Call.Name,
						Args:    json.RawMessage(ev.Call.Arguments),
						Preview: preview,
					},
				})
				delete(toolResultIDs, ev.Call.ID)
			},
			OnToolResult: func(_ context.Context, ev agentloop.ToolResultEvent) {
				if !active {
					return
				}
				status := "ok"
				if ev.Err != nil {
					status = "error"
				}
				_ = emit(sendlib.StreamEvent{
					Kind:      sendlib.EventToolCallFinished,
					MessageID: toolResultIDs[ev.Call.ID],
					ToolCallFinished: sendlib.ToolCallFinishedPayload{
						CallID:  ev.Call.ID,
						Status:  status,
						Preview: conversations.ToolOutputPreview(ev.Output.Content),
					},
				})
			},
			ShouldStop: func(c context.Context) (bool, error) {
				return threadturn.ShouldStop(c, u.conversations, prepared.orgID, cmd.ConversationID, prepared.turn.Position)
			},
		}
		result, err := u.loop.Run(runCtx, agentloop.RunInput{
			Conversation: prepared.history,
			Tools:        u.toolset(cmd.AccountID, cmd.ConversationID, prepared.orgID, cmd.ProjectID, prepared.memoryScope, prepared.memoryUse),
			LLMClient:    u.llm,
			Options:      agentloop.RunOptions{Model: prepared.model},
			Events:       events,
			Usage: llmusage.Attribution{
				OrganizationID: prepared.orgID,
				ProjectID:      cmd.ProjectID,
				AccountID:      cmd.AccountID,
				TurnKind:       llmusage.TurnKindChat,
				PlateKind:      llmusage.PlateThread,
				PlateID:        cmd.ConversationID,
				Model:          prepared.model,
			},
		})
		if err != nil {
			text := threadturn.FailureNotice(err)
			if errors.Is(err, output.ErrLLMProviderNotConfigured) {
				text = threadturn.ProviderNotConfiguredNotice
			}
			if text != "" {
				u.noticeTurn(context.WithoutCancel(runCtx), prepared, cmd.ConversationID, text, emit)
			}
			_ = emit(sendlib.ErrorStreamEvent(mapLLMRoutingErr(err)))
			u.finishTurn(context.WithoutCancel(runCtx), prepared, cmd.ConversationID, string(agentloop.StopPersistenceError), true, emit)
			return
		}
		if !active {
			return
		}
		cleanStop = result.StopReason == agentloop.StopDone || result.StopReason == agentloop.StopAwaitingUser
		text := threadturn.FailureNotice(result.ProviderErr)
		if errors.Is(result.ProviderErr, output.ErrLLMContextTooLong) {
			text = threadturn.ContextTooLongNotice
		}
		if errors.Is(result.ProviderErr, output.ErrLLMProviderNotConfigured) {
			text = threadturn.ProviderNotConfiguredNotice
		}
		if text != "" {
			u.noticeTurn(context.WithoutCancel(runCtx), prepared, cmd.ConversationID, text, emit)
		}
		_ = emit(sendlib.StreamEvent{
			Kind: sendlib.EventDone,
			Done: sendlib.DonePayload{
				StopReason:         string(result.StopReason),
				Tokens:             result.TokensUsed,
				CreditsScaled:      result.CreditsScaled,
				CreditsScaleFactor: result.CreditsScaleFactor,
				PlateTokens:        result.PlateTokensUsed,
				PlateCreditsScaled: result.PlateCreditsScaled,
			},
		})
		u.finishTurn(context.WithoutCancel(runCtx), prepared, cmd.ConversationID, string(result.StopReason), false, emit)
	}
}

// noticeTurn tells the user, inside the turn, why it failed when they can fix it.
func (u *UseCase) noticeTurn(ctx context.Context, prepared preparedRun, threadID, text string, emit func(sendlib.StreamEvent) bool) {
	row, err := threadturn.Notice(ctx, u.conversations, prepared.orgID, threadID, prepared.turn, text)
	if err != nil {
		return
	}
	position := int64(0)
	if row.Position != nil {
		position = *row.Position
	}
	_ = emit(sendlib.StreamEvent{Kind: sendlib.EventMessageCommitted, MessageID: row.ID, Position: position})
}

func (u *UseCase) finishTurn(ctx context.Context, prepared preparedRun, threadID, stopReason string, failed bool, emit func(sendlib.StreamEvent) bool) {
	status := threadturn.Status(stopReason, failed)
	row, err := threadturn.End(ctx, u.conversations, prepared.orgID, threadID, prepared.turn, status, stopReason)
	if err != nil {
		_ = emit(sendlib.ErrorStreamEvent(err))
		return
	}
	position := int64(0)
	if row.Position != nil {
		position = *row.Position
	}
	_ = emit(sendlib.StreamEvent{Kind: sendlib.EventMessageCommitted, MessageID: row.ID, Position: position})
	_ = emit(sendlib.StreamEvent{Kind: sendlib.EventTurnEnded, TurnEnded: sendlib.TurnEndedPayload{Status: string(status), StopReason: stopReason}})
}

// toolset assembles the help-only assistant's tool surface. It is identical for
// every mode; modes remain parsed for backwards compatibility but do not alter
// the help experience.
func (u *UseCase) toolset(accountID, threadID, orgID, projectID string, memoryScope interfaces.AssistantMemoryScope, memoryUse interfaces.MemoryUseCollector) []agentloop.Tool {
	tools := u.assistantReads.Tools()
	if u.help != nil {
		tools = append(tools, u.help.Tools()...)
	}
	if u.webSearch != nil {
		tools = append(tools, websearch.New(u.webSearch))
	}
	if u.assistantWrites != nil {
		tools = append(tools, u.assistantWrites.HelpTools(accountID, threadID)...)
	}
	if u.userMemory != nil {
		tools = append(tools, u.userMemory.Tools(accountID)...)
	}
	if u.assistantMemory != nil {
		tools = append(tools, u.assistantMemory.Tools(memoryScope, memoryUse)...)
	}
	if u.status != nil {
		tools = append(tools, u.status.Tools(accountID, orgID)...)
	}
	// MCP meta-tools: org scope by default (is_org_scoped servers); a
	// selected project widens to its visible set. Off unless wired.
	if u.mcpServers != nil {
		tools = append(tools, mcp.Tools(u.mcpProvider, u.mcpServers, orgID, projectID)...)
	}
	return tools
}

// communicationPrompt is what memory adds to the help prompt: the rule for
// naoki_remember_preference and, when the person has saved any, their
// preferences. Without memory wired it adds nothing; a failed load is logged
// and the turn goes on without the block.
func (u *UseCase) communicationPrompt(ctx context.Context, accountID string) string {
	if u.userMemory == nil {
		return ""
	}
	out := "\n\n" + memoryprompt.RememberPreferenceRule
	got, err := u.userMemory.Get(ctx, accountID)
	if err != nil {
		if u.logger != nil {
			u.logger.Log(domainlog.NewWarn("assistant: communication profile unavailable",
				domainlog.Field("error", err.Error())))
		}
		return out
	}
	if block := memoryprompt.Communication(got.Profile); block != "" {
		out += "\n\n" + block
	}
	return out
}

func newLeaseID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate chat lease id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func checkWithinQuota(ctx context.Context, entitlements interfaces.EntitlementsService, monthly interfaces.MonthlyLLMLimitService, llm output.LLMClient, model string) error {
	orgID := input.OrganizationIDFromContext(ctx)
	if orgID == "" {
		return nil
	}
	if monthly != nil {
		if err := monthly.Check(ctx, orgID); err != nil {
			return err
		}
	}
	if entitlements == nil {
		return nil
	}
	if router, ok := llm.(output.OrgLLMCredentialRouter); ok {
		usesOrg, err := router.UsesOrgCredential(ctx, model)
		if err != nil {
			return err
		}
		if usesOrg {
			return nil
		}
	}
	return entitlements.CheckWithinQuota(ctx, orgID)
}

// convertToSendlibContext converts domain chat.ConversationContext to sendlib.ConversationContext.
func convertToSendlibContext(domainCtx chat.ConversationContext) sendlib.ConversationContext {
	answeredTopics := make(map[string]sendlib.AnsweredTopic, len(domainCtx.AnsweredTopics))
	for k, v := range domainCtx.AnsweredTopics {
		answeredTopics[k] = sendlib.AnsweredTopic{
			Question: v.Question,
			Answer:   v.Answer,
			Source:   v.Source,
		}
	}
	return sendlib.ConversationContext{
		AnsweredTopics: answeredTopics,
		ProductType:    domainCtx.ProductType,
		DesignStyle:    domainCtx.DesignStyle,
	}
}
